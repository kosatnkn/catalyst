package profile

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	// NOTE: importing pprof also registers its handlers on http.DefaultServeMux (in its init) and that cannot be
	// avoided. Nothing in this service serves DefaultServeMux, so those registrations are never reachable.
	"net/http/pprof"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/kosatnkn/catalyst/v3/infra"
)

// server is the concrete implementation of Server.
type server struct {
	cfg     infra.ProfilerConfig
	log     infra.Logger
	httpSrv *http.Server
	errs    chan error
}

// NewServer creates a new telemetry server.
// If cfg.Enabled is false it returns a no-op server so callers never need to
// branch — Start/Stop are always safe to call.
func NewServer(cfg infra.ProfilerConfig, ctr *infra.Container) (Server, error) {
	if !cfg.Enabled {
		return &nopServer{}, nil
	}
	if cfg.Port <= 0 {
		return nil, fmt.Errorf("profile, NewServer: invalid port %d", cfg.Port)
	}

	readTimeout := time.Duration(cfg.ReadTimeout) * time.Second
	if readTimeout <= 0 {
		readTimeout = 65 * time.Second // safe default for 60s CPU profiles
	}

	mux := http.NewServeMux()
	registerHandlers(mux)

	httpSrv := &http.Server{
		Addr:        net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:     mux,
		ReadTimeout: readTimeout,
		// No WriteTimeout: pprof profile endpoints stream for N seconds, a
		// write timeout would cancel them mid-capture.
	}

	return &server{
		cfg:     cfg,
		log:     ctr.Logger,
		httpSrv: httpSrv,
	}, nil
}

// Start binds the port and starts serving in the background.
// A bind failure (ex: port already in use) is returned straight away. A serve failure after that is
// delivered through Err().
func (s *server) Start() error {
	ctx := context.Background()

	s.log.Info(ctx, fmt.Sprintf("starting profiling server on %s", s.httpSrv.Addr))
	s.log.Debug(ctx, fmt.Sprintf("config values: %+v", s.cfg))
	// bind eagerly so a bind failure (ex: port already in use) is returned from Start
	// instead of being swallowed in the serve goroutine
	ln, err := net.Listen("tcp", s.httpSrv.Addr)
	if err != nil {
		return fmt.Errorf("profile, Start: failed to bind to %s, %w", s.httpSrv.Addr, err)
	}

	s.errs = make(chan error, 1)
	go func() {
		// Stop() causes ErrServerClosed, which is expected and ignored.
		// Anything else is unrecoverable and is surfaced through Err().
		if err := s.httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.errs <- fmt.Errorf("profile, Serve: %w", err)
		}
	}()

	return nil
}

// Err returns a channel that receives an unrecoverable serve error.
func (s *server) Err() <-chan error {
	return s.errs
}

// Stop gracefully shuts down the HTTP server, giving in-flight profiling
// requests until ctx is done to complete, then forcefully closes remaining connections.
func (s *server) Stop(ctx context.Context) error {
	s.log.Info(context.Background(), "stopping profiling server")

	if err := s.httpSrv.Shutdown(ctx); err != nil {
		// when the deadline is exceeded forcefully close any remaining connections
		if cerr := s.httpSrv.Close(); cerr != nil {
			return fmt.Errorf("profile, Stop: error in forceful connection termination, %w, %w", cerr, err)
		}

		return fmt.Errorf("profile, Stop: error in server shutdown, %w", err)
	}

	return nil
}

// registerHandlers attaches all telemetry endpoints to mux.
// Every handler is registered explicitly on this server's own mux, so only the endpoints listed here are served.
func registerHandlers(mux *http.ServeMux) {
	// pprof, the same set of handlers that net/http/pprof registers on http.DefaultServeMux
	// NOTE: Index also serves the named profiles (heap, goroutine, allocs, block, mutex, threadcreate)
	// under /debug/pprof/<name>
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile) // CPU profile, use ?seconds=N
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace) // execution trace, use ?seconds=N

	// runtime stats, human readable, no tooling required
	mux.HandleFunc("/debug/stats", runtimeStatsHandler)

	// redirect the bare root to the pprof index
	// NOTE: `{$}` matches `/` exactly, so any other unknown path still returns 404
	mux.Handle("/{$}", http.RedirectHandler("/debug/pprof/", http.StatusFound))
}

// runtimeStatsHandler writes a plain-text snapshot of runtime memory and
// goroutine metrics. Useful for a quick eyeball without running go tool pprof.
//
// Example: curl http://localhost:6060/debug/stats
func runtimeStatsHandler(w http.ResponseWriter, _ *http.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	// NOTE: built in memory and written once, so there is a single write error to deal with
	var b strings.Builder
	fmt.Fprintf(&b, "goroutines     : %d\n", runtime.NumGoroutine())
	fmt.Fprintf(&b, "num_cpu        : %d\n", runtime.NumCPU())
	fmt.Fprintf(&b, "gomaxprocs     : %d\n", runtime.GOMAXPROCS(0))
	fmt.Fprintln(&b, "---")
	fmt.Fprintf(&b, "heap_alloc_mb  : %.2f\n", mbf(m.HeapAlloc))     // live heap objects
	fmt.Fprintf(&b, "heap_sys_mb    : %.2f\n", mbf(m.HeapSys))       // reserved from OS
	fmt.Fprintf(&b, "heap_inuse_mb  : %.2f\n", mbf(m.HeapInuse))     // spans with objects
	fmt.Fprintf(&b, "heap_idle_mb   : %.2f\n", mbf(m.HeapIdle))      // spans returned/waiting
	fmt.Fprintf(&b, "heap_released_mb: %.2f\n", mbf(m.HeapReleased)) // returned to OS
	fmt.Fprintf(&b, "stack_inuse_mb : %.2f\n", mbf(m.StackInuse))
	fmt.Fprintf(&b, "sys_total_mb   : %.2f\n", mbf(m.Sys))
	fmt.Fprintln(&b, "---")
	fmt.Fprintf(&b, "total_alloc_mb : %.2f\n", mbf(m.TotalAlloc)) // cumulative, ever-growing
	fmt.Fprintf(&b, "mallocs        : %d\n", m.Mallocs)
	fmt.Fprintf(&b, "frees          : %d\n", m.Frees)
	fmt.Fprintln(&b, "---")
	fmt.Fprintf(&b, "gc_runs        : %d\n", m.NumGC)
	fmt.Fprintf(&b, "gc_forced      : %d\n", m.NumForcedGC)
	if m.NumGC > 0 {
		lastPause := time.Duration(m.PauseNs[(m.NumGC+255)%256]) //nolint:gosec // G115: a GC pause in ns can not exceed int64 (~292 years)
		fmt.Fprintf(&b, "gc_last_pause  : %s\n", lastPause)
	}
	fmt.Fprintf(&b, "next_gc_mb     : %.2f\n", mbf(m.NextGC))

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// a failed write means the client has gone away, there is nothing left to do
	_, _ = io.WriteString(w, b.String())
}

// mbf converts a byte count to mebibytes (MiB, 1024 * 1024 bytes) as a float, for the `*_mb` lines in `/debug/stats`.
func mbf(b uint64) float64 { return float64(b) / 1024 / 1024 }
