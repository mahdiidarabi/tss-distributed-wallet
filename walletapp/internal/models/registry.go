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
	// autoIncrement:false matters here: party index 0 is a legitimate value,
	// but GORM's default behavior for an int primary key treats a zero value
	// as "let the DB assign it" (as if auto-incrementing), which drops index
	// 0 from inserts entirely. This tag disables that.
	PartyIndex int    `gorm:"column:party_index;primaryKey;autoIncrement:false"`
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

// BeforeCreate fills in a random ID before this row is inserted. GORM
// calls this automatically — see the long comment on assignUUID in
// uuid.go for why that is and how GORM finds it.
func (w *Wallet) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&w.ID)
}

// (There used to be a MnemonicPubkey "registry mirror" table here, where the
// coordinator collected every party's mnemonic public key. It was removed
// when word registration became fully local: the coordinator no longer sees
// any party's words OR public key. Each party's public key now lives only on
// that party, in its own my_mnemonics row. A future read-only "who has
// registered" overview could re-introduce a way to GET public keys from
// peers — but never words. See IMPLEMENTATION_PLAN.md §9.2, §10.)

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

// BeforeCreate: see the comment on Wallet's BeforeCreate above.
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

// BeforeCreate: see the comment on Wallet's BeforeCreate above.
func (j *Job) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&j.ID)
}

// RegistryTables lists every registry model, for AutoMigrate.
func RegistryTables() []any {
	return []any{
		&Peer{},
		&Wallet{},
		&Account{},
		&Job{},
	}
}
