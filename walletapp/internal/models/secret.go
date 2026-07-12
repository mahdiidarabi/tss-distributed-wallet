package models

import (
	"time"

	"gorm.io/gorm"
)

// MyMnemonic anchors this party's own mnemonic by its public key only —
// the words themselves are never persisted anywhere.
type MyMnemonic struct {
	ID           string `gorm:"type:uuid;primaryKey"`
	WalletName   string `gorm:"uniqueIndex:idx_my_mnemonic"`
	Name         string `gorm:"uniqueIndex:idx_my_mnemonic"` // "mnemonic-1"
	Scheme       string
	MasterPubkey string // integrity anchor
}

// IsRegistered reports whether this node's operator has registered the
// actual words for this mnemonic model yet. A model starts life empty
// (created by the coordinator's fan-out); MasterPubkey stays "" until the
// owning party runs RegisterWords locally. Used by the admin templates to
// show "registered" vs "not registered" and which action to offer.
func (m MyMnemonic) IsRegistered() bool {
	return m.MasterPubkey != ""
}

// BeforeCreate fills in a random ID before insert. GORM calls this
// automatically for every model that has one of these methods — see the
// long explanation on assignUUID in uuid.go.
func (m *MyMnemonic) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&m.ID)
}

// ChildKey is the pre-generated "feed": the per-party keygen input u_i at a
// given child index, encrypted at rest. See §8 for the derivation spec.
type ChildKey struct {
	ID           string `gorm:"type:uuid;primaryKey"`
	MyMnemonicID string `gorm:"type:uuid;uniqueIndex:idx_child_key"`
	ChildIndex   int    `gorm:"uniqueIndex:idx_child_key"`
	ChildPubkey  string
	EncU         []byte // AES-256-GCM(big-endian u_i)
}

// BeforeCreate: see the comment on MyMnemonic's BeforeCreate above.
func (c *ChildKey) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&c.ID)
}

// KeyShare is this party's encrypted TSS share for one account, plus enough
// metadata to cross-check it against the account's group pubkey.
type KeyShare struct {
	ID           string `gorm:"type:uuid;primaryKey"`
	WalletName   string `gorm:"uniqueIndex:idx_key_share"`
	MnemonicName string `gorm:"uniqueIndex:idx_key_share"`
	ChildIndex   int    `gorm:"uniqueIndex:idx_key_share"`
	Scheme       string
	PartyIndex   int
	PubkeyHex    string // account Y, cross-check
	EncSaveData  []byte // AES-256-GCM(json(LocalPartySaveData))
}

// BeforeCreate: see the comment on MyMnemonic's BeforeCreate above.
func (k *KeyShare) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&k.ID)
}

// PreParams caches the expensive Paillier safe-prime generation ECDSA
// keygen needs, so it only has to run once per node. EdDSA needs none.
type PreParams struct {
	ID           string `gorm:"type:uuid;primaryKey"`
	EncPreParams []byte
	CreatedAt    time.Time
}

// BeforeCreate: see the comment on MyMnemonic's BeforeCreate above.
func (p *PreParams) BeforeCreate(tx *gorm.DB) error {
	return assignUUID(&p.ID)
}

// Session is the local half of the two-phase coordination state machine
// (prepare/propose -> confirm -> commit -> result). See §11.
//
// Unlike every other model in this file, Session has no BeforeCreate
// method, and that's intentional, not an oversight: its ID is always the
// session_id the coordinator already generated and sent us, never one we
// make up ourselves.
type Session struct {
	ID           string `gorm:"type:uuid;primaryKey"` // session_id, coordinator-assigned
	Type         string // "keygen" | "sign"
	WalletName   string
	MnemonicName string
	ChildIndex   int
	Scheme       string
	DigestHex    string // sign only
	Peers        JSON
	SelfIndex    int
	Status       string
	PubkeyHex    string // keygen result
	SigR         string // sign result
	SigS         string // sign result
	Error        string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// SecretTables lists every secret model, for AutoMigrate.
func SecretTables() []any {
	return []any{
		&MyMnemonic{},
		&ChildKey{},
		&KeyShare{},
		&PreParams{},
		&Session{},
	}
}
