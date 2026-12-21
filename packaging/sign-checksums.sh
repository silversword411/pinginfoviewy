#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
#
# Signs the checksum file of a release with the release key, and adds to the
# release notes how to check the signature.
#
#   packaging/sign-checksums.sh dist/SHA256SUMS notes.md
#
# It writes dist/SHA256SUMS.asc. The private key is read from the
# environment, as the release workflow passes it from the repository's
# secrets:
#
#   GPG_PRIVATE_KEY   the ASCII-armoured private key
#   GPG_PASSPHRASE    its passphrase; empty for a key without one
#
# The signature is then checked against packaging/release-key.asc, the
# public key users are told to import, so a release cannot be signed with a
# key they do not have. Without GPG_PRIVATE_KEY nothing is signed and the
# release goes out with checksums only. See docs/RELEASING.md.
set -eu

sums=$1
notes=${2:-}
public=$(dirname "$0")/release-key.asc
repo=https://github.com/silversword411/pinginfoviewy

if [ -z "${GPG_PRIVATE_KEY:-}" ]; then
    echo "::warning::GPG_PRIVATE_KEY is not set: $sums is not signed"
    exit 0
fi
if [ ! -s "$public" ]; then
    echo "$public is missing: commit the public half of the release key" >&2
    exit 1
fi

work=$(mktemp -d)
trap 'gpgconf --homedir "$work/sign" --kill gpg-agent 2>/dev/null || true' EXIT
mkdir -m 700 "$work/sign" "$work/verify"

# Sign with the private key, in a keyring that holds nothing else.
printf '%s\n' "$GPG_PRIVATE_KEY" | gpg --homedir "$work/sign" --batch --quiet --import
printf '%s' "${GPG_PASSPHRASE:-}" | gpg --homedir "$work/sign" --batch --yes --quiet \
    --pinentry-mode loopback --passphrase-fd 0 \
    --armor --detach-sign --output "$sums.asc" "$sums"

# Check it with the public key of the repository alone.
gpg --homedir "$work/verify" --batch --quiet --import "$public"
if ! gpg --homedir "$work/verify" --batch --verify "$sums.asc" "$sums" 2>"$work/verify.log"; then
    cat "$work/verify.log" >&2
    echo "the signature does not match $public: is it the key of GPG_PRIVATE_KEY?" >&2
    exit 1
fi
fingerprint=$(gpg --homedir "$work/verify" --batch --with-colons --fingerprint |
    awk -F: '$1 == "fpr" { print $10; exit }')
echo "signed $sums with $fingerprint"

[ -n "$notes" ] || exit 0
cat >>"$notes" <<EOF

### Checking a download

\`SHA256SUMS.asc\` is the signature of \`SHA256SUMS\`, made with the release
key \`$fingerprint\`. With the files in one directory:

\`\`\`sh
curl -sL $repo/raw/main/packaging/release-key.asc | gpg --import
gpg --verify SHA256SUMS.asc SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
\`\`\`

"Good signature" and an \`OK\` for the file mean it is the one built by this
release. gpg also warns that the key is not certified, which is expected
for a key you have just imported.
EOF
