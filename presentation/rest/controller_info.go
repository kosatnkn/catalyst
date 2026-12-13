package rest

import (
	"fmt"
	"net/http"
	"sync/atomic"

	"github.com/gin-gonic/gin"
	"github.com/kosatnkn/catalyst/v3/infra"
	"github.com/kosatnkn/catalyst/v3/metadata"
)

// Readiness states reported by the last `/readyz` probe.
const (
	stateUnknown int32 = iota // no probe yet
	stateReady
	stateNotReady
)

// infoController is the collection of handlers used to retrieve information about the service.
type infoController struct {
	ctr *infra.Container
	// lastReady holds the readiness state reported by the last probe (one of the state constants)
	lastReady atomic.Int32
}

// newInfoController creates a new instance of the controller.
func newInfoController(ctr *infra.Container) *infoController {
	return &infoController{
		ctr: ctr,
	}
}

// Info returns details of the microservice.
func (c *infoController) Info(ctx *gin.Context) {
	data := gin.H{
		"name":    metadata.Name(),
		"version": metadata.BuildInfo(),
		"purpose": metadata.BaseInfo(),
	}

	ctx.JSON(http.StatusOK, responseData(data, nil))
}

// Health to be used by the Kubernetes liveliness probe.
func (c *infoController) Health(ctx *gin.Context) {
	ctx.String(http.StatusOK, "ok")
}

// Ready to be used by the Kubernetes readiness probe.
//
// NOTE: probes arrive every few seconds for the lifetime of the service, so the state is logged
// at Info (ready) or Warn (not ready) only when it changes, and at Debug otherwise.
func (c *infoController) Ready(ctx *gin.Context) {
	rCtx := ctx.Request.Context()

	state, status, snapshot := stateReady, http.StatusOK, fmt.Sprintf("ready: [%s]", c.ctr.Readiness.String())
	if !c.ctr.Readiness.Ready() {
		state, status, snapshot = stateNotReady, http.StatusServiceUnavailable, fmt.Sprintf("not ready: [%s]", c.ctr.Readiness.String())
	}

	// Swap is atomic so that concurrent probes agree on a single transition
	switch prev := c.lastReady.Swap(state); {
	case prev == state:
		c.ctr.Logger.Debug(rCtx, snapshot)
	case state == stateReady:
		c.ctr.Logger.Info(rCtx, snapshot)
	default:
		c.ctr.Logger.Warn(rCtx, snapshot)
	}

	ctx.String(status, snapshot)
}
