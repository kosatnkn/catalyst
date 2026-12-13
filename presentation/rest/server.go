package rest

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/kosatnkn/catalyst/v3/infra"
)

// Connection timeouts of the REST server.
// Adjust these to suit your endpoints (ex: raise writeTimeout for slow handlers or large responses).
const (
	// time allowed to read the request headers, guards against Slowloris style attacks
	readHeaderTimeout = 5 * time.Second
	// time allowed to read the whole request, including the body
	readTimeout = 15 * time.Second
	// time allowed from the end of reading the request headers to the end of writing the response
	// NOTE: this does not cancel the handler, it only cuts off the response
	writeTimeout = 30 * time.Second
	// time a keep-alive connection is kept open waiting for the next request
	idleTimeout = 60 * time.Second
)

type Server struct {
	cfg infra.RESTConfig
	ctr *infra.Container
	srv *http.Server
	// errs delivers an unrecoverable serve error (ex: listener failure) that
	// happens after Start has returned. Request failures never reach here.
	errs chan error
}

// NewServer returns a new REST server instance.
func NewServer(cfg infra.RESTConfig, ctr *infra.Container) (*Server, error) {
	s := &Server{
		cfg: cfg,
		ctr: ctr,
	}

	return s, nil
}

// Start starts the REST server.
func (s *Server) Start() error {
	ctx := context.Background()

	s.ctr.Logger.Info(ctx, "starting REST server")
	s.ctr.Logger.Debug(ctx, fmt.Sprintf("config values: %+v", s.cfg))

	s.srv = &http.Server{
		Addr: fmt.Sprintf(":%d", s.cfg.Port),
		// NOTE: without timeouts a slow or idle client can hold a connection (and a goroutine) forever
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	// register the gin router
	router, err := newRouter(s.cfg, s.ctr)
	if err != nil {
		return err
	}
	s.srv.Handler = router.Handler()

	// bind eagerly so a bind failure (ex: port already in use) is returned from Start
	// deterministically, instead of racing a timer against the serve goroutine
	ln, err := net.Listen("tcp", s.srv.Addr)
	if err != nil {
		return fmt.Errorf("rest, Start: failed to bind to %s, %w", s.srv.Addr, err)
	}

	// channel to catch unrecoverable serve failures after Start has returned
	s.errs = make(chan error, 1)

	go func() {
		// Serve owns ln and closes it when it returns, Stop() causes ErrServerClosed
		if err := s.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.errs <- fmt.Errorf("rest, Serve: %w", err)
		}
	}()

	return nil
}

// Err returns a channel that receives an unrecoverable error if the server
// stops serving after a successful Start.
func (s *Server) Err() <-chan error {
	return s.errs
}

// Stop gracefully stops the REST server, waiting for in-flight requests until ctx is done
// and then forcefully closing any remaining connections.
func (s *Server) Stop(ctx context.Context) error {
	s.ctr.Logger.Info(context.Background(), "stopping REST server")

	if err := s.srv.Shutdown(ctx); err != nil {
		// when timeout exceeds forcefully close any remaining connections
		if cerr := s.srv.Close(); cerr != nil {
			return fmt.Errorf("rest, Stop: error in forceful connection termination, %w, %w", cerr, err)
		}

		return fmt.Errorf("rest, Stop: error in server shutdown, %w", err)
	}

	return nil
}
