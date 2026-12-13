package rest

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/kosatnkn/catalyst/v3/infra"
)

// TestServerLifecycle starts the REST server on a free port, checks that Err stays quiet while it runs
// and after a graceful Stop, and that Stop returns no error.
func TestServerLifecycle(t *testing.T) {
	ctr, _, _ := newTestContainer()
	// port 0 lets the OS pick a free port
	srv, err := NewServer(infra.RESTConfig{Port: 0, CORS: []string{"*"}}, ctr)
	if err != nil {
		t.Fatalf("NewServer() unexpected error: %v", err)
	}

	if err := srv.Start(); err != nil {
		t.Fatalf("Start() unexpected error: %v", err)
	}

	select {
	case err := <-srv.Err():
		t.Fatalf("Err() delivered %v while the server was running", err)
	case <-time.After(100 * time.Millisecond):
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := srv.Stop(ctx); err != nil {
		t.Fatalf("Stop() unexpected error: %v", err)
	}

	// a graceful stop is not a serve failure, so Err() must stay quiet
	select {
	case err := <-srv.Err():
		t.Fatalf("Err() delivered %v after a graceful Stop", err)
	case <-time.After(100 * time.Millisecond):
	}
}

// TestServerStartFailsWhenPortIsTaken checks that Start returns a bind error when the port is already in use.
func TestServerStartFailsWhenPortIsTaken(t *testing.T) {
	// NOTE: the server binds to all interfaces (`:port`), so the port is reserved the same way to make the bind clash
	ln, err := net.Listen("tcp", ":0") //nolint:gosec // G102: see the NOTE above
	if err != nil {
		t.Fatalf("could not reserve a port: %v", err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port

	ctr, _, _ := newTestContainer()
	srv, err := NewServer(infra.RESTConfig{Port: port, CORS: []string{"*"}}, ctr)
	if err != nil {
		t.Fatalf("NewServer() unexpected error: %v", err)
	}

	err = srv.Start()
	if err == nil {
		// stop the server that should not have started
		_ = srv.Stop(context.Background())
		t.Fatal("Start() expected a bind error, got nil")
	}
	if !strings.Contains(err.Error(), "failed to bind") {
		t.Errorf("Start() error = %v, want a bind failure", err)
	}
}

// TestServerStartFailsOnInvalidCORS checks that Start fails when the CORS origin list is empty.
func TestServerStartFailsOnInvalidCORS(t *testing.T) {
	ctr, _, _ := newTestContainer()
	srv, err := NewServer(infra.RESTConfig{Port: 0, CORS: []string{}}, ctr)
	if err != nil {
		t.Fatalf("NewServer() unexpected error: %v", err)
	}

	if err := srv.Start(); err == nil {
		_ = srv.Stop(context.Background())
		t.Fatal("Start() expected a CORS error, got nil")
	}
}
