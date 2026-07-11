// Package db opens this node's Postgres connection and runs migrations.
// Each node has its own database (see deploy/initdb) so a node's secrets
// never live in another node's DB.
package db

import (
	"fmt"

	"github.com/mahdiidarabi/tss-wallet/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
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
