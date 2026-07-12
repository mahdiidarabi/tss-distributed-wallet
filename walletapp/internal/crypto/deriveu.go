package crypto

import (
	"crypto/sha256"
	"math/big"
)

// DeriveU implements the deterministic-U derivation spec
// (IMPLEMENTATION_PLAN.md §8): mnemonic + child index + scheme -> the
// keygen input u_i, with bitLen forced to exactly 251 so it satisfies
// tss-lib's SetDeterministicU range check ([250,252] bits).
func DeriveU(mnemonic string, childIndex int, scheme Scheme) (*big.Int, error) {
	seed := Seed(mnemonic)
	k, _, err := DeriveChildKey(seed, scheme, childIndex)
	if err != nil {
		return nil, err
	}

	h := sha256.New()
	h.Write([]byte("tss-u|"))
	h.Write([]byte(scheme))
	h.Write([]byte("|"))
	h.Write(k[:])
	digest := h.Sum(nil)

	u := new(big.Int).SetBytes(digest)
	u.SetBit(u, 250, 1)
	for i := 251; i <= 255; i++ {
		u.SetBit(u, i, 0)
	}
	return u, nil
}
