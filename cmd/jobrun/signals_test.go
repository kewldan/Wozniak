//go:build unix

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The test binary doubles as jobrun: signals need a real process.
func TestMain(m *testing.M) {
	if os.Getenv("JOBRUN_TEST_MAIN") == "1" {
		main()
	}
	os.Exit(m.Run())
}

type jobrunProcess struct {
	*exec.Cmd
	t      *testing.T
	stderr bytes.Buffer
}

// startJobrun runs outside any terminal, in a session of its own.
func startJobrun(t *testing.T, serverURL string, env []string, args ...string) *jobrunProcess {
	t.Helper()
	p := &jobrunProcess{Cmd: exec.Command(args[0], args[1:]...), t: t}
	p.Env = append(os.Environ(), "JOBRUN_TEST_MAIN=1", "WOZNIAK_URL="+serverURL, "WOZNIAK_TOKEN=test-token")
	p.Env = append(p.Env, env...)
	p.Stderr = &p.stderr
	p.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-p.Process.Pid, syscall.SIGKILL) })
	return p
}

func (p *jobrunProcess) exitCode(limit time.Duration) int {
	p.t.Helper()
	timer := time.AfterFunc(limit, func() { _ = p.Process.Kill() })
	defer timer.Stop()
	_ = p.Wait()
	return p.ProcessState.ExitCode()
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		}
	}
	t.Fatalf("%s did not appear", path)
}

type receivedEvent struct {
	Type     string `json:"type"`
	ExitCode *int   `json:"exit_code"`
	Message  string `json:"message"`
}

func decodeEvent(t *testing.T, r *http.Request) receivedEvent {
	var event receivedEvent
	if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
		t.Error(err)
	}
	return event
}

func TestSignalDuringStartSkipsCommand(t *testing.T) {
	started := make(chan struct{})
	finished := make(chan receivedEvent, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		event := decodeEvent(t, r)
		if event.Type == "start" {
			close(started)
			<-r.Context().Done()
			return
		}
		w.WriteHeader(http.StatusCreated)
		finished <- event
	}))
	defer server.Close()

	marker := filepath.Join(t.TempDir(), "ran")
	p := startJobrun(t, server.URL, nil, os.Args[0], "backup", "--", "touch", marker)
	<-started
	_ = p.Process.Signal(syscall.SIGTERM)
	if code := p.exitCode(3 * time.Second); code != 143 {
		t.Fatalf("exit = %d, want 143; stderr = %q", code, p.stderr.String())
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the command ran after the signal")
	}
	event := <-finished
	if event.ExitCode == nil || *event.ExitCode != 143 || !strings.HasPrefix(event.Message, "command not started") {
		t.Errorf("finish = %+v, want exit code 143 and a note that the command did not start", event)
	}
}

func TestSignalDuringFinishKeepsResult(t *testing.T) {
	failed := make(chan struct{}, 1)
	finishes := make(chan receivedEvent, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		event := decodeEvent(t, r)
		if event.Type == "finish" {
			finishes <- event
			if len(finishes) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				failed <- struct{}{}
				return
			}
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	// Without the signal the second attempt would come after 20 seconds.
	env := []string{"WOZNIAK_RETRY_BACKOFF=20s", "WOZNIAK_RETRY_MAX_BACKOFF=20s"}
	p := startJobrun(t, server.URL, env, os.Args[0], "backup", "--", "sh", "-c", "exit 3")
	<-failed
	_ = p.Process.Signal(syscall.SIGTERM)
	if code := p.exitCode(4 * time.Second); code != 3 || p.stderr.Len() != 0 {
		t.Fatalf("exit = %d, stderr = %q; want the command's code 3 and a delivered finish", code, p.stderr.String())
	}
	if len(finishes) != 2 {
		t.Fatalf("got %d finish attempts, want one more after the signal", len(finishes))
	}
}

func TestSignalsReachCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		t.Run(sig.String(), func(t *testing.T) {
			ready := filepath.Join(t.TempDir(), "ready")
			p := startJobrun(t, server.URL, nil, os.Args[0], "backup", "--", "sh", "-c", `touch "$0"; exec sleep 10`, ready)
			waitForFile(t, ready)
			_ = p.Process.Signal(sig)
			if code := p.exitCode(5 * time.Second); code != 128+int(sig) {
				t.Fatalf("exit = %d, want %d; stderr = %q", code, 128+int(sig), p.stderr.String())
			}
		})
	}
}

func TestIgnoredHangupStaysIgnored(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	ready := filepath.Join(t.TempDir(), "ready")
	// The same setup as nohup.
	p := startJobrun(t, server.URL, nil, "sh", "-c", `trap "" HUP; exec "$0" "$@"`,
		os.Args[0], "backup", "--", "sh", "-c", `touch "$0"; exec sleep 0.5`, ready)
	waitForFile(t, ready)
	_ = syscall.Kill(-p.Process.Pid, syscall.SIGHUP)
	if code := p.exitCode(5 * time.Second); code != 0 {
		t.Fatalf("exit = %d, want 0: SIGHUP must stay ignored", code)
	}
}

func TestClosedStderrDoesNotStopCommand(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = read.Close()
	defer func() { _ = write.Close() }()
	cmd := exec.Command(os.Args[0], "backup", "--", "sh", "-c", `touch "$0"; exit 3`, marker)
	cmd.Env = append(os.Environ(), "JOBRUN_TEST_MAIN=1", "WOZNIAK_URL=http://127.0.0.1:1", "WOZNIAK_TOKEN=test-token",
		"WOZNIAK_START_BUDGET=50ms", "WOZNIAK_FINISH_BUDGET=50ms")
	cmd.Stderr = write
	_ = cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 3 {
		t.Errorf("exit = %d (%s), want 3", code, cmd.ProcessState)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Error("the command did not run")
	}
}

func TestCommandKeepsDefaultSignalActions(t *testing.T) {
	signals, stop := watchSignals()
	defer stop()
	for _, sig := range []syscall.Signal{syscall.SIGPIPE, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT} {
		result := execute(signals, []string{"sh", "-c", `kill -"$0" $$`, sigName(sig)}, nil, io.Discard, io.Discard)
		if result.signal != sig {
			t.Errorf("%s: result = %+v, want the default action in the command", sig, result)
		}
	}
}

func sigName(sig syscall.Signal) string {
	return map[syscall.Signal]string{syscall.SIGPIPE: "PIPE", syscall.SIGINT: "INT", syscall.SIGTERM: "TERM", syscall.SIGQUIT: "QUIT"}[sig]
}

// Python provides the pseudo-terminal: it presses Ctrl+C once and prints what the command saw.
const pressCtrlC = `
import os, pty, sys, time
pid, fd = pty.fork()
if pid == 0:
    os.execv(sys.argv[1], sys.argv[1:])
out = b""
pressed = False
while True:
    try:
        data = os.read(fd, 1024)
    except OSError:
        break
    if not data:
        break
    out += data
    if b"ready" in out and not pressed:
        pressed = True
        os.write(fd, b"\x03")
sys.stdout.write(out.decode())
sys.exit(os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1]))
`

// A shell merges signals that arrive while it waits for a child, so it cannot count them.
const countInterrupts = `
import os, signal, sys, time
signal.signal(signal.SIGINT, lambda *_: os.write(1, b"interrupted\n"))
os.write(1, b"ready\n")
end = time.monotonic() + 1
while time.monotonic() < end:
    time.sleep(0.01)
sys.exit(4)
`

func TestTerminalInterruptReachesCommandOnce(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is needed for a pseudo-terminal")
	}
	cmd := exec.Command(python, "-c", pressCtrlC, os.Args[0], "backup", "--", python, "-c", countInterrupts)
	cmd.Env = append(os.Environ(), "JOBRUN_TEST_MAIN=1", "WOZNIAK_URL=", "WOZNIAK_TOKEN=")
	out, _ := cmd.Output()
	if code := cmd.ProcessState.ExitCode(); code != 4 {
		t.Errorf("exit = %d, want 4", code)
	}
	if got := strings.Count(string(out), "interrupted"); got != 1 {
		t.Errorf("the command got SIGINT %d times, want 1; output %q", got, out)
	}
}
