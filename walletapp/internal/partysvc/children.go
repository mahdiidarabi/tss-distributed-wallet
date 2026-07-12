package partysvc

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mahdiidarabi/tss-wallet/internal/crypto"
	"github.com/mahdiidarabi/tss-wallet/internal/models"
	"gorm.io/gorm"
)

// childResult is one derived child key: its index and public key. This is
// what GenerateChildren returns and what the API/admin show back.
type childResult struct {
	Index  int    `json:"index"`
	Pubkey string `json:"pubkey"`
}

// GenerateChildren is a LOCAL, per-party action (never relayed): given this
// party's own words for an already-registered mnemonic model, it derives
// child keys for indices [fromIndex, fromIndex+count) and stores each one's
// u_i encrypted. The words must match the model's registered public key.
func (s *Service) GenerateChildren(walletName, mnemonicName, words string, fromIndex, count int) ([]childResult, error) {
	if fromIndex < 0 {
		return nil, fmt.Errorf("from_index must be >= 0: %w", ErrBadInput)
	}
	if count < 1 {
		return nil, fmt.Errorf("count must be >= 1: %w", ErrBadInput)
	}

	model, err := s.findMnemonicModel(walletName, mnemonicName)
	if err != nil {
		return nil, err
	}
	if model == nil {
		return nil, fmt.Errorf("mnemonic model %q does not exist yet: %w", mnemonicName, ErrNotFound)
	}
	if model.MasterPubkey == "" {
		return nil, fmt.Errorf("register words for %q before generating children: %w", mnemonicName, ErrBadInput)
	}

	// Integrity check: the words supplied now must be the same ones that
	// were registered (their public key must match the stored one). This
	// stops a typo or wrong mnemonic from silently producing a different,
	// unrelated set of child keys.
	scheme := crypto.Scheme(model.Scheme)
	computed, err := crypto.MasterPubkey(words, scheme)
	if err != nil {
		return nil, err
	}
	if computed != model.MasterPubkey {
		return nil, fmt.Errorf(
			"supplied mnemonic does not match the words registered for %q: %w", mnemonicName, ErrBadInput)
	}

	children := make([]childResult, 0, count)
	for idx := fromIndex; idx < fromIndex+count; idx++ {
		result, err := s.deriveAndStoreChild(*model, words, scheme, idx)
		if err != nil {
			return nil, err
		}
		children = append(children, result)
	}
	return children, nil
}

// deriveAndStoreChild derives child key number childIndex from mnemonic and
// makes sure it is stored in the child_keys table. If it is already stored
// (this is a re-run of a previous call), it just double-checks the stored
// pubkey still matches instead of deriving and storing it again.
func (s *Service) deriveAndStoreChild(model models.MyMnemonic, mnemonic string, scheme crypto.Scheme, childIndex int) (childResult, error) {
	seed := crypto.Seed(mnemonic)
	_, pubkeyHex, err := crypto.DeriveChildKey(seed, scheme, childIndex)
	if err != nil {
		return childResult{}, fmt.Errorf("deriving child %d: %w", childIndex, err)
	}

	var existing models.ChildKey
	err = s.DB.Where("my_mnemonic_id = ? AND child_index = ?", model.ID, childIndex).First(&existing).Error

	// gorm.ErrRecordNotFound is GORM's way of saying "no row matched" — it
	// is not a real database error, so we handle it as the normal "this is
	// a new child key" case rather than as a failure.
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s.storeNewChild(model, mnemonic, scheme, childIndex, pubkeyHex)
	}
	if err != nil {
		return childResult{}, fmt.Errorf("looking up child %d: %w", childIndex, err)
	}
	if existing.ChildPubkey != pubkeyHex {
		return childResult{}, fmt.Errorf("child %d already exists with a different derived pubkey (data corruption?)", childIndex)
	}
	return childResult{Index: childIndex, Pubkey: existing.ChildPubkey}, nil
}

// storeNewChild derives u_i, encrypts it, and inserts a brand new
// child_keys row. Split out of deriveAndStoreChild so that function reads
// as a short list of cases rather than one long function.
func (s *Service) storeNewChild(model models.MyMnemonic, mnemonic string, scheme crypto.Scheme, childIndex int, pubkeyHex string) (childResult, error) {
	u, err := crypto.DeriveU(mnemonic, childIndex, scheme)
	if err != nil {
		return childResult{}, fmt.Errorf("deriving u for child %d: %w", childIndex, err)
	}
	encU, err := crypto.Encrypt(s.Cfg.EncKey, u.Bytes())
	if err != nil {
		return childResult{}, fmt.Errorf("encrypting u for child %d: %w", childIndex, err)
	}
	childKey := models.ChildKey{
		MyMnemonicID: model.ID,
		ChildIndex:   childIndex,
		ChildPubkey:  pubkeyHex,
		EncU:         encU,
	}
	if err := s.DB.Create(&childKey).Error; err != nil {
		return childResult{}, fmt.Errorf("storing child %d: %w", childIndex, err)
	}
	return childResult{Index: childIndex, Pubkey: pubkeyHex}, nil
}

// ---- HTTP handler (:9000, bearer auth) ----

type generateChildrenRequest struct {
	Mnemonic  string `json:"mnemonic" binding:"required"`
	FromIndex int    `json:"from_index"`
	Count     int    `json:"count" binding:"required"`
}

func (s *Service) handleGenerateChildren(c *gin.Context) {
	walletName := c.Param("wallet")
	mnemonicName := c.Param("mnemonic")
	var req generateChildrenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	children, err := s.GenerateChildren(walletName, mnemonicName, req.Mnemonic, req.FromIndex, req.Count)
	if err != nil {
		c.JSON(statusFor(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"children": children})
}
