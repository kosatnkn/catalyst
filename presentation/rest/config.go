package rest

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/kosatnkn/catalyst/v3/infra"
)

func configure(cfg infra.RESTConfig, ctr *infra.Container) {
	// set running mode
	if cfg.Release {
		gin.SetMode(gin.ReleaseMode)
	}

	// set logging format of debug messages
	// NOTE: gin sends a printf style format with its args,
	// so format them together and flatten the result to keep the log line JSON friendly
	gin.DebugPrintFunc = func(format string, values ...any) {
		if msg := infra.FormatMsg(fmt.Sprintf(format, values...)); msg != "" {
			ctr.Logger.Debug(context.Background(), msg)
		}
	}

	// set logging format of debug route messages
	gin.DebugPrintRouteFunc = func(httpMethod, absolutePath, handlerName string, nuHandlers int) {
		ctr.Logger.Debug(context.Background(), fmt.Sprintf("method: %s, path: %s, handler: %s, handlerCount: %d",
			httpMethod, absolutePath, handlerName, nuHandlers))
	}
}
