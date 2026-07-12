package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/mahdiidarabi/tss-wallet/internal/config"
	"github.com/mahdiidarabi/tss-wallet/internal/partysvc"
)

// NewRouter builds the admin HTTP server that runs on EVERY node (:8080).
// It always mounts /health and the LOCAL admin pages (register this node's
// words, generate this node's children, view local state). It additionally
// mounts the ORCHESTRATION routes (fan-out create-wallet / create-mnemonic-
// model, and the /api equivalents) only when this node is coordinator-
// enabled. See IMPLEMENTATION_PLAN.md §9.2, §10.
func NewRouter(cfg *config.Config, party *partysvc.Service) *gin.Engine {
	svc := New(cfg, party)

	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "self_index": cfg.SelfIndex})
	})

	// gin.BasicAuth(...) returns a middleware — a function that runs before
	// every request to this group and can reject it early. Any request
	// without the matching ADMIN_USER/ADMIN_PASS gets an automatic 401
	// before any handler below runs. This guards the whole web UI.
	adminAuth := gin.BasicAuth(gin.Accounts{cfg.AdminUser: cfg.AdminPass})

	// Local admin pages — on every node. These let the operator of THIS node
	// register its own words and generate its own children (in-process; words
	// never leave the node), and view what this node holds.
	adminGroup := r.Group("/admin", adminAuth)
	{
		adminGroup.GET("/wallets", svc.handleAdminWalletsList)
		adminGroup.GET("/wallets/:name", svc.handleAdminWalletDetail)
		adminGroup.GET("/wallets/:name/mnemonics/:mnemonic/register", svc.handleAdminRegisterWordsForm)
		adminGroup.POST("/wallets/:name/mnemonics/:mnemonic/register", svc.handleAdminRegisterWords)
		adminGroup.GET("/wallets/:name/mnemonics/:mnemonic/children", svc.handleAdminChildrenForm)
		adminGroup.POST("/wallets/:name/mnemonics/:mnemonic/children", svc.handleAdminGenerateChildren)

		// Orchestration pages — only on coordinator-enabled nodes. These fan
		// out to every party; a party-only node doesn't get them (and its
		// template hides the corresponding forms).
		if cfg.CoordinatorEnabled {
			adminGroup.POST("/wallets", svc.handleAdminCreateWallet)
			adminGroup.POST("/wallets/:name/mnemonics", svc.handleAdminCreateMnemonicModel)
		}
	}

	// Programmatic orchestration API — only on coordinator-enabled nodes,
	// behind the same basic-auth as the web UI (so it is NOT open to the
	// world). Fan-out of non-secret data only; no endpoint here takes words.
	if cfg.CoordinatorEnabled {
		api := r.Group("/api", adminAuth)
		{
			api.POST("/wallets", svc.handleAPICreateWallet)
			api.POST("/wallets/:wallet/mnemonics", svc.handleAPICreateMnemonicModel)
			// /api/accounts, /api/accounts/:id/sign, /api/recover -> later
			// milestones (§9.2, §11, §12).
		}
	}

	return r
}
