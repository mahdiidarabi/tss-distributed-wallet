// Package coordinator implements the coordinator ("master") role, mounted
// only when COORDINATOR_ENABLED=true (:8080 by default): the admin panel
// and /api control endpoints that orchestrate keygen/sign across peers.
// See IMPLEMENTATION_PLAN.md §9.2, §10, §11.
//
// This role is optional per node but stateless with respect to other
// parties' secrets — it only needs the peer registry and public
// identifiers, so any node can act as coordinator for a given operation.
package coordinator

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mahdiidarabi/tss-wallet/internal/config"
)

// NewRouter builds the coordinator-role HTTP server.
func NewRouter(cfg *config.Config) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "self_index": cfg.SelfIndex})
	})

	// GoAdmin (§10) and the /api/* orchestration endpoints (§9.2, §11) land
	// here in later milestones (§14 phases 5, 6, 8, 9).

	return r
}
