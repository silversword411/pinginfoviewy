#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
#
# Prints the notes of a release: the version's section of CHANGELOG.md,
# then the table of downloads (packaging/release-notes-footer.md).
#
#   packaging/release-notes.sh v1.2.3
#
# A pre-release (a version with a "-", such as v1.2.3-rc1) that has no
# section of its own uses the Unreleased section.
set -eu

version=${1#v}
cd "$(dirname "$0")/.."

section() { # prints the lines under the "## [name]" heading
    awk -v name="$1" '
        /^## \[/ { found = (index($0, "## [" name "]") == 1); next }
        found { print }
    ' CHANGELOG.md
}

notes=$(section "$version")
case "$version" in
    *-*) [ -n "$notes" ] || notes=$(section Unreleased) ;;
esac
if [ -z "$notes" ]; then
    echo "CHANGELOG.md has no section \"## [$version]\"" >&2
    exit 1
fi

echo "$notes"
echo
sed "s/@VERSION@/$version/g" packaging/release-notes-footer.md
