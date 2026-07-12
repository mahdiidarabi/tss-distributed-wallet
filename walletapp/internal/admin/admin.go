package admin

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// This file has the web-page handlers for the admin panel. They fall into
// two groups, matching §10 of the plan:
//
//   - LOCAL handlers (handleAdminRegisterWords*, handleAdminChildren*) act on
//     THIS node only, by calling s.Party methods in-process. Words entered
//     here never leave the node. Mounted on every node.
//   - ORCHESTRATION handlers (handleAdminCreateWallet,
//     handleAdminCreateMnemonicModel) fan out to all peers. Mounted only on
//     coordinator-enabled nodes.
//
// Every handler renders one of the templates in templates.go.

// ---- Views (local reads; every node) ----

func (s *Service) handleAdminWalletsList(c *gin.Context) {
	wallets, err := s.Party.ListWallets()
	if err != nil {
		c.String(http.StatusInternalServerError, "%s", err.Error())
		return
	}
	_ = walletsTmpl.Execute(c.Writer, gin.H{
		"Wallets":             wallets,
		"IsCoordinator":       s.Cfg.CoordinatorEnabled,
		"DefaultTotalParties": len(s.Cfg.Peers),
	})
}

func (s *Service) handleAdminWalletDetail(c *gin.Context) {
	name := c.Param("name")
	wallet, err := s.Party.FindWallet(name)
	if err != nil {
		c.String(http.StatusInternalServerError, "%s", err.Error())
		return
	}
	if wallet == nil {
		c.String(http.StatusNotFound, "wallet not found: %s", name)
		return
	}
	// These are THIS node's own mnemonic models. Each one's IsRegistered()
	// tells the template whether this node has registered its words yet.
	models, err := s.Party.ListMnemonicModels(name)
	if err != nil {
		c.String(http.StatusInternalServerError, "%s", err.Error())
		return
	}
	_ = walletDetailTmpl.Execute(c.Writer, gin.H{
		"Wallet":        wallet,
		"Models":        models,
		"SelfIndex":     s.Cfg.SelfIndex,
		"IsCoordinator": s.Cfg.CoordinatorEnabled,
	})
}

// ---- Local actions (words stay on this node; every node) ----

func (s *Service) handleAdminRegisterWordsForm(c *gin.Context) {
	_ = registerWordsFormTmpl.Execute(c.Writer, gin.H{
		"WalletName":   c.Param("name"),
		"MnemonicName": c.Param("mnemonic"),
		"SelfIndex":    s.Cfg.SelfIndex,
	})
}

func (s *Service) handleAdminRegisterWords(c *gin.Context) {
	walletName := c.Param("name")
	mnemonicName := c.Param("mnemonic")
	words := c.PostForm("mnemonic")

	backHref := "/admin/wallets/" + walletName
	if words == "" {
		s.renderResult(c, "Register words", "", "please paste this node's mnemonic words", backHref)
		return
	}

	// Called in-process on this node's own party service — no network, no
	// other node ever sees these words.
	pubkey, err := s.Party.RegisterWords(walletName, mnemonicName, words)
	if err != nil {
		s.renderResult(c, "Register words: "+mnemonicName, "", err.Error(), backHref)
		return
	}
	s.renderResult(c, "Register words: "+mnemonicName,
		"Registered. This node's master public key: "+pubkey, "", backHref)
}

func (s *Service) handleAdminChildrenForm(c *gin.Context) {
	_ = childrenFormTmpl.Execute(c.Writer, gin.H{
		"WalletName":   c.Param("name"),
		"MnemonicName": c.Param("mnemonic"),
		"SelfIndex":    s.Cfg.SelfIndex,
	})
}

func (s *Service) handleAdminGenerateChildren(c *gin.Context) {
	walletName := c.Param("name")
	mnemonicName := c.Param("mnemonic")
	fromIndex, _ := strconv.Atoi(c.PostForm("from_index"))
	count, _ := strconv.Atoi(c.PostForm("count"))
	words := c.PostForm("mnemonic")

	backHref := "/admin/wallets/" + walletName
	formHref := "/admin/wallets/" + walletName + "/mnemonics/" + mnemonicName + "/children"
	if words == "" {
		_ = childrenResultTmpl.Execute(c.Writer, gin.H{
			"Title": "Generate children", "Error": "please paste this node's mnemonic words", "BackHref": formHref,
		})
		return
	}

	children, err := s.Party.GenerateChildren(walletName, mnemonicName, words, fromIndex, count)
	if err != nil {
		_ = childrenResultTmpl.Execute(c.Writer, gin.H{
			"Title": "Generate children", "Error": err.Error(), "BackHref": formHref,
		})
		return
	}
	_ = childrenResultTmpl.Execute(c.Writer, gin.H{
		"Title":    "Generate children: " + walletName + " / " + mnemonicName,
		"Children": children,
		"BackHref": backHref,
	})
}

// ---- Orchestration actions (fan out; coordinator-enabled nodes only) ----

func (s *Service) handleAdminCreateWallet(c *gin.Context) {
	name := c.PostForm("name")
	scheme := c.PostForm("scheme")
	minSigners, _ := strconv.Atoi(c.PostForm("min_signers"))
	totalParties, _ := strconv.Atoi(c.PostForm("total_parties"))

	if name == "" {
		s.renderResult(c, "Create wallet", "", "wallet name is required", "/admin/wallets")
		return
	}
	outcomes := s.CreateWallet(c.Request.Context(), CreateWalletRequest{
		Name: name, Scheme: scheme, MinSigners: minSigners, TotalParties: totalParties,
	})
	s.renderFanout(c, "Create wallet: "+name, outcomes, "/admin/wallets/"+name)
}

func (s *Service) handleAdminCreateMnemonicModel(c *gin.Context) {
	walletName := c.Param("name")
	name := c.PostForm("name")

	backHref := "/admin/wallets/" + walletName
	if name == "" {
		s.renderResult(c, "Create mnemonic model", "", "mnemonic name is required", backHref)
		return
	}
	outcomes, err := s.CreateMnemonicModel(c.Request.Context(), walletName, name)
	if err != nil {
		s.renderResult(c, "Create mnemonic model: "+name, "", err.Error(), backHref)
		return
	}
	s.renderFanout(c, "Create mnemonic model: "+name, outcomes, backHref)
}

// ---- small render helpers ----

// renderResult shows a single success message or a single error, with a
// "back" link. Used for the local actions and simple validation failures.
func (s *Service) renderResult(c *gin.Context, title, okMessage, errMessage, backHref string) {
	_ = resultTmpl.Execute(c.Writer, gin.H{
		"Title": title, "OK": okMessage, "Error": errMessage, "BackHref": backHref,
	})
}

// renderFanout shows a per-peer outcome table, used after an orchestration
// action that touched every node.
func (s *Service) renderFanout(c *gin.Context, title string, outcomes []PeerOutcome, backHref string) {
	rows := make([]gin.H, 0, len(outcomes))
	for _, o := range outcomes {
		detail := ""
		if o.Err != nil {
			detail = o.Err.Error()
		}
		rows = append(rows, gin.H{"PartyIndex": o.PartyIndex, "Ok": o.Err == nil, "Detail": detail})
	}
	_ = fanoutResultTmpl.Execute(c.Writer, gin.H{"Title": title, "Rows": rows, "BackHref": backHref})
}
