#!/usr/bin/env bash
# Signs a published release's SHA256SUMS with the owner's offline signing key and uploads
# SHA256SUMS.sig beside it: without it no companion installs the release itself (RELEASING.md). Run by
# the owner, from a checkout whose internal/platform/signing/signing-key.pem is their public key, with
# gh logged in; it asks for the key's passphrase.
#
#   scripts/sign-release.sh v1.0.0
#   scripts/sign-release.sh companion-snapshot
set -euo pipefail

tag=${1:?usage: scripts/sign-release.sh <tag> (v1.0.0, or companion-snapshot)}
repo=gold-forever/companion
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -r -f "$work"' EXIT

# The signature names the version it is for, so an older signed build cannot pass for a newer one: a
# release's is its tag, the snapshot's is in its title ("Snapshot <version>").
if [[ $tag == companion-snapshot ]]; then
  title=$(gh release view "$tag" --repo "$repo" --json name --jq .name)
  version=${title#Snapshot }
  [[ $version != "$title" ]] || { echo "the snapshot's title names no version: $title" >&2; exit 1; }
else
  version=$tag
fi

gh release download "$tag" --repo "$repo" --pattern SHA256SUMS --dir "$work"
echo "Signing $tag as $version:"
cat "$work/SHA256SUMS"
releasesign() { (cd "$root" && go run ./internal/build/releasesign "$@"); }
releasesign sign -version "$version" "$work/SHA256SUMS" > "$work/SHA256SUMS.sig"
# Checked against the key this checkout builds in, which is the one companions check it against.
releasesign verify -version "$version" "$work/SHA256SUMS" "$work/SHA256SUMS.sig"

# A push to main replaces the snapshot at any time: sign only the SHA256SUMS still published.
gh release download "$tag" --repo "$repo" --pattern SHA256SUMS --output "$work/SHA256SUMS.now"
if ! cmp -s "$work/SHA256SUMS" "$work/SHA256SUMS.now"; then
  echo "$tag's SHA256SUMS changed while it was being signed (a new snapshot?): nothing uploaded, run this again" >&2
  exit 1
fi
gh release upload "$tag" "$work/SHA256SUMS.sig" --repo "$repo" --clobber
echo "Signed: $tag ($version) now installs itself in companions on its channel."
