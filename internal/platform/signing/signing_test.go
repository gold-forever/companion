package signing

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
)

const sums = "0123  GoldForever-Companion.exe\n4567  gold-forever-companion-linux-amd64\n"

func testKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func TestASignatureVouchesForItsSumsAndItsVersion(t *testing.T) {
	pub, priv := testKey(t)
	sig := Sign(priv, "v1.0.0", []byte(sums))

	if err := Verify(pub, "v1.0.0", []byte(sums), sig); err != nil {
		t.Fatalf("a good signature: %v", err)
	}
	if !strings.HasPrefix(string(sig), "gold-forever-companion v1.0.0\n") {
		t.Errorf("the signature file names its version first: %q", sig)
	}
	other, _ := testKey(t)
	for name, err := range map[string]error{
		"another key":         Verify(other, "v1.0.0", []byte(sums), sig),
		"other sums":          Verify(pub, "v1.0.0", []byte(strings.Replace(sums, "0123", "0124", 1)), sig),
		"another version":     Verify(pub, "v1.0.1", []byte(sums), sig),
		"no signature":        Verify(pub, "v1.0.0", []byte(sums), nil),
		"a damaged signature": Verify(pub, "v1.0.0", []byte(sums), bytes.Replace(sig, []byte("\n"), []byte("\nAA"), 1)),
		"no key":              Verify(nil, "v1.0.0", []byte(sums), sig),
	} {
		if !errors.Is(err, ErrSignature) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestThePublicKeyIsReadFromItsPEM(t *testing.T) {
	pub, _ := testKey(t)
	pem, err := EncodePublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := ParsePublicKey(pem)
	if !ok || !got.Equal(pub) {
		t.Errorf("read back %x, %v", got, ok)
	}
	for name, file := range map[string]string{"empty": "", "blank": "\n", "not a key": "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n"} {
		if _, ok := ParsePublicKey([]byte(file)); ok {
			t.Errorf("%s reads as a key", name)
		}
	}
}

// The build carries no key until the owner commits theirs, and then installs nothing.
func TestTheBuildCarriesTheKeyCommittedBesideIt(t *testing.T) {
	key, ok := PublicKey()
	if ok != (len(bytes.TrimSpace(committed)) > 0) || ok && len(key) != ed25519.PublicKeySize {
		t.Errorf("committed %q, read %x, %v", committed, key, ok)
	}
}

func TestThePrivateKeyFileOpensOnlyWithItsPassphrase(t *testing.T) {
	_, priv := testKey(t)
	file, err := SealPrivateKey(priv, "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(file, priv.Seed()) {
		t.Fatal("the key file holds the key in the clear")
	}

	got, err := OpenPrivateKey(file, "correct horse")
	if err != nil || !got.Equal(priv) {
		t.Fatalf("opened %x, %v", got, err)
	}
	if _, err := OpenPrivateKey(file, "wrong horse"); !errors.Is(err, ErrPassphrase) {
		t.Errorf("a wrong passphrase: %v", err)
	}
	if _, err := SealPrivateKey(priv, ""); err == nil {
		t.Error("a key sealed with no passphrase")
	}
}
