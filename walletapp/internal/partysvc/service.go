// Package partysvc implements the party role: the work a single node does
// against its OWN database and secrets. It exposes this work two ways:
//   - as an HTTP API on :9000 (bearer-token auth) — see api.go — used both
//     for direct scripting and as the target of the coordinator's fan-out.
//   - as plain Go methods (CreateWallet, CreateMnemonicModel, RegisterWords,
//     GenerateChildren) that the admin web UI on :8080 calls in-process for
//     this node's own local actions.
//
// The business logic lives in the methods; the HTTP handlers are thin
// wrappers that parse a request, call a method, and turn the result (or
// error) into a response. See IMPLEMENTATION_PLAN.md §9.1.
package partysvc

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/mahdiidarabi/tss-wallet/internal/config"
	"github.com/mahdiidarabi/tss-wallet/internal/models"
	"gorm.io/gorm"
)

// These three sentinel errors let a service method say what KIND of failure
// happened without knowing anything about HTTP. The method wraps one of
// them with a human-readable message (e.g. fmt.Errorf("wallet not found:
// %s: %w", name, ErrNotFound)); a caller that cares about HTTP status uses
// statusFor() below, and a caller that just wants to show a message (the
// admin UI) uses err.Error(). errors.Is() sees through the wrapping.
var (
	ErrBadInput = errors.New("bad input") // -> 400
	ErrNotFound = errors.New("not found") // -> 404
	ErrConflict = errors.New("conflict")  // -> 409
)

// statusFor maps a service error to the HTTP status code the party API
// should return for it. Anything that isn't one of our sentinels is treated
// as an unexpected server-side failure (500).
func statusFor(err error) int {
	if errors.Is(err, ErrBadInput) {
		return http.StatusBadRequest
	}
	if errors.Is(err, ErrNotFound) {
		return http.StatusNotFound
	}
	if errors.Is(err, ErrConflict) {
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}

// Service holds everything the party handlers and methods need: this node's
// config (self index, peer registry, secrets) and its local database.
type Service struct {
	Cfg *config.Config
	DB  *gorm.DB
}

// New builds a party Service.
func New(cfg *config.Config, db *gorm.DB) *Service {
	return &Service{Cfg: cfg, DB: db}
}

// Healthy reports whether this node can serve requests: DB reachable.
func (s *Service) Healthy(ctx context.Context) error {
	sqlDB, err := s.DB.DB()
	if err != nil {
		return fmt.Errorf("getting sql.DB: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("pinging db: %w", err)
	}
	return nil
}

// FindWallet fetches a wallet by name, or returns (nil, nil) if there is no
// such wallet (gorm.ErrRecordNotFound just means "zero rows matched", which
// is a normal outcome here, not a database failure). Exported because the
// admin package looks up wallets through the party service.
func (s *Service) FindWallet(name string) (*models.Wallet, error) {
	var wallet models.Wallet
	err := s.DB.Where("name = ?", name).First(&wallet).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &wallet, nil
}

// findMnemonicModel fetches this node's own mnemonic-model row for
// (walletName, name), or returns (nil, nil) if it doesn't exist yet.
func (s *Service) findMnemonicModel(walletName, name string) (*models.MyMnemonic, error) {
	var model models.MyMnemonic
	err := s.DB.Where("wallet_name = ? AND name = ?", walletName, name).First(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &model, nil
}

// ListWallets returns every wallet this node holds, for the admin UI. On a
// party node these arrived via the coordinator's fan-out.
func (s *Service) ListWallets() ([]models.Wallet, error) {
	var wallets []models.Wallet
	err := s.DB.Order("created_at desc").Find(&wallets).Error
	return wallets, err
}

// ListMnemonicModels returns this node's own mnemonic models for a wallet,
// for the admin UI. Each row's MasterPubkey is empty until this node's
// operator registers the words locally (see RegisterWords).
func (s *Service) ListMnemonicModels(walletName string) ([]models.MyMnemonic, error) {
	var rows []models.MyMnemonic
	err := s.DB.Where("wallet_name = ?", walletName).Order("name").Find(&rows).Error
	return rows, err
}
