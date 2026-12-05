# Releasing the companion

For the owner. A release reaches players only once it is signed with the offline signing key, which
lives on the owner's machine and nowhere else: GitHub and CI build and publish, but cannot make a
companion install anything. The steps: snapshot, sign, test on your own machines, tag, sign, and it
reaches Stable.

## Once: the signing key

```sh
go run ./internal/build/releasesign keygen > internal/platform/signing/signing-key.pem
```

It asks twice for a passphrase, writes the private key to `~/.config/gold-forever/companion-signing.key`
(mode 0600, sealed with the passphrase; `-key <file>` puts it elsewhere, never inside a repository), and
prints the public key, which the command above writes into the app. Back up the key file and remember
the passphrase: a lost key means a new one, and companions built with the old public key then install
nothing until updated by hand. Commit the public key on main:

```sh
git add internal/platform/signing/signing-key.pem
git commit -m "chore: the companion's release signing key"
```

Until that commit, builds carry no key and only show the release page.

## Every release

1. **Snapshot.** Every push to main publishes `companion-snapshot` (`.github/workflows/snapshot.yml`),
   titled `Snapshot <version>`. Wait for the workflow to finish.
2. **Sign the snapshot**, from a checkout of main (it checks the signature against the key it builds in):

   ```sh
   scripts/sign-release.sh companion-snapshot
   ```

   It shows the `SHA256SUMS` it signs and asks for the passphrase. If main moves meanwhile, it uploads
   nothing; run it again. A later push replaces the snapshot and removes the signature.
3. **Test it on your machines.** In Settings, set **Companion updates** to **Snapshot**, then **Check for
   updates** and **Update**. The first time, install a snapshot by hand: download its file from the
   `companion-snapshot` release and run it (Windows, Linux), or replace the app (Mac).
4. **Tag it**, on the commit you tested:

   ```sh
   git tag v1.0.0 && git push origin v1.0.0
   ```

   A tag without a pre-release part publishes a full release (`.github/workflows/release.yml`); a tag
   like `v1.0.1-rc.1` publishes a pre-release, which Stable never offers.
5. **Sign the release**, once the workflow has published it:

   ```sh
   scripts/sign-release.sh v1.0.0
   ```

6. **It reaches Stable.** The site names the newest full release within its hour of caching
   (`/api/v1/companion/latest`), and companions offer it at their next daily check, or at once on
   **Check for updates**. Snapshot players are offered it too, once it is newer than their snapshot.

To check any signature by hand, see [VERIFY.md](VERIFY.md#3-that-the-developer-signed-it-sha256sumssig).
