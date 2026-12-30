#!/bin/sh
set -eu

fail() {
	printf 'release version verification failed: %s\n' "$1" >&2
	exit 1
}

extract_manifest_version() {
	if version=$(LC_ALL=C awk -v single_quote="'" '
		function reject(message) {
			print message
			exit 1
		}

		/^version:/ {
			count++
			value = $0
		}

		END {
			if (count == 0)
				reject("missing top-level version key")
			if (count > 1)
				reject("multiple top-level version keys")
			if (!sub(/^version: +/, "", value))
				reject("invalid SemVer version (expected version: X.Y.Z)")

			# Only spaces and tabs may follow a version value.
			sub(/[[:blank:]]*$/, "", value)
			semver = "[0-9]+\\.[0-9]+\\.[0-9]+"
			quote = substr(value, 1, 1)
			if (quote == "\"" || quote == single_quote) {
				closing = index(substr(value, 2), quote) + 1
				if (closing == 1)
					reject("unmatched or mixed version quotes")
				if (closing < length(value))
					reject("unexpected text after version")
				value = substr(value, 2, closing - 2)
			} else if (value ~ ("^" semver "[[:blank:]#\r]")) {
				reject("unexpected text after version")
			}

			if (index(value, "\"") || index(value, single_quote))
				reject("unmatched or mixed version quotes")
			if (value !~ ("^" semver "$"))
				reject("invalid SemVer version (expected X.Y.Z)")
			print value
		}
	'); then
		printf '%s\n' "$version"
	else
		fail "$1: ${version:-could not read manifest}"
	fi
}

usage() {
	fail 'usage: verify-release-version.sh TAG [PACKAGE_FILE] or verify-release-version.sh --manifest-version FILE'
}

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
	usage
fi

if [ "$1" = --manifest-version ]; then
	[ "$#" -eq 2 ] || usage
	[ -r "$2" ] || fail 'manifest file could not be read'
	extract_manifest_version "$2" < "$2"
	exit 0
fi

tag=$1
if ! printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
	fail "tag is not a release version: $tag"
fi

tag_version=${tag#v}
[ -r manifest.yaml ] || fail 'manifest.yaml could not be read'
manifest_version=$(extract_manifest_version manifest.yaml < manifest.yaml)
make_version=$(sed -nE 's/^VERSION := ([0-9]+\.[0-9]+\.[0-9]+)$/\1/p' Makefile)
[ -n "$make_version" ] || fail 'Makefile has no SemVer VERSION'
[ "$manifest_version" = "$make_version" ] || fail "manifest version $manifest_version differs from Makefile version $make_version"
[ "$tag_version" = "$manifest_version" ] || fail "tag $tag differs from manifest version $manifest_version"

if [ "$#" -eq 2 ]; then
	package_file=$2
	expected_package=$(make -s package-file)
	[ -f "$package_file" ] || fail "package file not found: $package_file"
	[ "$(basename "$package_file")" = "$expected_package" ] || fail "package filename $(basename "$package_file") differs from $expected_package"
	if ! archive_manifest=$(tar -xOzf "$package_file" manifest.yaml 2>/dev/null); then
		fail 'manifest.yaml is missing from package archive or could not be extracted'
	fi
	package_version=$(printf '%s\n' "$archive_manifest" | extract_manifest_version 'package manifest')
	[ "$package_version" = "$tag_version" ] || fail "package manifest version $package_version differs from tag $tag"
fi
