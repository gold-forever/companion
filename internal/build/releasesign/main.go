// Command releasesign is the owner's release signing (RELEASING.md): it makes the signing key, signs a
// release's SHA256SUMS, and checks a signature. The private key stays outside any repository, sealed
// with a passphrase typed at the terminal; the public key goes into internal/platform/signing.
//
//	go run ./internal/build/releasesign keygen > internal/platform/signing/signing-key.pem
//	go run ./internal/build/releasesign sign -version v1.0.0 SHA256SUMS > SHA256SUMS.sig
//	go run ./internal/build/releasesign verify -version v1.0.0 SHA256SUMS SHA256SUMS.sig
package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gold-forever/companion/internal/platform/signing"
)

const usage = "usage: releasesign keygen [-key file]\n" +
	"       releasesign sign [-key file] -version vX.Y.Z SHA256SUMS\n" +
	"       releasesign verify [-pub file] -version vX.Y.Z SHA256SUMS SHA256SUMS.sig"

func main() { os.Exit(run(os.Args[1:], askAtTerminal, os.Stdout, os.Stderr)) }

// run is the whole command: 0 on success, 1 when it failed, 2 for a usage error. ask reads a passphrase.
func run(args []string, ask func(prompt string) (string, error), stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet("releasesign "+args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	key := flags.String("key", defaultKey(), "the private key file")
	pub := flags.String("pub", "", "a public key file (PEM) instead of the one built in")
	version := flags.String("version", "", "the release's version, as its tag (v1.0.0) or a snapshot's")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	var err error
	switch {
	case args[0] == "keygen" && flags.NArg() == 0:
		err = keygen(*key, ask, stdout, stderr)
	case args[0] == "sign" && flags.NArg() == 1 && *version != "":
		err = sign(*key, *version, flags.Arg(0), ask, stdout)
	case args[0] == "verify" && flags.NArg() == 2 && *version != "":
		err = verify(*pub, *version, flags.Arg(0), flags.Arg(1), stdout)
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "releasesign:", err)
		return 1
	}
	return 0
}

func defaultKey() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "gold-forever", "companion-signing.key")
}

// keygen makes the key pair: the private key sealed into path, the public key printed on stdout.
func keygen(path string, ask func(string) (string, error), stdout, stderr io.Writer) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if repo, ok := inRepository(filepath.Dir(abs)); ok {
		return fmt.Errorf("%s is inside the repository %s: keep the signing key outside every repository", abs, repo)
	}
	if _, err := os.Lstat(abs); err == nil {
		return fmt.Errorf("%s already exists: a new key would orphan every signature it made", abs)
	}
	passphrase, err := ask("Passphrase for the new signing key: ")
	if err != nil {
		return err
	}
	again, err := ask("The same passphrase again: ")
	if err != nil {
		return err
	}
	if passphrase != again {
		return errors.New("the passphrases differ")
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	sealed, err := signing.SealPrivateKey(private, passphrase)
	if err != nil {
		return err
	}
	encoded, err := signing.EncodePublicKey(public)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(abs, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(sealed); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return err
	}
	fmt.Fprintln(stderr, "The private key is in", abs, "- back it up somewhere safe, never in a repository.")
	fmt.Fprintln(stderr, "Commit the public key below as internal/platform/signing/signing-key.pem:")
	_, err = stdout.Write(encoded)
	return err
}

// inRepository says whether dir or a folder above it holds a Git repository, and which.
func inRepository(dir string) (string, bool) {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// sign prints the signature file for the SHA256SUMS at sumsPath as version.
func sign(keyPath, version, sumsPath string, ask func(string) (string, error), stdout io.Writer) error {
	file, err := os.ReadFile(keyPath)
	if err != nil {
		return err
	}
	sums, err := os.ReadFile(sumsPath)
	if err != nil {
		return err
	}
	passphrase, err := ask("Passphrase for " + keyPath + ": ")
	if err != nil {
		return err
	}
	private, err := signing.OpenPrivateKey(file, passphrase)
	if err != nil {
		return err
	}
	_, err = stdout.Write(signing.Sign(private, version, sums))
	return err
}

// verify checks a signature file against the built-in public key, or the one at pubPath.
func verify(pubPath, version, sumsPath, sigPath string, stdout io.Writer) error {
	public, ok := signing.PublicKey()
	if pubPath != "" {
		file, err := os.ReadFile(pubPath)
		if err != nil {
			return err
		}
		public, ok = signing.ParsePublicKey(file)
	}
	if !ok {
		return errors.New("no public key: none is committed in internal/platform/signing/signing-key.pem, and -pub names none")
	}
	sums, err := os.ReadFile(sumsPath)
	if err != nil {
		return err
	}
	sig, err := os.ReadFile(sigPath)
	if err != nil {
		return err
	}
	if err := signing.Verify(public, version, sums, sig); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s is signed for %s\n", sumsPath, version)
	return nil
}

// askAtTerminal reads a passphrase from the terminal without showing it.
func askAtTerminal(prompt string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("a passphrase needs a terminal: %w", err)
	}
	defer tty.Close()
	// Echo goes off before the prompt shows, so nothing typed after it is ever shown.
	if echo(tty, false) == nil {
		defer echo(tty, true)
	}
	fmt.Fprint(tty, prompt)
	line, err := bufio.NewReader(tty).ReadString('\n')
	fmt.Fprintln(tty)
	return strings.TrimRight(line, "\r\n"), err
}

func echo(tty *os.File, on bool) error {
	setting := "-echo"
	if on {
		setting = "echo"
	}
	cmd := exec.Command("stty", setting)
	cmd.Stdin = tty
	return cmd.Run()
}
