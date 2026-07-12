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

	// Fan-out targets (the coordinator calls these on every party):
	r.POST("/wallets", svc.handleCreateWallet)
	r.POST("/wallets/:wallet/mnemonics", svc.handleCreateMnemonicModel) // empty model, NO words

	// Local, per-party actions (also reachable directly here for scripting;
	// the coordinator never calls these — words stay on the owning node):
	r.POST("/wallets/:wallet/mnemonics/:mnemonic/register", svc.handleRegisterWords)
	r.POST("/wallets/:wallet/mnemonics/:mnemonic/children", svc.handleGenerateChildren)

	// Accounts, sessions, and /tss/message land here in later milestones
	// (§9.1, §14 phases 4-6).

	return r
}

// bearerAuth builds a Gin "middleware": a function that runs before every
// route registered after r.Use(...) in NewRouter above, and can stop the
// request there (c.AbortWithStatus) before it ever reaches the actual
// handler (like handleHealth). bearerAuth itself isn't the middleware —
// it's a function that *returns* one, so it can bake the correct token in
// once at startup instead of re-reading it on every request.
func bearerAuth(token string) gin.HandlerFunc {
	const prefix = "Bearer "
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, prefix) || strings.TrimPrefix(header, prefix) != token {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		// c.Next() means "this request is authorized, let it continue on
		// to whichever handler actually matches the URL."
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
