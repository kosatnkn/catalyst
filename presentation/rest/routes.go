package rest

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/kosatnkn/catalyst/v3/infra"
)

func newRouter(cfg infra.RESTConfig, ctr *infra.Container) (*gin.Engine, error) {
	configure(cfg, ctr)

	router := gin.New()

	// middleware
	router.Use(gin.Recovery())
	router.Use(loggerMiddleware(ctr))
	// add CORS middleware
	cors, err := corsMiddleware(cfg.CORS)
	if err != nil {
		return nil, fmt.Errorf("rest, newRouter: creation failure, %w", err)
	}
	router.Use(cors)

	// api info handlers
	registerInfoHandlers(router, ctr)
	// usecase handlers
	registerAccountHandlers(router, ctr)

	return router, nil
}

func registerInfoHandlers(router *gin.Engine, ctr *infra.Container) {
	info := newInfoController(ctr)

	router.GET("/", info.Info)
	router.GET("/healthz", info.Health)
	router.GET("/readyz", info.Ready)
}

func registerAccountHandlers(router *gin.Engine, ctr *infra.Container) {
	accounts := newAccountController(ctr)

	a := router.Group("/accounts")
	a.GET("", accounts.Get)
	a.POST("", accounts.Create)
}
