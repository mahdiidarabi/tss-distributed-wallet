package models

import "github.com/google/uuid"

// assignUUID fills id with a fresh UUIDv4 if it is empty, so callers don't
// have to depend on a Postgres-side generator (e.g. pgcrypto).
func assignUUID(id *string) error {
	if *id == "" {
		*id = uuid.NewString()
	}
	return nil
}
