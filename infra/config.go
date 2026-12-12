package infra

import (
	"github.com/kosatnkn/catalyst-pkgs/persistence/postgres"
	"github.com/kosatnkn/catalyst-pkgs/telemetry/log/loggerjson"
)

// Config is the master config struct that holds all other config structs.
type Config struct {
	App       AppConfig         `mapstructure:"app"`
	Rest      RESTConfig        `mapstructure:"rest"`
	Log       loggerjson.Config `mapstructure:"log"`
	Telemetry Telemetry         `mapstructure:"telemetry"`
	Database  postgres.Config   `mapstructure:"db"`
}

// AppConfig holds application configurations.
type AppConfig struct {
	Name     string `mapstructure:"name"`
	Mode     string `mapstructure:"mode"`
	Timezone string `mapstructure:"timezone"`
	// The time duration the service waits for all components to shut down gracefully
	// when a terminate signal is received. This is a single deadline shared by every teardown step.
	// This is a string value that can be parsed in to a time duration by `time.ParseDuration` function,
	// i.e. "300ms", "1.5h", or "2h45m".
	// Valid time units are "ns", "us" (or "µs"), "ms", "s", "m", "h".
	Wait string `mapstructure:"wait"`
	// The time duration the service keeps serving after a terminate signal is received while reporting
	// not ready through `/readyz`, so that the orchestrator stops routing new requests to it before the teardown begins.
	// It is spent before `Wait` starts. Set it to "0s" to begin the teardown immediately (ex: local development).
	// Same format as `Wait`.
	Drain string `mapstructure:"drain"`
}

type RESTConfig struct {
	// Port in which the REST server is running on.
	Port int `mapstructure:"port" validate:"min=80,max=65535"`
	// Denotes whether the server should run in release (production) mode or not.
	// The server will run in debug mode when this is set to false.
	Release bool `mapstructure:"release"`
	// CORS is the list of origins allowed to make cross-origin requests to the REST server
	// (ex: "https://app.example.com", "https://*.example.com").
	// "*" allows every origin. At least one origin is required, the REST server fails to start on an empty list.
	// Set this to the origins of your frontends in production.
	// Through env, give a comma separated list (ex: CATALYST_REST_CORS="https://a.com,https://b.com").
	CORS []string `mapstructure:"cors"`
}

type Telemetry struct {
	Profile ProfilerConfig `mapstructure:"profiler"`
}

type ProfilerConfig struct {
	// Host is the interface the profiling server binds to.
	// Defaults to "127.0.0.1" so that the profiler is only reachable from inside the host/pod.
	// Set it to "0.0.0.0" (or "") to listen on all interfaces (ex: to reach it through `docker run -p`).
	Host string `mapstructure:"host"`
	// Port is the port the pprof/metrics HTTP server listens on.
	// Keep this on a non-public port (e.g. 6060) and never expose it externally.
	Port int `mapstructure:"port" validate:"min=80,max=65535"`
	// Enabled allows the telemetry server to be turned off entirely (e.g. in prod
	// environments where you rely on an external profiler instead).
	Enabled bool `mapstructure:"enabled"`
	// ReadTimeout is the HTTP read timeout for the telemetry server, in seconds.
	// Keep it high enough for long-running pprof captures (30s CPU profiles, etc.)
	ReadTimeout int `mapstructure:"readtimeout"`
}
