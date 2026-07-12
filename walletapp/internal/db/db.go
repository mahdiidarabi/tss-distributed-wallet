// Package db opens this node's Postgres connection and runs migrations.
// Each node has its own database (see deploy/initdb) so a node's secrets
// never live in another node's DB.
package db

import (
	"fmt"

	"github.com/mahdiidarabi/tss-wallet/internal/models"
	"github.com/mahdiidarabi/tss-wallet/internal/peers"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// Open connects to Postgres using dsn and returns a ready *gorm.DB.
func Open(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("opening db: %w", err)
	}
	return db, nil
}

// AutoMigrate creates/updates every registry and secret table this node
// needs. Safe to run on every boot.
func AutoMigrate(db *gorm.DB) error {
	tables := append(models.RegistryTables(), models.SecretTables()...)
	if err := db.AutoMigrate(tables...); err != nil {
		return fmt.Errorf("migrating: %w", err)
	}
	return nil
}

// SeedPeers upserts the configured peer registry into the peers table, so
// it's visible for admin/display (IMPLEMENTATION_PLAN.md §6.1) without
// waiting for a wallet to be created. Safe to run on every boot.
func SeedPeers(db *gorm.DB, ps []peers.Peer) error {
	rows := make([]models.Peer, 0, len(ps))
	for _, p := range ps {
		rows = append(rows, models.Peer{PartyIndex: p.Index, BaseURL: p.BaseURL})
	}
	err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "party_index"}},
		DoUpdates: clause.AssignmentColumns([]string{"base_url"}),
	}).Create(&rows).Error
	if err != nil {
		return fmt.Errorf("seeding peers: %w", err)
	}
	return nil
}
