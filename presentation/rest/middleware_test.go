package rest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestCORSMiddlewareConfig checks that corsMiddleware rejects an empty origin list and an origin without a scheme,
// and accepts "*", explicit origins and wildcard subdomains.
func TestCORSMiddlewareConfig(t *testing.T) {
	tests := []struct {
		name    string
		origins []string
		wantErr bool
	}{
		{name: "no origins", origins: nil, wantErr: true},
		{name: "empty list", origins: []string{}, wantErr: true},
		{name: "origin without a scheme", origins: []string{"app.example.com"}, wantErr: true},
		{name: "all origins", origins: []string{"*"}},
		{name: "explicit origins", origins: []string{"https://app.example.com", "http://localhost:3000"}},
		{name: "wildcard subdomain", origins: []string{"https://*.example.com"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mw, err := corsMiddleware(tc.origins)
			if (err != nil) != tc.wantErr {
				t.Fatalf("corsMiddleware() error = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && mw == nil {
				t.Error("corsMiddleware() returned a nil middleware without an error")
			}
		})
	}
}

// TestCORSMiddlewareOrigins sends requests through the CORS middleware and checks the status code and
// Access-Control-Allow-Origin header for allowed and unlisted origins.
func TestCORSMiddlewareOrigins(t *testing.T) {
	tests := []struct {
		name       string
		origins    []string
		origin     string
		wantStatus int
		wantHeader string // expected Access-Control-Allow-Origin
	}{
		{name: "all origins", origins: []string{"*"}, origin: "https://evil.test", wantStatus: http.StatusOK, wantHeader: "*"},
		{name: "listed origin", origins: []string{"https://app.example.com"}, origin: "https://app.example.com", wantStatus: http.StatusOK, wantHeader: "https://app.example.com"},
		{name: "wildcard subdomain", origins: []string{"https://*.example.com"}, origin: "https://api.example.com", wantStatus: http.StatusOK, wantHeader: "https://api.example.com"},
		{name: "unlisted origin", origins: []string{"https://app.example.com"}, origin: "https://evil.test", wantStatus: http.StatusForbidden, wantHeader: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mw, err := corsMiddleware(tc.origins)
			if err != nil {
				t.Fatalf("corsMiddleware() unexpected error: %v", err)
			}
			router := gin.New()
			router.Use(mw)
			router.GET("/", func(ctx *gin.Context) { ctx.String(http.StatusOK, "ok") })

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Origin", tc.origin)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tc.wantHeader {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tc.wantHeader)
			}
		})
	}
}

// TestLoggerMiddleware checks that a request is logged once, at Debug when it succeeds,
// and at Error with the flattened error message when the handler binds an error to the context.
func TestLoggerMiddleware(t *testing.T) {
	ctr, logger, _ := newTestContainer()

	router := gin.New()
	router.Use(loggerMiddleware(ctr))
	router.GET("/ok", func(ctx *gin.Context) { ctx.String(http.StatusOK, "ok") })
	router.GET("/fail", func(ctx *gin.Context) {
		bindErrorToCtx(ctx, errTest("boom\nwith detail"), http.StatusUnprocessableEntity)
	})

	tests := []struct {
		path      string
		wantLevel string
	}{
		{path: "/ok", wantLevel: "debug"},
		{path: "/fail", wantLevel: "error"},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tc.path, nil))

			logger.mu.Lock()
			entries := logger.entries
			logger.entries = nil
			logger.mu.Unlock()

			if len(entries) != 1 {
				t.Fatalf("logged %d entries, want 1: %v", len(entries), entries)
			}
			if entries[0].level != tc.wantLevel {
				t.Errorf("logged at %q, want %q", entries[0].level, tc.wantLevel)
			}
			if tc.wantLevel == "error" && entries[0].msg != "method: GET, status: 422, path: /fail, err: Error #01: boom,with detail" {
				t.Errorf("error log = %q, want the flattened error with method, status and path", entries[0].msg)
			}
		})
	}
}

// errTest is a plain error type for tests.
type errTest string

// Error returns the error message.
func (e errTest) Error() string { return string(e) }
