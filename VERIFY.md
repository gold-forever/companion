# Checking a release

The companion is not signed with a Windows or Apple certificate (the Mac app is signed ad-hoc, which
names it but vouches for no one: see macOS below). These checks replace one: they show
that a file came from this repository, that this source makes exactly that file, and that the
developer signed the release. You can run any of them. None needs an account with us.

## 1. Who built it: the attestation

Every file in a release has a build attestation. GitHub records which workflow built the file, from
which commit, and its SHA-256. To check a file you downloaded, install the [GitHub CLI](https://cli.github.com)
and run:

```sh
gh attestation verify GoldForever-Companion.exe --repo gold-forever/companion
```

Use the name of the file you downloaded. It passes only when GitHub built that exact file from this
repository's release workflow (`.github/workflows/release.yml`). The output names the commit and the
tag. If you changed even one byte, it fails.

**Releases up to v0.1.0-rc.6** were built before the repository moved from `magnusev/gold-forever-companion`
to `gold-forever/companion` (2026-10-22), and their attestations name the old repository. Verify those with:

```sh
gh attestation verify GoldForever-Companion.exe --owner magnusev --signer-repo magnusev/gold-forever-companion
```

`--signer-repo` pins the exact repository that built it; the same check with any other repository fails.

## 2. That the source makes these bytes: rebuild it

You can build the release yourself and compare. The Windows and Linux files come out identical, byte
for byte.

1. Get the source at the tag, and the release's `SHA256SUMS`:

   ```sh
   git clone https://github.com/gold-forever/companion
   cd companion
   git checkout v0.1.0
   gh release download v0.1.0 --pattern SHA256SUMS
   ```

2. Rebuild and compare:

   ```sh
   make reproduce TAG=v0.1.0
   ```

   It builds the four Windows and Linux files (`GoldForever-Companion.exe`,
   `GoldForever-Companion-arm64.exe`, `gold-forever-companion-linux-amd64` and `-arm64`) into `reproduce/`, writes their hashes to
   `reproduce/SHA256SUMS.local`, and checks them against the release's `SHA256SUMS`. Each line says
   `OK`. A mismatch says `FAILED`.

**Go's version:** `go.mod` names the exact Go toolchain (`toolchain go1.27.4`), and `go` downloads it
when yours differs. If you don't want Go installed, use the official image:

```sh
podman run --rm -v "$PWD":/src:z -w /src docker.io/library/golang:1.27.3 make reproduce TAG=v0.1.0
```

(`docker run` works the same way.)

**`TAG` must be the tag exactly, `v` included.** The version is built into the binary, so
`TAG=0.1.0` gives different bytes.

### macOS: best effort

`GoldForever-Companion.dmg` holds `Gold Forever Companion.app`, and the program inside it is one
universal binary built on GitHub's Mac runner with cgo. The release also publishes that binary on its
own, as `gold-forever-companion-macos-universal`, so you can check the one you run.

Both are signed **ad-hoc** with `codesign` under the identifier `com.evensberget.gold-forever-companion`:
no Apple Developer ID and no notarization, so the signature names the app to macOS but vouches for no
one. It is what lets macOS keep its privacy permissions (a removable volume, Full Disk Access) for the
app. `codesign -dv "/Applications/Gold Forever Companion.app"` shows the identifier, and
`codesign --verify --deep --strict` on the app passes. The app's signature also seals its Info.plist,
so the binary inside the app differs from the bare one by its signature only; compare them without it:

```sh
cp "/Applications/Gold Forever Companion.app/Contents/MacOS/gold-forever-companion" app-binary
cp gold-forever-companion-macos-universal bare-binary
codesign --remove-signature app-binary && codesign --remove-signature bare-binary
cmp app-binary bare-binary && echo "the same program"
```

Then check that binary's attestation (section 1). The `.dmg` itself is never byte for byte
reproducible, because macOS writes times into it.

To rebuild the binary, its bytes also depend on the Xcode version. The release log prints it: open the
release's workflow run, job `macos`, step `xcodebuild -version && go version`. With the same Xcode,
on a Mac, at the tag:

```sh
make macos VERSION=v0.1.0
shasum -a 256 dist/gold-forever-companion-macos-universal
```

Compare the hash with the `gold-forever-companion-macos-universal` line in `SHA256SUMS`. With a
different Xcode it may differ, even though the source is the same. For a Mac, the attestation is the
dependable check.

## 3. That the developer signed it: SHA256SUMS.sig

The developer signs each release's `SHA256SUMS` offline, with an ed25519 key that never touches
GitHub, and adds the signature as `SHA256SUMS.sig`. The companion installs an update only when that
signature is good (see [PROTOCOL.md](PROTOCOL.md)), so whoever took over the GitHub account or the
build could publish files, but not have them installed. The public key is
`internal/platform/signing/signing-key.pem` in this repository, at the release's tag.

`SHA256SUMS.sig` is two lines: `gold-forever-companion <version>`, then the signature in base64. The
signature covers that first line followed by `SHA256SUMS`, so it also names the version it is for. To
check one with OpenSSL 3 (on a Mac, Homebrew's `openssl`; the system's LibreSSL cannot):

```sh
gh release download v1.0.0 --repo gold-forever/companion --pattern 'SHA256SUMS*'
curl -sO https://raw.githubusercontent.com/gold-forever/companion/v1.0.0/internal/platform/signing/signing-key.pem
{ head -n 1 SHA256SUMS.sig; cat SHA256SUMS; } > signed
tail -n 1 SHA256SUMS.sig | base64 -d > signature
openssl pkeyutl -verify -pubin -inkey signing-key.pem -rawin -in signed -sigfile signature
```

It prints `Signature Verified Successfully`, and the first line of `SHA256SUMS.sig` must name the
release you downloaded. Then check your file against `SHA256SUMS` (`sha256sum --check --ignore-missing
SHA256SUMS`, or `shasum -a 256` on a Mac). From a checkout, the same check is
`go run ./internal/build/releasesign verify -version v1.0.0 SHA256SUMS SHA256SUMS.sig`.

A snapshot (`companion-snapshot`) is signed the same way, for the version in its title, and only when
the developer wants to try it; until then it has no `SHA256SUMS.sig` and installs nowhere.

## 4. What it sent: the local log

The companion writes one line for every answer the server gives, on your own computer, and keeps
30 days. The file is `sent.jsonl` in its data folder:

| System | Data folder |
|---|---|
| Windows | `%LOCALAPPDATA%\gold-forever-companion\` |
| macOS | `~/Library/Application Support/gold-forever-companion/` |
| Linux | `~/.local/share/gold-forever-companion/` |

Each line has the time, the save, its size in bytes, its SHA-256, and the server's answer. The copies
it sent are in `backups/` in the same folder, the last 10 per save. To check that a copy is what was
sent, hash it (`sha256sum`, or `Get-FileHash` in PowerShell) and look for that hash in `sent.jsonl`.

## 5. What it can send at all

[PROTOCOL.md](PROTOCOL.md) lists every request the companion makes. All of them go to one site,
`gold-forever.app` unless you change it. The code that sends is one function,
`Upload` in `internal/server/server.go`. To watch the traffic yourself, set `url` in `config.json` to a
server of your own and look at what arrives. Or read the [scripts](scripts/), which do the same
uploads in about 50 lines.
