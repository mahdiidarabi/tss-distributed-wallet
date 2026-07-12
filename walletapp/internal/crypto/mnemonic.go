// Package crypto implements the deterministic key-derivation pipeline this
// wallet is built on: mnemonic -> seed -> per-scheme child key -> u_i feed.
// Words are only ever handled transiently by callers; nothing in this
// package persists them. See IMPLEMENTATION_PLAN.md §7, §8.
package crypto

import (
	"github.com/tyler-smith/go-bip39"
)

// Scheme identifies which curve/signature scheme a wallet uses.
type Scheme string

const (
	SchemeECDSA Scheme = "ecdsa" // secp256k1, BIP32 path m/44'/60'/0'/0/i
	SchemeEdDSA Scheme = "eddsa" // ed25519, SLIP-0010 path m/44'/501'/i'
)

// ValidateScheme reports whether s is a scheme this wallet supports.
func ValidateScheme(s string) bool {
	return Scheme(s) == SchemeECDSA || Scheme(s) == SchemeEdDSA
}

// ValidateMnemonic reports whether mnemonic is a well-formed BIP39 phrase.
func ValidateMnemonic(mnemonic string) bool {
	return bip39.IsMnemonicValid(mnemonic)
}

// Seed turns a BIP39 mnemonic into its 64-byte seed. No passphrase is used
// (empty string), so recovery only ever needs the words themselves.
func Seed(mnemonic string) []byte {
	return bip39.NewSeed(mnemonic, "")
}

// MasterPubkey derives the depth-0 (un-derived) master key for the given
// scheme directly from the mnemonic and returns its compressed-hex public
// key. This is the "integrity anchor" stored in my_mnemonics.master_pubkey
// (IMPLEMENTATION_PLAN.md §6.2): it's cheap to recompute from the words and
// lets a party detect if the wrong mnemonic was supplied on a later call.
func MasterPubkey(mnemonic string, scheme Scheme) (string, error) {
	seed := Seed(mnemonic)
	_, pubkeyHex, err := MasterKey(seed, scheme)
	if err != nil {
		return "", err
	}
	return pubkeyHex, nil
}
