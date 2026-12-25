package hostcheck

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kewldan/Wozniak/internal/agentapi"
	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/hostmetrics"
	"github.com/kewldan/Wozniak/internal/store"
)

type fakeStore struct {
	hosts   []store.Host
	records []store.RecordHostCheckParams
	failOn  string
}

func (f *fakeStore) ListHosts(context.Context) ([]store.Host, error) {
	return f.hosts, nil
}

func (f *fakeStore) RecordHostCheck(_ context.Context, arg store.RecordHostCheckParams) error {
	if arg.Name == f.failOn {
		return errors.New("database is down")
	}
	f.records = append(f.records, arg)
	return nil
}

func (f *fakeStore) RecordHostSamples(context.Context, string, time.Time, []hostmetrics.Sample) error {
	return nil
}

func TestCheckerRecordsAndReportsChanges(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	started := t0.Add(-time.Hour)
	db := &fakeStore{hosts: []store.Host{
		{Name: "m3105", State: string(apigen.Online), StateSince: t0.Add(-time.Hour)},
		{Name: "vm-02", State: string(apigen.Unknown), StateSince: t0.Add(-time.Minute)},
	}}
	answers := map[string]Result{
		"m3105:9105": {State: apigen.AgentDown, Error: "connection refused"},
		"vm-02:9105": {State: apigen.Online, Health: agentapi.AgentHealth{Host: "vm-02", Version: "v1.0.0", StartedAt: started}},
	}
	var changes []Change
	c := New(
		[]config.HostSpec{{Name: "m3105", Address: "m3105:9105"}, {Name: "vm-02", Address: "vm-02:9105"}},
		db,
		func(_ context.Context, address string) Result { return answers[address] },
		time.Second,
		func(ch Change) { changes = append(changes, ch) },
	)
	now := t0
	c.now = func() time.Time { return now }

	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0] != (Change{Host: "vm-02", From: apigen.Unknown, To: apigen.Online, Since: t0}) {
		t.Fatalf("changes after first check = %+v, want only vm-02 online", changes)
	}
	m3105, vm02 := db.records[0], db.records[1]
	if m3105.State != string(apigen.Online) || m3105.LastError == nil || *m3105.LastError != "connection refused" || m3105.SeenAt != nil {
		t.Fatalf("m3105 record = %+v, want online with the failed poll noted", m3105)
	}
	if vm02.SeenAt == nil || !vm02.SeenAt.Equal(t0) || *vm02.AgentVersion != "v1.0.0" || !vm02.AgentStartedAt.Equal(started) || vm02.LastError != nil {
		t.Fatalf("vm-02 record = %+v, want the agent answer", vm02)
	}

	now = t0.Add(15 * time.Second)
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := Change{Host: "m3105", From: apigen.Online, To: apigen.AgentDown, Since: t0, Error: "connection refused"}
	if len(changes) != 2 || changes[1] != want {
		t.Fatalf("changes after second check = %+v, want %+v", changes, want)
	}
	if got := db.records[2]; got.State != string(apigen.AgentDown) || !got.StateSince.Equal(t0) {
		t.Fatalf("m3105 record = %+v, want agent_down since the first failure", got)
	}
}

func TestCheckerKeepsStateWhenRecordFails(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	db := &fakeStore{
		hosts:  []store.Host{{Name: "m3105", State: string(apigen.Unknown), StateSince: t0}},
		failOn: "m3105",
	}
	var changes []Change
	c := New(
		[]config.HostSpec{{Name: "m3105", Address: "m3105:9105"}},
		db,
		func(context.Context, string) Result { return Result{State: apigen.Online} },
		time.Second,
		func(ch Change) { changes = append(changes, ch) },
	)
	c.now = func() time.Time { return t0 }

	if err := c.Check(context.Background()); err == nil {
		t.Fatal("Check() error = nil, want the database error")
	}
	if len(changes) != 0 || c.status["m3105"].State != apigen.Unknown {
		t.Fatalf("state = %+v, changes = %+v; want nothing reported before it is stored", c.status["m3105"], changes)
	}
}

func TestCheckerCountsFailuresWhileTheDatabaseIsDown(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	db := &fakeStore{
		hosts:  []store.Host{{Name: "m3105", State: string(apigen.Online), StateSince: t0.Add(-time.Hour)}},
		failOn: "m3105",
	}
	var changes []Change
	c := New([]config.HostSpec{{Name: "m3105", Address: "m3105:9105"}}, db,
		func(context.Context, string) Result {
			return Result{State: apigen.AgentDown, Error: "connection refused"}
		},
		time.Second, func(ch Change) { changes = append(changes, ch) })
	now := t0
	c.now = func() time.Time { return now }

	for range 3 {
		if err := c.Check(t.Context()); err == nil || len(changes) != 0 {
			t.Fatalf("Check() = %v, changes = %+v; want only the database error", err, changes)
		}
		now = now.Add(15 * time.Second)
	}
	db.failOn = ""
	if err := c.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].To != apigen.AgentDown || !changes[0].Since.Equal(t0) {
		t.Fatalf("changes = %+v, want agent_down since the first failed poll", changes)
	}
}

func TestCheckerWarnsAboutAnotherMachineOnce(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	db := &fakeStore{hosts: []store.Host{{Name: "m3105", State: string(apigen.Online)}}}
	answer := "vm-02"
	c := New([]config.HostSpec{{Name: "m3105", Address: "vm-02:9105"}}, db,
		func(context.Context, string) Result {
			return Result{State: apigen.Online, Health: agentapi.AgentHealth{Host: answer}}
		},
		time.Second, func(Change) {})
	for range 2 {
		if err := c.Check(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	answer = "M3105"
	if err := c.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(logs.String(), `reports hostname "vm-02"`); got != 1 || strings.Contains(logs.String(), "M3105") {
		t.Errorf("log = %q, want one warning", logs.String())
	}
}
