#!/bin/sh
set -eu

checker="$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)/privacy-check.sh"
tmp=$(mktemp -d "${TMPDIR:-${PWD}}/tg-privacy-test.XXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
trap 'exit 2' HUP INT TERM
unset PRIVACY_EXTRA_TERMS_FILE

run() {
    expected=$1
    shift
    actual=0
    sh "$checker" "$@" > "$tmp/output" 2>&1 || actual=$?
    if [ "$actual" -ne "$expected" ]; then
        printf 'Code attendu %s, obtenu %s (%s).\n' "$expected" "$actual" "${1:-arbre}" >&2
        exit 1
    fi
}

detect() {
    category=$1 value=$2
    printf '%s\n' "$value" > "$tmp/input"
    run 1 --text "$tmp/input"
    grep -q ": $category\$" "$tmp/output"
    if grep -Fq -- "$value" "$tmp/output"; then
        printf 'Valeur divulguée pour %s.\n' "$category" >&2
        exit 1
    fi
}

detect ipv4-privee '10.24.0.7'
detect ipv4-privee '172.31.255.255'
detect ipv4-privee '192.168.10.2'
detect ipv4-privee '100.127.3.8'
detect ipv6-ula 'FC00::7'
detect ipv6-ula 'fd12:3456:789a::9'
detect email 'test-reader@example.org.uk'
detect chemin-hote '/opt/fixture'
detect chemin-hote '/usr/local/sbin/fixture'
detect uuid '00000000-0000-4000-8000-000000000001'
detect id-numerique '-135792468'
detect hote-local 'fixture-router.local'
detect hote-local 'fixture-user@localhost'
detect jeton-bot '135792468:abcdefghijklmnopqrstuvwxyzABCDE1234'

cat > "$tmp/input" <<'VALID'
172.32.0.1 100.128.0.2 192.168.256.4 10.1.1.999 2001:db8::1 dc00::1
noreply@github.com 123456789+fixture@users.noreply.github.com
reader@example.org reader@example.net reader@example.com reader@kandev.example reader@fixture.test reader@fixture.invalid reader@fixture.localhost
usr/opt/fixture /homebrew/share fixture.localhost localhost
0000000-0000-4000-8000-00000000000a
b9e8d123456789012a841051cc1804dd2d7e2159
13579246:abcdefghijklmnopqrstuvwxyzABCDEFGHIJ
VALID
run 0 --text "$tmp/input"
run 0 --help
run 2 --unsupported
run 2 --text
run 2 --text "$tmp/missing"
run 2 --history extra

printf 'Terme Fictif\n\n' > "$tmp/terms"
export PRIVACY_EXTRA_TERMS_FILE="$tmp/terms"
detect terme-local 'terme fictif'
printf '%s\n' 'autre terme' > "$tmp/input"
run 0 --text "$tmp/input"
unset PRIVACY_EXTRA_TERMS_FILE

# Dépôt fictif isolé, sans configuration d'auteur réelle ni hooks.
mkdir "$tmp/repo"
cd "$tmp/repo"
export GIT_CEILING_DIRECTORIES="$tmp"
run 2
git init -q
git config user.name Fixture
git config user.email fixture@example.test
git config core.hooksPath /dev/null
mkdir server
printf '%s\n' 'kandev.local 192.168.1.20 123456789' > server/config_test.go
printf '%s\n' 'require example.test/module v0.0.0-20260102030405-abc123def456' > go.mod
printf '%s\n' '10.24.0.7' > 'fixture avec espaces.txt'
printf '10.24.0.7\000\n' > fixture.bin
git add -- server/config_test.go go.mod 'fixture avec espaces.txt' fixture.bin
git -c user.email=fixture-user@localhost commit -qm 'fixture initiale depuis /opt/fixture'
run 1
grep -Fqx 'fixture avec espaces.txt:1: ipv4-privee' "$tmp/output"
! grep -Fq '10.24.0.7' "$tmp/output" || exit 1
printf '%s\n' 'fixture corrigée' > 'fixture avec espaces.txt'
printf '%s\n' '10.24.0.9' > non-suivi.txt
run 0
git add -- 'fixture avec espaces.txt'
git commit -qm 'fixture corrigée'
run 0
run 1 --history
grep -Eq '^commit [0-9a-f]+: fixture avec espaces.txt: ipv4-privee$' "$tmp/output"
grep -Eq '^commit [0-9a-f]+: message: chemin-hote$' "$tmp/output"
grep -Eq '^commit [0-9a-f]+: identité: hote-local$' "$tmp/output"
! grep -Eq '10\.24\.0\.7|fixture-user@localhost|/opt/fixture' "$tmp/output" || exit 1

mkdir "$tmp/identities"
cd "$tmp/identities"
git init -q
git config core.hooksPath /dev/null
git config user.name 'Kandev Dev Tools'
git config user.email kandev-agent@localhost
identity='Kandev Dev Tools <kandev-agent@localhost>'
git commit --allow-empty -qm 'Identités Dev Tools'
run 0 --history

GIT_AUTHOR_NAME='Fixture Kandev Dev Tools' GIT_COMMITTER_NAME='kandev Dev Tools' \
    git commit --allow-empty -qm 'Même adresse, noms différents'
other_names=$(git rev-parse --short HEAD)
GIT_COMMITTER_EMAIL=fixture-user@localhost git commit --allow-empty -qm 'Committer différent'
other_committer=$(git rev-parse --short HEAD)

printf '%s\n' "$identity" > identity.txt
git add -- identity.txt
git commit -qm "$identity"
identity_in_content=$(git rev-parse --short HEAD)
run 1 --history
grep -Fqx "commit $identity_in_content: message: hote-local" "$tmp/output"
grep -Fqx "commit $identity_in_content: identity.txt: hote-local" "$tmp/output"
grep -E ': identité: hote-local$' "$tmp/output" > "$tmp/actual-identities"
printf '%s\n' "commit $other_committer: identité: hote-local" \
    "commit $other_names: identité: hote-local" "commit $other_names: identité: hote-local" \
    > "$tmp/expected-identities"
diff -u "$tmp/expected-identities" "$tmp/actual-identities"
! grep -Fq 'kandev-agent@localhost' "$tmp/output" || exit 1
detect hote-local "$identity"
! grep -Fq 'kandev-agent@localhost' "$tmp/output" || exit 1

printf '%s\n' 'Tests de confidentialité réussis.'
