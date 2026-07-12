package partysvc

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mahdiidarabi/tss-wallet/internal/crypto"
	"github.com/mahdiidarabi/tss-wallet/internal/models"
)

// A mnemonic goes through two separate steps, on purpose (see
// IMPLEMENTATION_PLAN.md §7):
//
//  1. CreateMnemonicModel — the coordinator fans this out to every party. It
//     creates an EMPTY slot: a name and a scheme, no words, no public key.
//  2. RegisterWords — the operator of THIS node runs this locally, on this
//     node's own admin panel. It's the ONLY step that touches words, and it
//     never leaves this node. It fills in the model's master public key.
//
// This split is the whole point: words never travel to or through the
// coordinator, only the empty {name, scheme} model does.

// CreateMnemonicModel creates (or confirms) the empty mnemonic-model row for
// (walletName, name) on this node. No words are involved.
func (s *Service) CreateMnemonicModel(walletName, name, scheme string) (models.MyMnemonic, error) {
	wallet, err := s.FindWallet(walletName)
	if err != nil {
		return models.MyMnemonic{}, err
	}
	if wallet == nil {
		return models.MyMnemonic{}, fmt.Errorf("wallet not found: %s: %w", walletName, ErrNotFound)
	}
	if wallet.Scheme != scheme {
		return models.MyMnemonic{}, fmt.Errorf(
			"scheme %q does not match wallet's scheme %q: %w", scheme, wallet.Scheme, ErrBadInput)
	}

	existing, err := s.findMnemonicModel(walletName, name)
	if err != nil {
		return models.MyMnemonic{}, err
	}
	if existing != nil {
		// Already created (this is a repeat of the fan-out). Nothing to do —
		// return it as-is, whether or not its words have since been
		// registered locally.
		return *existing, nil
	}

	model := models.MyMnemonic{
		WalletName:   walletName,
		Name:         name,
		Scheme:       scheme,
		MasterPubkey: "", // empty until RegisterWords runs locally
	}
	if err := s.DB.Create(&model).Error; err != nil {
		return models.MyMnemonic{}, err
	}
	return model, nil
}

// RegisterWords is the LOCAL, per-party step: given this party's own words
// for an already-created mnemonic model, it validates them, computes their
// master public key, and stores ONLY that public key. The words are used
// and discarded; they are never persisted or sent anywhere.
//
// It is idempotent for the same words, and rejects different words for a
// model that's already registered.
func (s *Service) RegisterWords(walletName, mnemonicName, words string) (masterPubkey string, err error) {
	model, err := s.findMnemonicModel(walletName, mnemonicName)
	if err != nil {
		return "", err
	}
	if model == nil {
		return "", fmt.Errorf(
			"mnemonic model %q does not exist yet (create it first): %w", mnemonicName, ErrNotFound)
	}
	if !crypto.ValidateMnemonic(words) {
		return "", fmt.Errorf("invalid BIP39 mnemonic: %w", ErrBadInput)
	}

	computed, err := crypto.MasterPubkey(words, crypto.Scheme(model.Scheme))
	if err != nil {
		return "", err
	}

	if model.MasterPubkey == "" {
		// First time registering words for this model: fill in the pubkey.
		model.MasterPubkey = computed
		if err := s.DB.Save(model).Error; err != nil {
			return "", err
		}
		return computed, nil
	}
	if model.MasterPubkey != computed {
		return "", fmt.Errorf(
			"different words are already registered for %q: %w", mnemonicName, ErrConflict)
	}
	// Same words as before: nothing to change, just confirm.
	return computed, nil
}

// ---- HTTP handlers (:9000, bearer auth) ----

// createMnemonicModelRequest is the body of POST /wallets/:wallet/mnemonics.
// Note there is NO mnemonic/words field here — this endpoint creates the
// empty model only.
type createMnemonicModelRequest struct {
	Name   string `json:"name" binding:"required"`
	Scheme string `json:"scheme" binding:"required"`
}

func (s *Service) handleCreateMnemonicModel(c *gin.Context) {
	walletName := c.Param("wallet")
	var req createMnemonicModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	model, err := s.CreateMnemonicModel(walletName, req.Name, req.Scheme)
	if err != nil {
		c.JSON(statusFor(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"name":       model.Name,
		"scheme":     model.Scheme,
		"registered": model.MasterPubkey != "",
	})
}

// registerWordsRequest is the body of POST
// /wallets/:wallet/mnemonics/:mnemonic/register. This endpoint is the
// direct (bearer-auth) way to register words with a party; the admin UI
// does the same thing by calling RegisterWords in-process.
type registerWordsRequest struct {
	Mnemonic string `json:"mnemonic" binding:"required"`
}

func (s *Service) handleRegisterWords(c *gin.Context) {
	walletName := c.Param("wallet")
	mnemonicName := c.Param("mnemonic")
	var req registerWordsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	pubkey, err := s.RegisterWords(walletName, mnemonicName, req.Mnemonic)
	if err != nil {
		c.JSON(statusFor(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"master_pubkey": pubkey})
}
