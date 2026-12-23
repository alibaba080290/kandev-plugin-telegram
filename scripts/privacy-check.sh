#!/bin/sh
set -eu
export LC_ALL=C

usage() {
    printf '%s\n' 'Usage : privacy-check.sh [--help | --history | --text FICHIER]'
}

fail() {
    printf '%s\n' 'Contrôle de confidentialité impossible.' >&2
    exit 2
}

mode=tree
case "$#:${1:-}" in
    0:) ;;
    1:--help) usage; exit 0 ;;
    1:--history) mode=history ;;
    2:--text) mode=text; input=$2; [ -f "$input" ] && [ -r "$input" ] || fail ;;
    *) usage >&2; exit 2 ;;
esac
tmp=$(mktemp -d "${TMPDIR:-${PWD}}/tg-privacy.XXXXXX" 2>/dev/null) || fail
trap 'rm -rf -- "$tmp"' EXIT
trap 'exit 2' HUP INT TERM

terms=$tmp/terms
: > "$terms"
if [ -n "${PRIVACY_EXTRA_TERMS_FILE:-}" ]; then
    [ -f "$PRIVACY_EXTRA_TERMS_FILE" ] && [ -r "$PRIVACY_EXTRA_TERMS_FILE" ] || fail
    grep -v '^[[:space:]]*$' -- "$PRIVACY_EXTRA_TERMS_FILE" > "$terms" 2>/dev/null ||
        [ "$?" -eq 1 ] || fail
fi

octet='(25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])'
ipv4="(^|[^0-9A-Za-z.])(10\\.$octet|172\\.(1[6-9]|2[0-9]|3[01])|192\\.168|100\\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7]))\\.$octet\\.$octet([^0-9A-Za-z.]|$)"
ipv6='(^|[^0-9a-f:])f[cd][0-9a-f]{2}:(([0-9a-f]{1,4}:){6}[0-9a-f]{1,4}|([0-9a-f]{1,4}:){0,6}:([0-9a-f]{1,4}:){0,5}[0-9a-f]{0,4})([^0-9a-z:]|$)'
email='[a-z0-9.!_%+-]+@[a-z0-9-]+(\.[a-z0-9-]+)+'
host_path='(^|[^a-z0-9._/-])(/(home|srv|data|opt|root)/|/usr/local/sbin(/|[^a-z0-9_/-]|$))'
uuid='(^|[^[:alnum:]])[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}([^[:alnum:]]|$)'
github_email='[0-9]+\+[a-z0-9-]+@users\.noreply\.github\.com'
numeric="(^|[^[:alnum:]])($github_email|-?[0-9]{9,})([^[:alnum:]]|$)"
hostname='[a-z0-9-]+(\.[a-z0-9-]+)*\.(local|ts\.net)([^a-z0-9.-]|$)|[a-z0-9.!_%+-]+@localhost([^a-z0-9.-]|$)'
bot_token='(^|[^[:alnum:]])[0-9]{8,10}:[a-z0-9_-]{35}([^a-z0-9_-]|$)'

found=0

# Exemptions limitées aux valeurs fictives dans leurs fichiers de test.
# Les métadonnées générées restent soumises aux autres catégories.
allowed() {
    case "$1:$2:$3" in
        server/config_test.go:ipv4-privee:192.168.1.20 | \
        server/config_test.go:hote-local:kandev.local | \
        server/config_test.go:hote-local:kandev.local? | \
        server/config_test.go:hote-local:kandev.tail.ts.net | \
        server/config_test.go:hote-local:kandev.tail.ts.net? | \
        server/plugin_test.go:hote-local:kandev.local | \
        server/plugin_test.go:hote-local:kandev.local?) return 0 ;;
    esac
    case "$2" in
        email)
            case "$3" in
                noreply@github.com|*@users.noreply.github.com|\
                *@example|*@example.com|*@example.net|*@example.org|\
                *.example|*.example.com|*.example.net|*.example.org|*.test|*.invalid|*.localhost)
                    return 0 ;;
            esac ;;
        id-numerique)
            case "$3" in *+*@users.noreply.github.com) return 0 ;; esac
            case "$1:${3#-}" in
                server/config_test.go:123456789|server/state_test.go:987654321|\
                server/state_test.go:987654321012|go.mod:*|go.sum:*|package-lock.json:*) return 0 ;;
            esac ;;
    esac
    return 1
}

report() {
    printf '%s: %s\n' "$1" "$2"
    found=$((found + 1))
}

scan_pattern() {
    grep -inIoE -- "$2" "$scan_file" > "$tmp/matches" 2>/dev/null || [ "$?" -eq 1 ] || fail
    while IFS= read -r match; do
        value=${match#*:}
        case "$1" in
            email|id-numerique)
                value=$(printf '%s\n' "$value" | tr '[:upper:]' '[:lower:]') ;;
        esac
        case "$1" in
            ipv4-privee|id-numerique)
                # Retirer les délimiteurs consommés par le motif ERE.
                case "$value" in [!0-9-]*) value=${value#?} ;; esac
                case "$value" in *[!0-9a-z]) value=${value%?} ;; esac ;;
        esac
        if allowed "$scan_path" "$1" "$value"; then
            continue
        fi
        if [ "$mode" = history ]; then
            report "$scan_location" "$1"
        else
            report "$scan_location:${match%%:*}" "$1"
        fi
    done < "$tmp/matches"
}

scan() {
    scan_file=$1 scan_path=$2 scan_location=$3
    # Une valeur détectée ne doit pas non plus apparaître dans un nom affiché.
    location_pattern="$ipv4|$ipv6|$email|$host_path|$uuid|$numeric|$hostname|$bot_token"
    if printf '%s\n' "$scan_path" | grep -iqE "$location_pattern" ||
       { [ -s "$terms" ] && printf '%s\n' "$scan_path" | grep -iqFf "$terms"; }; then
        scan_location=${scan_location%"$scan_path"}'[chemin masqué]'
    fi
    case "$scan_path" in
        # Le détecteur décrit les règles et leurs exceptions. Son test
        # contient des valeurs positives factices pour chaque règle.
        scripts/privacy-check.sh|scripts/test-privacy-check.sh) ;;
        *)
            scan_pattern ipv4-privee "$ipv4"
            scan_pattern ipv6-ula "$ipv6"
            scan_pattern email "$email"
            scan_pattern chemin-hote "$host_path"
            scan_pattern uuid "$uuid"
            scan_pattern id-numerique "$numeric"
            scan_pattern hote-local "$hostname"
            scan_pattern jeton-bot "$bot_token" ;;
    esac
    if [ -s "$terms" ]; then
        grep -inIFf "$terms" -- "$scan_file" > "$tmp/matches" 2>/dev/null || [ "$?" -eq 1 ] || fail
        while IFS=: read -r line ignored; do
            if [ "$mode" = history ]; then
                report "$scan_location" terme-local
            else
                report "$scan_location:$line" terme-local
            fi
        done < "$tmp/matches"
    fi
}

scan_tree() {
    git -c core.quotePath=false ls-files --deduplicate > "$tmp/files" 2>/dev/null || fail
    while IFS= read -r path; do
        # Git cite les noms contenant des caractères de contrôle. Refuser
        # l'analyse si un nom n'est pas représentable par une ligne.
        case "$path" in \"*) fail ;; esac
        if [ -L "./$path" ]; then
            readlink -- "./$path" > "$tmp/link" 2>/dev/null || fail
            scan "$tmp/link" "$path" "$path"
        elif [ -f "./$path" ]; then
            scan "./$path" "$path" "$path"
        fi
    done < "$tmp/files"
}

scan_added_lines() {
    git -c core.quotePath=false show --format= --no-color --no-ext-diff --no-textconv \
        --no-renames --diff-merges=first-parent --src-prefix=a/ --dst-prefix=b/ \
        "$commit" -- > "$tmp/patch" 2>/dev/null || fail
    path= in_hunk=false
    : > "$tmp/added"
    tab=$(printf '\t')
    while IFS= read -r line; do
        case "$line" in
            'diff --git '*)
                if [ -s "$tmp/added" ]; then
                    scan "$tmp/added" "$path" "$label: $path"
                fi
                path= in_hunk=false
                : > "$tmp/added" ;;
            '+++ b/'*)
                if [ "$in_hunk" = false ]; then
                    path=${line#'+++ b/'}
                    path=${path%"$tab"}
                    continue
                fi ;;
            '+++ "'*) [ "$in_hunk" = true ] || fail ;;
            '@@ '*) in_hunk=true ;;
        esac
        case "$line" in
            +*)
                if [ "$in_hunk" = true ] && [ -n "$path" ]; then
                    printf '%s\n' "${line#+}" >> "$tmp/added"
                fi ;;
        esac
    done < "$tmp/patch"
    if [ -s "$tmp/added" ]; then
        scan "$tmp/added" "$path" "$label: $path"
    fi
}

case "$mode" in
    text) scan "$input" '' 'texte' ;;
    tree|history)
        root=$(git rev-parse --show-toplevel 2>/dev/null) || fail
        cd -- "$root" || fail
        if [ "$mode" = tree ]; then
            scan_tree
        else
            # CONF-01 (décision du mainteneur du 2026-12-23) : identité exacte des commits locaux Dev Tools.
            devtools_identity='Kandev Dev Tools <kandev-agent@localhost>'
            git rev-list HEAD > "$tmp/commits" 2>/dev/null || fail
            while IFS= read -r commit; do
                label="commit $(git rev-parse --short "$commit" 2>/dev/null)" || fail
                git show -s --format=%B "$commit" -- > "$tmp/meta" 2>/dev/null || fail
                scan "$tmp/meta" '' "$label: message"
                git show -s --format='%an <%ae>%n%cn <%ce>' "$commit" -- > "$tmp/meta" 2>/dev/null || fail
                grep -vxF -- "$devtools_identity" "$tmp/meta" > "$tmp/identities" 2>/dev/null ||
                    [ "$?" -eq 1 ] || fail
                scan "$tmp/identities" '' "$label: identité"
                scan_added_lines
            done < "$tmp/commits"
        fi ;;
esac
printf '%s détection(s) de confidentialité.\n' "$found"
if [ "$found" -gt 0 ]; then
    exit 1
fi
