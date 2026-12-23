# Règles de travail du fork Telegram

Consulter la [feuille de route](ROADMAP.md) pour le périmètre du lot actif et l'[audit TG-P0](docs/AUDIT-P0.md) pour les contrats du SDK et les résultats de référence.

## Contrôles hors ligne

Utiliser le SDK et le cache de modules administrés en lecture seule. Exécuter depuis la racine du fork avec Bash. Renseigner `sha_teste` avec le SHA Git complet à vérifier. Le répertoire temporaire doit être autorisé en écriture. Si `TMPDIR` est absent ou inaccessible, choisir un emplacement inscriptible du workspace.

```bash
set -euo pipefail

sha_teste='<SHA Git complet>'
sdk=/srv/kandev-build/sdk/2d93502c256780e1f3d9df4348dafbd97b584188
export TMPDIR="${TMPDIR:-$PWD}"
w=$(mktemp -d "$TMPDIR/tg-p0.XXXXXX")
mkdir -p "$w/plugin" "$w/tmp"
ln -s "$sdk" "$w/kandev"
git archive "$sha_teste" | tar -x -C "$w/plugin"

export TMPDIR="$w/tmp"
export GOMODCACHE=/srv/kandev-build/gomod/telegram-0.1.6
export GOPROXY=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOENV=off
export GOCACHE="$w/gocache-tg"

cd "$w/plugin"
make check-tidy check-format vet test-backend verify-package-host
npm run test:ui
make test-package-verifier test-release-version
```

`check-tidy` reproduit hors ligne le contrôle `go mod tidy` de la CI. `make audit-recipes` (`npm audit`) requiert un accès réseau.

Pour un essai avant commit, copier dans l'extraction les seuls fichiers modifiés du lot. Si le profil empêche les sockets de boucle locale nécessaires à `test-backend`, exécuter les autres cibles séparément et utiliser le contrôleur Go Backend administré pour le SHA exact via `qa_go_status`. Vérifier l'état final du reçu, le SHA testé, le SHA du SDK, l'image et le résultat. Comparer les noms des tests et les échecs ou tests ignorés avec le reçu de référence dans le même environnement.

Garder le bac à sable actif et conserver la configuration globale. Éviter `go env -w`, `git config --global`, les téléchargements et les installations. Si Git demande un répertoire de confiance pour lire le SDK, utiliser `git -c safe.directory="$sdk" -C "$sdk" rev-parse HEAD`. Retirer les fichiers temporaires de l'espace de travail après les contrôles. Exclure des commits les archives `.tar.gz`, les sorties `.build/`, les caches et les fichiers de remplacement du bac à sable, dont `.bashrc`, `.mcp.json`, `.vscode/` et `.idea/`.

## Bot Telegram et données de test

Utiliser un seul poller par bot. Pour une recette, utiliser un bot distinct sur un Kandev de test selon le [scénario SMOKE](docs/SMOKE.md). Réserver le bot et le jeton de production à l'exploitation. Utiliser des exemples factices et garder secrets, jetons et identifiants réels de chats ou d'utilisateurs hors des journaux, tests, documents et captures.

## Droits et validation humaine

Toute modification de `manifest.yaml` doit conserver ou réduire les droits. Tout élargissement requiert un accord explicite de Florent. À partir de TG-V2a, le plugin accède aux tâches en lecture seule. Florent décide de leur passage en Done. Les questions et approbations officielles sont traitées dans Kandev. Les outils de retour projet proposés pour TG-V2b servent uniquement à recueillir, lire et accuser réception d'avis consultatifs.

## Idempotence de notify_user

Conserver la clé formée du workspace, du destinataire et de `idempotency_key` ainsi que le traitement des envois incertains documenté dans l'[audit](docs/AUDIT-P0.md#idempotence-de-notify_user). Une réservation sans résultat peut correspondre à un envoi accepté. Préserver la protection contre une répétition et couvrir tout changement de cette logique par des tests dédiés.

## Dépendances

Réutiliser le SDK et le code du fork. Si une nouvelle dépendance s'avère nécessaire, documenter son besoin et les possibilités examinées avant de l'introduire.

## Git, sécurité et revue

Conserver la branche assignée par Kandev. Pour le commit local, utiliser `git_commit` dans Dev Tools avec le SHA attendu et les seuls fichiers autorisés. Exécuter séquentiellement Gitleaks fichiers, Gitleaks historique et Semgrep via Dev Tools. Consigner les codes de sortie et les preuves sur le SHA contrôlé dans le plan Kandev, puis transmettre à la revue indépendante. Le workflow de développement s'arrête aux opérations Git locales. La publication, la fusion et le déploiement suivent les autorisations distinctes de Florent.
