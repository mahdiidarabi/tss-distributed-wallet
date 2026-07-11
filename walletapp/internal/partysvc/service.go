// Package partysvc implements the party role, mounted on every node
// (:9000 by default): wallets/mnemonics/children/accounts/tss-message
// endpoints. See IMPLEMENTATION_PLAN.md §9.1.
package partysvc

import (
	"context"
	"fmt"

	"github.com/mahdiidarabi/tss-wallet/internal/config"
	"gorm.io/gorm"
)

// Service holds everything the party-role handlers need: this node's config
// (self index, peer registry, secrets) and its local database.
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
