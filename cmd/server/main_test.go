package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeFinishesActiveRequests(t *testing.T) {
	entered := make(chan struct{})
	srv, listener, answers := startRequest(t, func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-entered
		cancel()
	}()
	if err := serve(ctx, srv, listener, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if code := <-answers; code != http.StatusNoContent {
		t.Errorf("active request got status %d, want 204", code)
	}
}

func TestServeCutsOffStuckRequests(t *testing.T) {
	entered, canceled := make(chan struct{}), make(chan struct{})
	srv, listener, _ := startRequest(t, func(_ http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		close(canceled)
	})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-entered
		cancel()
	}()
	if err := serve(ctx, srv, listener, 50*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("serve() = %v, want the shutdown timeout", err)
	}
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("the stuck request was not canceled")
	}
}

// startRequest sends one request to a server that is about to serve listener.
// The channel gets the status code, 0 if the request failed.
func startRequest(t *testing.T, handler http.HandlerFunc) (*http.Server, net.Listener, <-chan int) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	answers := make(chan int, 1)
	go func() {
		resp, err := http.Get("http://" + listener.Addr().String())
		if err != nil {
			answers <- 0
			return
		}
		_ = resp.Body.Close()
		answers <- resp.StatusCode
	}()
	return &http.Server{Handler: handler, ReadHeaderTimeout: time.Second}, listener, answers
}
