// Package signing is the companion's release signature: an ed25519 signature over a release's
// SHA256SUMS and its version, made offline with a key that never touches GitHub, and checked against the
// public key committed beside this file. A compromised GitHub account or CI can publish files, but not
// a signature this key makes, so a self-update installs nothing they publish on their own.
package signing

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// committed is the owner's public key, PEM, which openssl reads as well (VERIFY.md); empty until the
// owner commits theirs, and a build without it never updates itself.
//
//go:embed signing-key.pem
var committed []byte

var (
	// ErrSignature is a SHA256SUMS the key did not sign for this version, or no signature at all.
	ErrSignature = errors.New("the release is not signed by the companion's signing key")
	// ErrPassphrase is a private key file the passphrase does not open.
	ErrPassphrase = errors.New("the passphrase does not open the signing key")
)

// product starts a signature file's first line, which the signature covers together with SHA256SUMS:
// "gold-forever-companion v1.0.0". Signing the version stops an older signed release being passed
// off as a newer one.
const product = "gold-forever-companion "

// PublicKey is the key committed into this build: false when none is.
func PublicKey() (ed25519.PublicKey, bool) { return ParsePublicKey(committed) }

// Message is what a signature covers: its first line, then SHA256SUMS as published.
func Message(version string, sums []byte) []byte {
	return append([]byte(product+version+"\n"), sums...)
}

// Sign is the signature file for a release's SHA256SUMS: the line it signs, then the signature in base64.
func Sign(priv ed25519.PrivateKey, version string, sums []byte) []byte {
	sig := ed25519.Sign(priv, Message(version, sums))
	return []byte(product + version + "\n" + base64.StdEncoding.EncodeToString(sig) + "\n")
}

// Verify checks a signature file against SHA256SUMS and the version they are offered as.
func Verify(pub ed25519.PublicKey, version string, sums, file []byte) error {
	line, encoded, _ := strings.Cut(string(file), "\n")
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	switch {
	case len(pub) != ed25519.PublicKeySize, err != nil, line != product+version:
		return ErrSignature
	case !ed25519.Verify(pub, Message(version, sums), sig):
		return ErrSignature
	}
	return nil
}

// EncodePublicKey is pub as a PEM public key (PKIX), the form committed and the one openssl reads.
func EncodePublicKey(pub ed25519.PublicKey) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

// ParsePublicKey reads an ed25519 public key from PEM: false for an empty file or anything else.
func ParsePublicKey(file []byte) (ed25519.PublicKey, bool) {
	block, _ := pem.Decode(file)
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, false
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	pub, ok := key.(ed25519.PublicKey)
	return pub, err == nil && ok
}

// The private key file: the key's seed sealed with AES-256-GCM under a key derived from the passphrase.
const (
	keyBlock   = "GOLD FOREVER COMPANION SIGNING KEY"
	kdfName    = "pbkdf2-sha256"
	iterations = 600_000 // OWASP's 2023 advice for PBKDF2-HMAC-SHA256
	saltSize   = 16
)

// SealPrivateKey is the key file for priv, which only passphrase opens.
func SealPrivateKey(priv ed25519.PrivateKey, passphrase string) ([]byte, error) {
	if passphrase == "" {
		return nil, errors.New("the signing key needs a passphrase")
	}
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	aead, err := sealer(passphrase, salt, iterations)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{
		Type: keyBlock,
		Headers: map[string]string{
			"KDF": kdfName, "Iterations": strconv.Itoa(iterations),
			"Salt": base64.StdEncoding.EncodeToString(salt), "Nonce": base64.StdEncoding.EncodeToString(nonce),
		},
		Bytes: aead.Seal(nil, nonce, priv.Seed(), []byte(keyBlock)),
	}), nil
}

// OpenPrivateKey opens a key file SealPrivateKey wrote.
func OpenPrivateKey(file []byte, passphrase string) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(file)
	if block == nil || block.Type != keyBlock || block.Headers["KDF"] != kdfName {
		return nil, errors.New("not a Gold Forever companion signing key")
	}
	n, err := strconv.Atoi(block.Headers["Iterations"])
	salt, saltErr := base64.StdEncoding.DecodeString(block.Headers["Salt"])
	nonce, nonceErr := base64.StdEncoding.DecodeString(block.Headers["Nonce"])
	if err = errors.Join(err, saltErr, nonceErr); err != nil || n < 1 {
		return nil, fmt.Errorf("the signing key file is damaged: %v", err)
	}
	aead, err := sealer(passphrase, salt, n)
	if err != nil {
		return nil, err
	}
	if len(nonce) != aead.NonceSize() {
		return nil, errors.New("the signing key file is damaged")
	}
	seed, err := aead.Open(nil, nonce, block.Bytes, []byte(keyBlock))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, ErrPassphrase
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func sealer(passphrase string, salt []byte, n int) (cipher.AEAD, error) {
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, n, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
