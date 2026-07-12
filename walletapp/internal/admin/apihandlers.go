package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// The /api/* JSON endpoints are the programmatic (scriptable) equivalent of
// the orchestration buttons in the web UI. They exist only on
// coordinator-enabled nodes and, like the web UI, sit behind the admin
// basic-auth (see api.go). They only ever do fan-out of non-secret data —
// there is no /api endpoint that accepts words.

// createWalletAPIRequest matches IMPLEMENTATION_PLAN.md §9.2 POST /api/wallets.
type createWalletAPIRequest struct {
	Name         string `json:"name" binding:"required"`
	Scheme       string `json:"scheme" binding:"required"`
	MinSigners   int    `json:"min_signers" binding:"required"`
	TotalParties int    `json:"total_parties" binding:"required"`
}

func (s *Service) handleAPICreateWallet(c *gin.Context) {
	var req createWalletAPIRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	outcomes := s.CreateWallet(c.Request.Context(), CreateWalletRequest{
		Name:         req.Name,
		Scheme:       req.Scheme,
		MinSigners:   req.MinSigners,
		TotalParties: req.TotalParties,
	})
	c.JSON(http.StatusOK, gin.H{"results": peerOutcomesJSON(outcomes)})
}

// createMnemonicModelAPIRequest matches IMPLEMENTATION_PLAN.md §9.2
// POST /api/wallets/:w/mnemonics. Just a name — the scheme comes from the
// wallet, and there are no words here.
type createMnemonicModelAPIRequest struct {
	Name string `json:"name" binding:"required"`
}

func (s *Service) handleAPICreateMnemonicModel(c *gin.Context) {
	walletName := c.Param("wallet")
	var req createMnemonicModelAPIRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	outcomes, err := s.CreateMnemonicModel(c.Request.Context(), walletName, req.Name)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": peerOutcomesJSON(outcomes)})
}

// peerOutcomesJSON turns a fan-out result into a small JSON array showing,
// per party, whether that peer accepted the call.
func peerOutcomesJSON(outcomes []PeerOutcome) []gin.H {
	out := make([]gin.H, 0, len(outcomes))
	for _, o := range outcomes {
		row := gin.H{"party_index": o.PartyIndex, "ok": o.Err == nil}
		if o.Err != nil {
			row["error"] = o.Err.Error()
		}
		out = append(out, row)
	}
	return out
}
