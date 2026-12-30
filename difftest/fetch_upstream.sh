#!/bin/sh
# Fetches the test suite that ships with the reference Stylus compiler into
# difftest/upstream/ (git-ignored), for TestUpstreamSuite.
#
# The suite is fetched rather than vendored: it is 3 MB of someone else's
# fixtures, and the npm package doesn't include it. The version must match the
# "stylus" dependency in package.json, which compiles the reference side.
#
# The checksum covers the uncompressed tar. GitHub generates these archives on
# request and doesn't promise that the gzip bytes stay the same; the tar inside
# has.
set -eu

version=0.64.0
sha256=5e08becaf9996b4d2b95fa12fb4b0f9a219ce971c8fecc4ff1a5c99db98c825f

cd "$(dirname "$0")"

# Already fetched at this version: nothing to do (CI may restore a cache).
if [ "$(cat upstream/VERSION 2>/dev/null || true)" = "$version" ]; then
  echo "difftest/upstream is already at stylus $version"
  exit 0
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

curl -fsSL --retry 3 -o "$tmp/stylus.tar.gz" \
  "https://github.com/stylus/stylus/archive/refs/tags/$version.tar.gz"
gunzip -c "$tmp/stylus.tar.gz" > "$tmp/stylus.tar"

# shasum ships with macOS and the CI image; sha256sum covers the other Linuxes.
if command -v sha256sum >/dev/null 2>&1; then
  got=$(sha256sum "$tmp/stylus.tar" | cut -d' ' -f1)
else
  got=$(shasum -a 256 "$tmp/stylus.tar" | cut -d' ' -f1)
fi
if [ "$got" != "$sha256" ]; then
  echo "checksum mismatch for stylus $version: got $got, want $sha256" >&2
  exit 1
fi

# Only what the suite needs: the cases, and the images its functions read.
mkdir "$tmp/out"
tar -xf "$tmp/stylus.tar" -C "$tmp/out" --strip-components=2 \
  "stylus-$version/test/cases" "stylus-$version/test/images"
echo "$version" > "$tmp/out/VERSION"

rm -rf upstream
mv "$tmp/out" upstream
echo "fetched the stylus $version suite into difftest/upstream"
