package api

import (
	"context"
	"net/http"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

type HostReader interface {
	ListHosts(ctx context.Context) ([]store.Host, error)
	GetHost(ctx context.Context, name string) (store.Host, error)
}

func (s *Server) handleListHosts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.hosts.ListHosts(r.Context())
	if err != nil {
		storeError(w, r, "list hosts", err)
		return
	}

	items := make([]apigen.Host, 0, len(rows))
	for _, row := range rows {
		items = append(items, hostToAPI(row))
	}

	writeJSON(w, http.StatusOK, apigen.HostList{Items: items, ServerTime: time.Now().UTC()})
}

func (s *Server) handleGetHost(w http.ResponseWriter, r *http.Request) {
	if row, ok := s.findHost(w, r); ok {
		writeJSON(w, http.StatusOK, hostToAPI(row))
	}
}

func hostToAPI(row store.Host) apigen.Host {
	return apigen.Host{
		Name:           row.Name,
		State:          apigen.HostState(row.State),
		StateSince:     row.StateSince.UTC(),
		LastCheckedAt:  utcPtr(row.LastCheckedAt),
		LastSeenAt:     utcPtr(row.LastSeenAt),
		AgentVersion:   row.AgentVersion,
		AgentStartedAt: utcPtr(row.AgentStartedAt),
		Error:          row.LastError,
	}
}
