// Package models defines the two families of tables every node's DB holds:
// registry tables (public, replicated best-effort across nodes) in this
// file, and secret tables (local to this node, encrypted at rest) in
// secret.go. See IMPLEMENTATION_PLAN.md §6.
package models

import (
	"time"

	"gorm.io/gorm"
)

// Peer mirrors the PEERS env config, kept in the DB for admin/display only.
// The live registry used for routing comes from config.Config.Peers.
type Peer struct {
	PartyIndex int    `gorm:"column:party_index;primaryKey"`
	BaseURL    string `gorm:"column:base_url"`
	Moniker    string `gorm:"column:moniker"`
}

// Wallet is a named config container carrying its own m-of-n threshold.
type Wallet struct {
	ID           string `gorm:"type:uuid;primaryKey"`
	Name         string `gorm:"uniqueIndex"`
	Scheme       string // "ecdsa" | "eddsa"
	MinSigners   int    // m
	TotalParties int    // n
	CreatedAt    time.Time
}

func (w *Wallet) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&w.ID)
}

// MnemonicPubkey is the public key collected from one party's mnemonic;
// words themselves are never sent to or stored by any other party.
type MnemonicPubkey struct {
	ID         string `gorm:"type:uuid;primaryKey"`
	WalletID   string `gorm:"type:uuid;index;uniqueIndex:idx_mnemonic_pubkey"`
	Name       string `gorm:"uniqueIndex:idx_mnemonic_pubkey"`
	PartyIndex int    `gorm:"uniqueIndex:idx_mnemonic_pubkey"`
	PubkeyHex  string
}

func (m *MnemonicPubkey) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&m.ID)
}

// Account is the result of one TSS keygen for (wallet, mnemonic, child_index).
type Account struct {
	ID           string `gorm:"type:uuid;primaryKey"`
	WalletID     string `gorm:"type:uuid;uniqueIndex:idx_account"`
	MnemonicName string `gorm:"uniqueIndex:idx_account"`
	ChildIndex   int    `gorm:"uniqueIndex:idx_account"`
	Scheme       string
	PubkeyHex    string // group key Y, agreed by all parties
	Status       string // "pending" | "ready" | "failed"
	CreatedAt    time.Time
}

func (a *Account) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&a.ID)
}

// Job is an audit record of a keygen/sign request. It never stores words.
type Job struct {
	ID         string `gorm:"type:uuid;primaryKey"`
	Type       string
	WalletID   string `gorm:"type:uuid"`
	AccountID  string `gorm:"type:uuid"`
	Status     string
	Request    JSON
	Result     JSON
	Error      string
	CreatedAt  time.Time
	FinishedAt *time.Time
}

func (j *Job) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&j.ID)
}

// RegistryTables lists every registry model, for AutoMigrate.
func RegistryTables() []interface{} {
	return []interface{}{
		&Peer{},
		&Wallet{},
		&MnemonicPubkey{},
		&Account{},
		&Job{},
	}
}
