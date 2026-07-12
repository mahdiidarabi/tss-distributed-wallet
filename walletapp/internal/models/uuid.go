package models

import "github.com/google/uuid"

// assignUUID fills id with a fresh random UUID if it is empty, so callers
// don't have to depend on a Postgres-side generator (e.g. the pgcrypto
// extension's gen_random_uuid()).
//
// It's called from the BeforeCreate methods you'll find in registry.go and
// secret.go (one per model, e.g. func (w *Wallet) BeforeCreate(...)). You
// won't find any code that calls BeforeCreate directly — GORM finds and
// calls it automatically, right before running an INSERT, for any model
// type that has a method with that exact name and signature. This is the
// same "implicit interface" mechanism explained in json.go: GORM doesn't
// know about Wallet or ChildKey specifically, it just checks whether
// whatever type you handed to Create(...) happens to have a
// BeforeCreate(*gorm.DB) error method, and calls it if so.
//
// It returns an error (always nil here) only because that's the exact
// method signature GORM looks for — we're not choosing to ignore real
// errors, this function just never has one to report.
func assignUUID(id *string) error {
	if *id == "" {
		*id = uuid.NewString()
	}
	return nil
}
