package partysvc

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mahdiidarabi/tss-wallet/internal/crypto"
	"github.com/mahdiidarabi/tss-wallet/internal/models"
	"github.com/mahdiidarabi/tss-wallet/internal/peers"
)

// CreateWalletParams are the fields CreateWallet needs. It's a named struct
// (rather than four bare arguments) so a caller can see at the call site
// which value is which.
type CreateWalletParams struct {
	Name         string
	Scheme       string
	MinSigners   int
	TotalParties int
}

// CreateWallet creates this node's local wallet row, or confirms an
// existing one matches. Wallet creation is an orchestration action: the
// coordinator fans it out to every party's POST /wallets, so every node
// ends up with the same wallet config. This method is the per-node half of
// that — it only touches this node's own DB.
//
// It is idempotent: creating the same wallet twice is fine; creating a
// wallet whose name already exists with different settings is a conflict.
func (s *Service) CreateWallet(p CreateWalletParams) (models.Wallet, error) {
	if !crypto.ValidateScheme(p.Scheme) {
		return models.Wallet{}, fmt.Errorf("scheme must be \"ecdsa\" or \"eddsa\": %w", ErrBadInput)
	}
	if p.MinSigners < 1 || p.MinSigners > p.TotalParties {
		return models.Wallet{}, fmt.Errorf("min_signers must be between 1 and total_parties: %w", ErrBadInput)
	}

	existing, err := s.FindWallet(p.Name)
	if err != nil {
		return models.Wallet{}, err
	}

	if existing == nil {
		wallet := models.Wallet{
			Name:         p.Name,
			Scheme:       p.Scheme,
			MinSigners:   p.MinSigners,
			TotalParties: p.TotalParties,
		}
		if err := s.DB.Create(&wallet).Error; err != nil {
			return models.Wallet{}, err
		}
		return wallet, nil
	}

	sameConfig := existing.Scheme == p.Scheme &&
		existing.MinSigners == p.MinSigners &&
		existing.TotalParties == p.TotalParties
	if !sameConfig {
		return models.Wallet{}, fmt.Errorf(
			"wallet already exists with different scheme/min_signers/total_parties: %w", ErrConflict)
	}
	return *existing, nil
}

// createWalletRequest is the JSON body of POST /wallets (the fan-out
// target). SelfIndex and Peers are wire-level fields the coordinator sends;
// they aren't part of the wallet itself, so they're validated here in the
// handler rather than inside CreateWallet.
type createWalletRequest struct {
	Name         string       `json:"name" binding:"required"`
	Scheme       string       `json:"scheme" binding:"required"`
	MinSigners   int          `json:"min_signers" binding:"required"`
	TotalParties int          `json:"total_parties" binding:"required"`
	SelfIndex    int          `json:"self_index"`
	Peers        []peers.Peer `json:"peers" binding:"required"`
}

func (s *Service) handleCreateWallet(c *gin.Context) {
	var req createWalletRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req.Peers) != req.TotalParties {
		c.JSON(http.StatusBadRequest, gin.H{"error": "peers list length must equal total_parties"})
		return
	}
	if req.SelfIndex != s.Cfg.SelfIndex {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "self_index in request does not match this node's configured SELF_INDEX",
		})
		return
	}

	wallet, err := s.CreateWallet(CreateWalletParams{
		Name:         req.Name,
		Scheme:       req.Scheme,
		MinSigners:   req.MinSigners,
		TotalParties: req.TotalParties,
	})
	if err != nil {
		c.JSON(statusFor(err), gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":            wallet.ID,
		"name":          wallet.Name,
		"scheme":        wallet.Scheme,
		"min_signers":   wallet.MinSigners,
		"total_parties": wallet.TotalParties,
	})
}
