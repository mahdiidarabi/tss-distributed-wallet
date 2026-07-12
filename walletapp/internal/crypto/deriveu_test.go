package crypto

import "testing"

const testMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

func TestDeriveUIsDeterministicAnd251Bits(t *testing.T) {
	for _, scheme := range []Scheme{SchemeECDSA, SchemeEdDSA} {
		u1, err := DeriveU(testMnemonic, 0, scheme)
		if err != nil {
			t.Fatalf("%s: DeriveU: %v", scheme, err)
		}
		u2, err := DeriveU(testMnemonic, 0, scheme)
		if err != nil {
			t.Fatalf("%s: DeriveU (again): %v", scheme, err)
		}
		if u1.Cmp(u2) != 0 {
			t.Fatalf("%s: DeriveU not deterministic: %s != %s", scheme, u1, u2)
		}
		if bl := u1.BitLen(); bl != 251 {
			t.Fatalf("%s: expected bitLen 251, got %d", scheme, bl)
		}

		uOther, err := DeriveU(testMnemonic, 1, scheme)
		if err != nil {
			t.Fatalf("%s: DeriveU(index=1): %v", scheme, err)
		}
		if u1.Cmp(uOther) == 0 {
			t.Fatalf("%s: DeriveU should differ across child indices", scheme)
		}
	}
}

func TestMasterPubkeyDeterministic(t *testing.T) {
	for _, scheme := range []Scheme{SchemeECDSA, SchemeEdDSA} {
		p1, err := MasterPubkey(testMnemonic, scheme)
		if err != nil {
			t.Fatalf("%s: MasterPubkey: %v", scheme, err)
		}
		p2, err := MasterPubkey(testMnemonic, scheme)
		if err != nil {
			t.Fatalf("%s: MasterPubkey (again): %v", scheme, err)
		}
		if p1 != p2 {
			t.Fatalf("%s: MasterPubkey not deterministic: %s != %s", scheme, p1, p2)
		}
		if p1 == "" {
			t.Fatalf("%s: MasterPubkey returned empty string", scheme)
		}
	}
}

func TestDeriveChildKeyDiffersBySeed(t *testing.T) {
	otherMnemonic := "legal winner thank year wave sausage worth useful legal winner thank yellow"
	for _, scheme := range []Scheme{SchemeECDSA, SchemeEdDSA} {
		p1, err := MasterPubkey(testMnemonic, scheme)
		if err != nil {
			t.Fatalf("%s: MasterPubkey: %v", scheme, err)
		}
		p2, err := MasterPubkey(otherMnemonic, scheme)
		if err != nil {
			t.Fatalf("%s: MasterPubkey: %v", scheme, err)
		}
		if p1 == p2 {
			t.Fatalf("%s: different mnemonics produced the same master pubkey", scheme)
		}
	}
}

func TestSecretboxRoundTrip(t *testing.T) {
	key, err := DecodeEncKey("Qe/BMX5ApT6OjebTekwlcAgwrzM8Kw+htub4YRUJlRk=")
	if err != nil {
		t.Fatalf("DecodeEncKey: %v", err)
	}
	plaintext := []byte("hello secret u value")
	ciphertext, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := Decrypt(key, ciphertext)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if string(got) != string(plaintext) {
		t.Fatalf("round trip mismatch: got %q want %q", got, plaintext)
	}
}
