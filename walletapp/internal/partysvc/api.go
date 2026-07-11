package partysvc

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// NewRouter builds the party-role HTTP server. Every route requires the
// shared internal bearer token (see IMPLEMENTATION_PLAN.md §9.1).
func NewRouter(svc *Service) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(bearerAuth(svc.Cfg.InternalToken))

	r.GET("/health", svc.handleHealth)

	// Wallets, mnemonics, children, accounts, sessions, and /tss/message
	// land here in later milestones (§9.1, §14 phases 3-6).

	return r
}

func bearerAuth(token string) gin.HandlerFunc {
	const prefix = "Bearer "
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, prefix) || strings.TrimPrefix(header, prefix) != token {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Next()
	}
}

func (s *Service) handleHealth(c *gin.Context) {
	if err := s.Healthy(c.Request.Context()); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "self_index": s.Cfg.SelfIndex})
}
