package crypto

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"fmt"

	secp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"
)

// This file turns one BIP39 seed (64 random-ish bytes) into many different
// "child" private keys, in a way that is:
//   - deterministic: the same seed + same path always gives the same key,
//     forever, on any machine.
//   - one-way-ish: you can't go from a child key back to the seed, or from
//     one child key to a sibling child key.
//
// There are two unrelated algorithms here, one per signature scheme, because
// ECDSA (secp256k1) and EdDSA (ed25519) don't share the same math:
//   - BIP32, for secp256k1 (Bitcoin/Ethereum-style keys).
//   - SLIP-0010, for ed25519. This is a variant of BIP32 that only supports
//     "hardened" derivation (explained below), because plain ed25519 keys
//     don't support the "non-hardened" trick BIP32 normally uses.
//
// Both algorithms share the same shape: start from a "master key" (derived
// straight from the seed), then repeatedly apply "child key derivation"
// (often abbreviated CKD in BIP32 material) once per path segment, using
// each step's output as the input to the next step. A path like
// m/44'/60'/0'/0/3 means: start at master, derive index 44 (hardened),
// then from that derive index 60 (hardened), then 0 (hardened), then 0
// (not hardened), then 3 (not hardened). By the end you have one specific
// child key, and doing the exact same walk again reproduces it exactly.
//
// "Hardened" (written with a trailing ' in the path, e.g. 44') just means
// a different formula is used at that step — one that only needs the
// *private* key to compute, never the public key. BIP32 also has a
// "non-hardened" formula that can derive child *public* keys without ever
// touching a private key, which is a useful property for some wallets, but
// we don't rely on that property here, and ed25519/SLIP-0010 doesn't
// support it at all — every ed25519 step in this file is hardened.

// hardened turns a plain path index (like 44) into the "hardened" form
// BIP32/SLIP-0010 expect on the wire (like 44'). It does this by setting
// the top bit of the 32-bit index, which is how the spec distinguishes
// "44" from "44'" — they're both stored as a uint32, just in different
// numeric ranges (0x80000000 and above means hardened).
func hardened(i uint32) uint32 {
	return i | 0x80000000
}

// ser32 encodes a uint32 as 4 bytes, most-significant byte first. BIP32
// calls this "ser32"; it's just how a path index gets mixed into the HMAC
// input below — HMAC takes bytes, not numbers, so every number we feed it
// has to be turned into bytes first, always the same way.
func ser32(i uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, i)
	return b
}

// hmacSHA512 is the one cryptographic building block both BIP32 and
// SLIP-0010 are built out of. Think of it as a one-way mixing function:
// given a secret "key" and some "data", it produces 64 bytes that are
// unpredictable unless you already know the key. Both algorithms below
// use it to mix a parent key + a path step into a child key.
func hmacSHA512(key, data []byte) []byte {
	mac := hmac.New(sha512.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

// MasterKey derives the depth-0 key for the given scheme directly from a
// BIP39 seed — i.e. the key you'd get by *not* applying any path steps at
// all. This is used for the "master pubkey" integrity anchor (see
// mnemonic.go): it's cheap to recompute from just the mnemonic, and lets a
// party notice "these aren't the words I registered before."
func MasterKey(seed []byte, scheme Scheme) (privMaterial [32]byte, pubkeyHex string, err error) {
	switch scheme {
	case SchemeECDSA:
		key, _, err := masterSecp256k1(seed)
		if err != nil {
			return [32]byte{}, "", err
		}
		return key, pubkeyHexSecp256k1(key), nil
	case SchemeEdDSA:
		key, _ := masterEd25519(seed)
		return key, pubkeyHexEd25519(key), nil
	default:
		return [32]byte{}, "", fmt.Errorf("unknown scheme %q", scheme)
	}
}

// DeriveChildKey walks the scheme's fixed derivation path down to
// childIndex and returns the 32-byte child private key material plus its
// compressed-hex public key. Paths (IMPLEMENTATION_PLAN.md §8):
//
//	ecdsa: m/44'/60'/0'/0/childIndex   (BIP32, secp256k1)
//	eddsa: m/44'/501'/childIndex'      (SLIP-0010, ed25519; hardened-only)
//
// "Walking the path" just means: compute the master key, then feed it
// through one child-derivation step per path segment, using the previous
// step's output as the next step's input. The last output is the answer.
func DeriveChildKey(seed []byte, scheme Scheme, childIndex int) (privMaterial [32]byte, pubkeyHex string, err error) {
	if childIndex < 0 {
		return [32]byte{}, "", fmt.Errorf("child index must be >= 0, got %d", childIndex)
	}
	index := uint32(childIndex)

	switch scheme {
	case SchemeECDSA:
		key, chainCode, err := masterSecp256k1(seed)
		if err != nil {
			return [32]byte{}, "", err
		}
		// Path m/44'/60'/0'/0/childIndex: the first three steps are
		// hardened (44', 60', 0'), the last two are not (0, childIndex).
		// We just apply the steps one after another, always feeding the
		// previous step's (key, chainCode) into the next call.
		for _, step := range []uint32{hardened(44), hardened(60), hardened(0), 0, index} {
			key, chainCode, err = ckdPrivSecp256k1(key, chainCode, step)
			if err != nil {
				return [32]byte{}, "", err
			}
		}
		return key, pubkeyHexSecp256k1(key), nil

	case SchemeEdDSA:
		key, chainCode := masterEd25519(seed)
		// Path m/44'/501'/childIndex': every step is hardened for
		// ed25519 (SLIP-0010 doesn't define a non-hardened option), so
		// we call hardened() on all three, including childIndex.
		for _, step := range []uint32{hardened(44), hardened(501), hardened(index)} {
			key, chainCode = ckdPrivEd25519(key, chainCode, step)
		}
		return key, pubkeyHexEd25519(key), nil

	default:
		return [32]byte{}, "", fmt.Errorf("unknown scheme %q", scheme)
	}
}

// --- secp256k1 (BIP32) ---
//
// Every secp256k1 key here is represented two ways depending on what we're
// doing with it: as a plain [32]byte (just the raw bytes, for storage/
// hashing), and as a secp256k1.ModNScalar (the same 32 bytes, but loaded
// into a type that knows how to do modular arithmetic "mod the curve
// order" — the one arithmetic operation BIP32 child derivation actually
// needs). We convert between the two forms as needed.

// masterSecp256k1 derives the BIP32 master key (depth 0, path "m") from a
// seed. "key" is the 32-byte private key; "chainCode" is an extra 32 bytes
// that gets carried alongside it and mixed into every child derivation
// step below — it's what makes a child key depend on its *position* in
// the tree, not just on the parent key's value.
func masterSecp256k1(seed []byte) (key, chainCode [32]byte, err error) {
	// BIP32 fixes this exact string as the HMAC key for the master node.
	// It's not a secret — it's a public constant every BIP32 implementation
	// uses, so everyone computes the same master key from the same seed.
	I := hmacSHA512([]byte("Bitcoin seed"), seed)
	copy(key[:], I[:32])       // first half of the HMAC output = the key
	copy(chainCode[:], I[32:]) // second half = the chain code
	if !validSecp256k1Scalar(key[:]) {
		// Astronomically unlikely in practice (would need the derived key
		// to land outside the curve's valid scalar range), but BIP32
		// requires checking for it.
		return [32]byte{}, [32]byte{}, fmt.Errorf("invalid master key derived from seed (retry with different seed)")
	}
	return key, chainCode, nil
}

// ckdPrivSecp256k1 is one "child key derivation" step: given a parent's
// (key, chainCode) and a path index, compute the child's (key, chainCode).
// This is the one function that has to distinguish hardened from
// non-hardened, because they hash different input data.
func ckdPrivSecp256k1(key, chainCode [32]byte, index uint32) (childKey, childChainCode [32]byte, err error) {
	var data []byte
	if index&0x80000000 != 0 {
		// Hardened step: hash a 0x00 byte followed by the parent's
		// *private* key. Requiring the private key here is exactly what
		// makes hardened derivation "safe" — you can't compute a hardened
		// child from just the parent's public key.
		data = append([]byte{0x00}, key[:]...)
	} else {
		// Non-hardened step: hash the parent's *public* key instead.
		// We don't use this path in our own fixed derivation paths except
		// for the last one or two segments, but BIP32 requires supporting
		// it since a path can mix hardened and non-hardened steps.
		pub := secp256k1.PrivKeyFromBytes(key[:]).PubKey()
		data = pub.SerializeCompressed()
	}
	data = append(data, ser32(index)...) // always append the index itself

	I := hmacSHA512(chainCode[:], data)
	il, ir := I[:32], I[32:]

	// The child private key is NOT just "il" — BIP32 defines it as
	// (il + parentKey), wrapped around ("mod") the curve's order, so it
	// stays a valid secp256k1 private key. ModNScalar is the type that
	// knows how to do that wraparound addition correctly; a plain byte-by-
	// byte addition would be wrong.
	var ilScalar, parentScalar secp256k1.ModNScalar
	if overflow := ilScalar.SetByteSlice(il); overflow {
		// "Overflow" means il, read as a number, is >= the curve order —
		// again astronomically unlikely, but BIP32 says to treat it as an
		// invalid derivation.
		return [32]byte{}, [32]byte{}, fmt.Errorf("derived IL out of range (retry with next index)")
	}
	parentScalar.SetByteSlice(key[:])
	ilScalar.Add(&parentScalar) // ilScalar now holds (il + parentKey) mod n
	if ilScalar.IsZero() {
		return [32]byte{}, [32]byte{}, fmt.Errorf("derived child key is zero (retry with next index)")
	}

	b := ilScalar.Bytes()
	copy(childKey[:], b[:])
	copy(childChainCode[:], ir) // the child's chain code is just "ir", unchanged
	return childKey, childChainCode, nil
}

// validSecp256k1Scalar reports whether b, read as a big-endian number, is a
// legal secp256k1 private key: nonzero and less than the curve's order.
func validSecp256k1Scalar(b []byte) bool {
	var s secp256k1.ModNScalar
	overflow := s.SetByteSlice(b)
	return !overflow && !s.IsZero()
}

// pubkeyHexSecp256k1 computes the public key for a secp256k1 private key
// and hex-encodes it in "compressed" form (33 bytes: a 1-byte prefix plus
// the X coordinate) — the format IMPLEMENTATION_PLAN.md §2 specifies for
// displaying addresses.
func pubkeyHexSecp256k1(key [32]byte) string {
	pub := secp256k1.PrivKeyFromBytes(key[:]).PubKey()
	return hex.EncodeToString(pub.SerializeCompressed())
}

// --- ed25519 (SLIP-0010) ---
//
// SLIP-0010's ed25519 variant is simpler than BIP32 in one way: because it
// only supports hardened derivation, there's no "if hardened / else"
// branch here at all — every step uses the same formula.

// masterEd25519 derives the SLIP-0010 master key (depth 0) from a seed,
// the same way masterSecp256k1 does but with a different fixed HMAC key
// string ("ed25519 seed" instead of "Bitcoin seed") — that's the only
// difference at the master-key step.
func masterEd25519(seed []byte) (key, chainCode [32]byte) {
	I := hmacSHA512([]byte("ed25519 seed"), seed)
	copy(key[:], I[:32])
	copy(chainCode[:], I[32:])
	return key, chainCode
}

// ckdPrivEd25519 implements SLIP-0010 child key derivation for ed25519,
// which only supports hardened indices. Unlike the secp256k1 version,
// there is no "add to the parent key mod the curve order" step — the
// child's key material is just the HMAC output directly. That's a
// property specific to how SLIP-0010 defines ed25519 derivation.
func ckdPrivEd25519(key, chainCode [32]byte, index uint32) (childKey, childChainCode [32]byte) {
	data := append([]byte{0x00}, key[:]...)
	data = append(data, ser32(index|0x80000000)...) // force the hardened bit; ed25519 has no non-hardened form

	I := hmacSHA512(chainCode[:], data)
	copy(childKey[:], I[:32])
	copy(childChainCode[:], I[32:])
	return childKey, childChainCode
}

// pubkeyHexEd25519 turns 32 bytes of SLIP-0010 key material into the
// corresponding ed25519 public key, hex-encoded. ed25519.NewKeyFromSeed
// does the actual EdDSA key generation math (it treats our 32 bytes as
// the standard ed25519 "seed" and derives the public key from it) — this
// is a different, later step than the SLIP-0010 HMAC derivation above; we
// only use SLIP-0010 to decide *which* 32 bytes to hand to ed25519, not to
// compute the public key ourselves.
func pubkeyHexEd25519(key [32]byte) string {
	priv := ed25519.NewKeyFromSeed(key[:])
	pub := priv.Public().(ed25519.PublicKey) // "Public()" returns crypto.PublicKey (an interface); this asserts its real type back to ed25519.PublicKey
	return hex.EncodeToString(pub)
}
