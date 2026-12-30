#!/bin/sh
set -eu

repo_dir=$(CDPATH= cd "$(dirname "$0")/.." && pwd)
verify_script=$repo_dir/scripts/verify-release-version.sh
test_dir=$(mktemp -d)
trap 'rm -rf "$test_dir"' EXIT
base_version=$(sh "$verify_script" --manifest-version "$repo_dir/manifest.yaml")
wrong_version=999.999.999
[ "$wrong_version" != "$base_version" ] || wrong_version=999.999.998

make_fixture() {
	name=$1
	fixture=$test_dir/$name
	mkdir -p "$fixture"
	cp "$repo_dir/Makefile" "$repo_dir/manifest.yaml" "$fixture/"
}

expect_failure() {
	name=$1
	fixture=$2
	diagnostic=$3
	shift 3
	if (cd "$fixture" && sh "$verify_script" "$@") > "$test_dir/output" 2>&1; then
		printf 'expected release verification to reject %s\n' "$name" >&2
		exit 1
	else
		status=$?
	fi
	if [ "$status" -ne 1 ]; then
		printf 'expected exit status 1 for %s, got %s\n' "$name" "$status" >&2
		cat "$test_dir/output" >&2
		exit 1
	fi
	if ! grep -Fq "$diagnostic" "$test_dir/output"; then
		printf 'expected diagnostic for %s: %s\n' "$name" "$diagnostic" >&2
		cat "$test_dir/output" >&2
		exit 1
	fi
}

expect_success() {
	name=$1
	fixture=$2
	shift 2
	if ! (cd "$fixture" && sh "$verify_script" "$@") > "$test_dir/output" 2>&1; then
		printf 'expected release verification to accept %s\n' "$name" >&2
		cat "$test_dir/output" >&2
		exit 1
	fi
}

make_fixture valid
(cd "$test_dir/valid" && sh "$verify_script" "v$base_version")

make_fixture wrong-tag
expect_failure 'a tag that differs from manifest.yaml' "$test_dir/wrong-tag" 'differs from manifest version' "v$wrong_version"

make_fixture wrong-manifest
sed "s/^version:.*/version: \"$wrong_version\"/" "$test_dir/wrong-manifest/manifest.yaml" > "$test_dir/wrong-manifest/manifest.next"
mv "$test_dir/wrong-manifest/manifest.next" "$test_dir/wrong-manifest/manifest.yaml"
expect_failure 'a manifest version that differs from Makefile' "$test_dir/wrong-manifest" 'differs from Makefile version' "v$base_version"

make_fixture wrong-makefile
sed "s/^VERSION := $base_version$/VERSION := $wrong_version/" "$test_dir/wrong-makefile/Makefile" > "$test_dir/wrong-makefile/Makefile.next"
mv "$test_dir/wrong-makefile/Makefile.next" "$test_dir/wrong-makefile/Makefile"
expect_failure 'a Makefile version that differs from manifest.yaml' "$test_dir/wrong-makefile" 'differs from Makefile version' "v$base_version"

make_fixture wrong-package
mkdir -p "$test_dir/wrong-package/archive"
sed "s/^version:.*/version: \"$wrong_version\"/" "$test_dir/wrong-package/manifest.yaml" > "$test_dir/wrong-package/archive/manifest.yaml"
package_file=$(cd "$test_dir/wrong-package" && make -s package-file)
tar -czf "$test_dir/wrong-package/$package_file" -C "$test_dir/wrong-package/archive" manifest.yaml
expect_failure 'an archive manifest version that differs from its tag' "$test_dir/wrong-package" 'differs from tag' "v$base_version" "$package_file"

make_fixture matching-package
mkdir -p "$test_dir/matching-package/archive"
cp "$test_dir/matching-package/manifest.yaml" "$test_dir/matching-package/archive/manifest.yaml"
package_file=$(cd "$test_dir/matching-package" && make -s package-file)
tar -czf "$test_dir/matching-package/$package_file" -C "$test_dir/matching-package/archive" manifest.yaml
(cd "$test_dir/matching-package" && sh "$verify_script" "v$base_version" "$package_file")

expect_failure 'a non-version release tag' "$test_dir/valid" 'tag is not a release version' "release-$base_version"

make_fixture manifest-syntax
mkdir -p "$fixture/archive"
package_file=$(cd "$fixture" && make -s package-file)
for value in "$base_version" "'$base_version'" "\"$base_version\""; do
	cp "$repo_dir/manifest.yaml" "$fixture/manifest.yaml"
	printf 'version: %s  \t\n' "$value" > "$fixture/archive/manifest.yaml"
	tar -czf "$fixture/$package_file" -C "$fixture/archive" manifest.yaml
	expect_success "an archive version written as $value" "$fixture" "v$base_version" "$package_file"

	printf 'version: %s  \t\n' "$value" > "$fixture/manifest.yaml"
	expect_success "a source version written as $value" "$fixture" "v$base_version"
done

printf 'nested:\n  version: 1.2\nversion: %s\n' "$base_version" > "$fixture/manifest.yaml"
expect_success 'an indented version beside a top-level version' "$fixture" "v$base_version"

reject_manifest() {
	case_name=$1
	message=$2
	contents=$3

	printf '%s\n' "$contents" > "$fixture/manifest.yaml"
	expect_failure "$case_name in the source" "$fixture" "manifest.yaml: $message" "v$base_version"

	mv "$fixture/manifest.yaml" "$fixture/archive/manifest.yaml"
	cp "$repo_dir/manifest.yaml" "$fixture/manifest.yaml"
	tar -czf "$fixture/$package_file" -C "$fixture/archive" manifest.yaml
	expect_failure "$case_name in the archive" "$fixture" "package manifest: $message" "v$base_version" "$package_file"
}

reject_manifest 'a missing top-level version' 'missing top-level version key' "$(printf 'nested:\n  version: %s' "$base_version")"
reject_manifest 'duplicate top-level keys' 'multiple top-level version keys' "$(printf 'version: %s\nversion: %s' "$base_version" "$base_version")"
reject_manifest 'an invalid duplicate key' 'multiple top-level version keys' "$(printf 'version: %s\nversion:' "$base_version")"
reject_manifest 'mixed quotes' 'unmatched or mixed version quotes' "version: \"$base_version'"
reject_manifest 'an unclosed quote' 'unmatched or mixed version quotes' "version: \"$base_version"
for value in 0.5 0.5.0-rc1 v0.5.0 0.5.0.1 ''; do
	reject_manifest "a non-SemVer value ($value)" 'invalid SemVer version' "version: $value"
done
reject_manifest 'text after a quoted version' 'unexpected text after version' "version: \"$base_version\" x"
reject_manifest 'a comment after a version' 'unexpected text after version' "version: $base_version # comment"
reject_manifest 'a carriage return after a version' 'unexpected text after version' "$(printf 'version: %s\r' "$base_version")"

tar -czf "$fixture/$package_file" -C "$fixture" Makefile
expect_failure 'an archive without manifest.yaml' "$fixture" 'manifest.yaml is missing from package archive' "v$base_version" "$package_file"

printf 'release version tests passed\n'
