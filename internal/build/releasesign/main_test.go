package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gold-forever/companion/internal/platform/signing"
)

// tool runs the command with passphrase as every answer, and returns its exit code and output.
func tool(t *testing.T, passphrase string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, func(string) (string, error) { return passphrase, nil }, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestTheOwnerMakesAKeySignsAReleaseAndChecksIt(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "config", "companion-signing.key")
	pubPath := filepath.Join(dir, "signing-key.pem")

	code, pub, stderr := tool(t, "a long passphrase", "keygen", "-key", key)
	if code != 0 {
		t.Fatalf("keygen: %d %s", code, stderr)
	}
	if info, err := os.Stat(key); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the key file: %v %v", info, err)
	}
	if _, ok := signing.ParsePublicKey([]byte(pub)); !ok {
		t.Fatalf("keygen printed no public key: %q", pub)
	}
	os.WriteFile(pubPath, []byte(pub), 0o644)
	sums := filepath.Join(dir, "SHA256SUMS")
	os.WriteFile(sums, []byte("0123  GoldForever-Companion.exe\n"), 0o644)

	code, sig, stderr := tool(t, "a long passphrase", "sign", "-key", key, "-version", "v1.0.0", sums)
	if code != 0 || !strings.HasPrefix(sig, "gold-forever-companion v1.0.0\n") {
		t.Fatalf("sign: %d %q %s", code, sig, stderr)
	}
	os.WriteFile(sums+".sig", []byte(sig), 0o644)

	if code, _, stderr := tool(t, "", "verify", "-pub", pubPath, "-version", "v1.0.0", sums, sums+".sig"); code != 0 {
		t.Errorf("verify: %d %s", code, stderr)
	}
	if code, _, _ := tool(t, "", "verify", "-pub", pubPath, "-version", "v1.0.1", sums, sums+".sig"); code != 1 {
		t.Errorf("verify as another version: %d", code)
	}
	if code, _, _ := tool(t, "the wrong one", "sign", "-key", key, "-version", "v1.0.0", sums); code != 1 {
		t.Errorf("sign with a wrong passphrase: %d", code)
	}
}

func TestKeygenNeverOverwritesAKeyNorWritesOneIntoARepository(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "companion-signing.key")
	os.WriteFile(key, []byte("the owner's key"), 0o600)
	if code, _, _ := tool(t, "p", "keygen", "-key", key); code != 1 {
		t.Errorf("over an existing key: %d", code)
	}
	if got, _ := os.ReadFile(key); string(got) != "the owner's key" {
		t.Errorf("the key was overwritten: %q", got)
	}

	repo := filepath.Join(dir, "repo")
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	inside := filepath.Join(repo, "keys", "companion-signing.key")
	if code, _, stderr := tool(t, "p", "keygen", "-key", inside); code != 1 || !strings.Contains(stderr, "repository") {
		t.Errorf("inside a repository: %d %s", code, stderr)
	}
	if _, err := os.Stat(inside); !os.IsNotExist(err) {
		t.Error("a key was written into a repository")
	}
}
