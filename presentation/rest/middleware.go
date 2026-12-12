package rest

import (
	"fmt"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/kosatnkn/catalyst/v3/infra"
)

// loggerMiddleware returns a middleware that logs every request through the container's logger once it has been handled.
// A request with errors attached to its gin context (see `bindErrorToCtx`) is logged at Error, along with the errors.
// Any other request is logged at Debug.
//
// NOTE: the formatter returns an empty string, so gin's own access log writes nothing
// and every request line goes through `ctr.Logger` instead.
func loggerMiddleware(ctr *infra.Container) gin.HandlerFunc {
	return gin.LoggerWithFormatter(func(params gin.LogFormatterParams) string {
		if params.ErrorMessage != "" {
			ctr.Logger.Error(params.Request.Context(),
				fmt.Sprintf("method: %s, status: %d, path: %s, err: %s",
					params.Method,
					params.StatusCode,
					params.Path,
					infra.FormatMsg(params.ErrorMessage),
				),
			)
			return ""
		}

		ctr.Logger.Debug(params.Request.Context(),
			fmt.Sprintf("method: %s, status: %d, path: %s",
				params.Method,
				params.StatusCode,
				params.Path,
			),
		)
		return ""
	})
}

// corsMiddleware returns the CORS middleware for the given origins.
// It returns an error when no origins are given.
// The origins are validated here, because `cors.New` panics on an invalid config.
//
// NOTE: only the origins are configurable, adjust the rest of `c` as needed (https://github.com/gin-contrib/cors)
func corsMiddleware(origins []string) (gin.HandlerFunc, error) {
	if len(origins) == 0 {
		return nil, fmt.Errorf("rest, corsMiddleware: no origins provided")
	}

	c := cors.DefaultConfig()
	c.AllowOrigins = origins
	c.AllowWildcard = true // allows origins like "https://*.example.com"
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("rest, corsMiddleware: validation failed, %w", err)
	}

	return cors.New(c), nil
}
