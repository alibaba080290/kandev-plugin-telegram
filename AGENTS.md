# Règles de travail du fork Telegram

Consulter la [feuille de route](ROADMAP.md) pour le périmètre du lot actif et l'[audit TG-P0](docs/AUDIT-P0.md) pour les contrats du SDK et les résultats de référence.

## Contrôles hors ligne

Utiliser le SDK et le cache de modules administrés en lecture seule. Fournir `KANDEV_SDK_DIR` (racine du SDK épinglé) et `GOMODCACHE` (cache Go administré) dans l’environnement ou dans `.kandev-local.env`, un fichier local ignoré par Git. Exécuter depuis la racine du fork avec Bash. Renseigner `sha_teste` avec le SHA Git complet à vérifier. Si `TMPDIR` est absent ou inaccessible, définir un emplacement inscriptible du workspace.

```bash
set -euo pipefail

sha_teste='<SHA Git complet>'
if [ -f .kandev-local.env ]; then
    . ./.kandev-local.env
fi
sdk="${KANDEV_SDK_DIR:?définir KANDEV_SDK_DIR}"
export GOMODCACHE="${GOMODCACHE:?définir GOMODCACHE}"
git_dir=$(git rev-parse --absolute-git-dir)
export TMPDIR="${TMPDIR:-$PWD}"
w=$(mktemp -d "$TMPDIR/tg-p0.XXXXXX")
trap 'rm -rf -- "$w"' EXIT
mkdir -p "$w/plugin" "$w/tmp"
ln -s "$sdk" "$w/kandev"
git archive "$sha_teste" | tar -x -C "$w/plugin"
GIT_INDEX_FILE="$w/index" git read-tree "$sha_teste"

export TMPDIR="$w/tmp"
export GOPROXY=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOENV=off
export GOCACHE="$w/gocache-tg"
export npm_config_cache="$w/npm-cache"

cd "$w/plugin"
test "$(cat .kandev-sdk-ref)" = "$(git -c safe.directory="$sdk" -C "$sdk" rev-parse HEAD)"
go version
node --version
GIT_DIR="$git_dir" GIT_WORK_TREE="$w/plugin" GIT_INDEX_FILE="$w/index" make check-privacy
make test-privacy-check
sha256sum go.mod go.sum > "$w/mod.sha256"
make check-tidy
GOFLAGS=-mod=mod go mod tidy
sha256sum -c "$w/mod.sha256"
make check-format vet
make test-backend
npm ci --ignore-scripts --offline
npm run test:ui
make test-package-verifier test-release-version test-qa-controller test-qa-report
make verify-package-host
make build verify-package
package_file=$(make --no-print-directory -s package-file)
version=${package_file%.tar.gz}
sh scripts/verify-release-version.sh "v${version##*-}" "$package_file"
npm audit --audit-level=high --offline
sha256sum -c "$w/mod.sha256"
```

`check-tidy` et la normalisation avec `go mod tidy` reproduisent l'étape tidy de la CI. Les empreintes de `go.mod` et `go.sum` doivent rester identiques après la normalisation et à la fin de la séquence. Limiter `GOFLAGS=-mod=mod` à la commande de normalisation dans l'extraction.

- Le contrôle de la version minimale Kandev (`base-floor`, v0.95.0 selon `min_kandev_version`) est effectué par la CI distante. Le SDK administré ne permet pas de le reproduire hors ligne. Avant fusion, exiger un résultat vert sur le SHA exact de la PR, y compris pour toute modification de `server/` qui touche aux appels au SDK.
- Les contrôles npm hors ligne sont valables tant que `package-lock.json` ne déclare aucune dépendance. Pour un audit de la base d'avis en ligne ou si des dépendances sont ajoutées, la CI fait foi. Sa cible `make audit-recipes` utilise le réseau.
- La CI choisit Go selon `go.mod` et utilise Node 24. Consigner les versions Go et Node de la toolchain administrée dans les preuves locales. La CI fait foi en cas d'écart.

Pour un essai avant commit, copier dans l'extraction les seuls fichiers modifiés du lot. Si le profil empêche les sockets de boucle locale, omettre la ligne `make test-backend` et utiliser le contrôleur Go Backend administré pour le SHA exact via `qa_go_status`. Vérifier l'état final du reçu, le SHA testé, le SHA du SDK, l'image et le résultat. Comparer les noms des tests et les échecs ou tests ignorés avec le reçu de référence dans le même environnement.

Garder le bac à sable actif et conserver la configuration globale. Éviter `go env -w`, `git config --global`, les téléchargements et les installations. Si Git demande un répertoire de confiance pour lire le SDK, utiliser `git -c safe.directory="$sdk" -C "$sdk" rev-parse HEAD`. Retirer les fichiers temporaires de l'espace de travail après les contrôles. Exclure des commits les archives `.tar.gz`, les sorties `.build/`, les caches et les fichiers de remplacement du bac à sable, dont `.bashrc`, `.mcp.json`, `.vscode/` et `.idea/`.

## Contrôle Go administré (Kandev Dev Tools 0.5 ou supérieur)

Ce contrôle est obligatoire et non transférable. Il s'applique au dépôt `alibaba080290/kandev-plugin-telegram`, dans le périmètre admis par le contrôleur, aux étapes Développement, Test & Review et QA fonctionnelle et graphique. L'admission en QA exige un `QA_REVIEWED_COMMIT` égal à HEAD.

### Fonctionnement

Un contrôleur local lance automatiquement `go test -json -count=1 ./server/...`, hors ligne, sur le commit HEAD. Il ignore les fichiers non commités et produit au plus un reçu par tâche, SHA et étape.

Consulter ce reçu avec `qa_go_status(expected_head=<SHA complet en minuscules>)`. L'outil est en lecture seule et ne relance rien. Ne pas accéder à Docker, au socket, au registre ou aux journaux privés. Ne pas créer de commit vide ni déplacer la tâche pour forcer un test.

| Résultat | Conduite |
|---|---|
| `status=ok` | La lecture a réussi ; cela ne dit rien des tests |
| `pending`, `running` | Attente normale : rester à l'étape, sans interrogation rapide en boucle |
| `passed` | Vérifier le reçu complet |
| `failed` | Distinguer défaut, anomalie préexistante et limite technique |
| `blocked`, refus, résultat non vérifiable | Incident d'infrastructure à signaler au pilote |

Un reçu `running` sans mise à jour depuis plus de 15 minutes, ou `pending` anormalement long, est à signaler après vérification de l'admission.

### Reçu valide

`passed` exige `exit_code=0`, des tests réellement réussis, aucun test échoué ou ignoré, et la concordance exacte du commit, du dépôt et de l'étape.

Consigner `task_id`, `repository_id`, `commit`, `step_id`, `sdk_commit`, `image_id`, `snapshot_sha256`, `log_sha256`, `exit_code`, `tests.pass`, `tests.fail`, `tests.skip` et la date.

Le SDK doit correspondre à `.kandev-sdk-ref`. L'image doit correspondre à la référence administrée consignée dans le plan privé. En cas d'écart, demander la preuve du changement administré et réévaluer la comparaison.

Les valeurs du reçu restent dans le plan privé. Ne jamais écrire d'identifiant local, d'UUID ou d'empreinte d'installation dans ce dépôt.

### Par étape

- **Développement** : créer le commit local, puis obtenir le reçu de cette étape avant de transmettre.
- **Test & Review** : obtenir un reçu distinct pour le même SHA, avant d'écrire le marqueur.
- **QA**, si applicable : obtenir un troisième reçu. Ne pas créer une QA artificielle.

Comparer l'identité des tests entre la référence du lot et la version finale. Aucun nombre de tests n'est une constante du projet ; justifier tout ajout, retrait ou changement.

### Autres contrôles

Le reçu Go ne remplace pas, selon le périmètre : `make vet`, `make verify-package-host`, `make package`, `npm run test:ui`, les scans de sécurité et la recette réelle du bot.

Ne jamais utiliser le token de production, ni lancer deux pollers sur le même bot. Ne pas toucher au bot ni au Kandev de production.

## Bot Telegram et données de test

Utiliser un seul poller par bot. Pour une recette, utiliser un bot distinct sur un Kandev de test selon le [scénario SMOKE](docs/SMOKE.md). Réserver le bot et le jeton de production à l'exploitation. Utiliser des exemples factices et garder secrets, jetons et identifiants réels de chats ou d'utilisateurs hors des journaux, tests, documents et captures.

## Recette Telegram TG-QA

En Développement, en Test & Review et en QA, contrôler les scénarios `TestSmokeSim_*` dans le reçu Go Backend de l’étape sur le SHA exact. Comparer les identités de tests avec la référence du lot. Les tests utilisent un faux Bot API avec boucle locale. Exécuter également `make test-qa-report` et `make test-qa-controller` hors ligne. Le second contrôle utilise Python 3 et un faux Docker.

### Recette RÉEL avec Dev Tools 0.7

Réserver les trois opérations à l’étape QA du lot TG-RECETTE. Passer `expected_head` avec le SHA Git complet du HEAD, qui doit correspondre au marqueur `QA_REVIEWED_COMMIT` de la revue. Le mainteneur prépare TEST et admet le [contrôleur administré](tools/qa-controller/INSTALL.md). Accéder à la recette exclusivement par Dev Tools. Tout accès direct au jeton, au socket Docker, à Docker, au contrôleur ou à TEST est interdit.

1. Appeler `qa_recette_start` une fois. La demande asynchrone lance la construction du paquet sur le SHA exact, puis la recette de ce paquet. Chaque phase produit son propre reçu. Un seul run est admis par tâche et par SHA. Une relance sur le même SHA exige un réarmement par le mainteneur.
2. Espacer les consultations `qa_recette_status` et suivre le run jusqu’à son état final.
3. Lire les rapports RÉEL Markdown et JSON via `qa_recette_report` (`view=report` par défaut). Utiliser `view=logs` pour consulter les événements structurés expurgés si nécessaire. Les preuves détaillées restent dans l’espace administré.

Consigner dans le plan un résumé expurgé avec le SHA testé, le label `REAL`, les résultats de chaque phase et le résultat global, les empreintes `receipt_sha256` et `package_sha256`, les valeurs de `kandev_version_verified` et `stop_verified`, la mémoire échantillonnée et les écarts. Répartir les scénarios par statut (`passed`, `failed`, `manual`, `unavailable`, `incomplete`) et signaler toute preuve manquante. Pour la mémoire, relever le maximum observé en octets, la méthode et le nombre d’échantillons disponibles.

Au premier palier, le mainteneur exécute manuellement les gestes utilisateur indiqués par la [matrice SMOKE](docs/QA-MATRICE.md), et le pilote consigne leurs résultats. Un reçu partiel laisse les réserves ouvertes. Le mainteneur décide de chaque levée après examen des preuves RÉEL requises sur ce SHA.

### Rapports SIMULÉ et citations des preuves

Dans les rapports de revue, de QA et de synthèse, citer le SHA testé, le label `SIMULATED` ou `REAL`, l’empreinte `receipt_sha256` et les écarts. Pour un rapport SIMULÉ, citer aussi `result` et `backend.state` à côté de l’empreinte. Conserver les preuves d’environnement et les journaux expurgés en interne.

`tools/qa-report` produit uniquement les deux formats SIMULÉ depuis la réponse JSON du Go Backend. Configurer le SDK et les caches hors ligne. Choisir un chemin inscriptible pour le binaire temporaire (`generateur`) et un préfixe de sortie (`rapport`) libre.

```sh
go build -o "$generateur" ./tools/qa-report
"$generateur" -sha "$sha_teste" -plugin-version "$version_plugin" -output "$rapport" < "$recu_go"
```

Le générateur renvoie 0 lorsque les deux rapports sont écrits avec `result=passed`. Il renvoie 1 lorsque les deux rapports sont écrits avec `result=failed` ou `result=incomplete`. Citer ce résultat avec la mention **NON CONFORME**. Le code 2 signale un reçu inutilisable, des arguments invalides ou une erreur d’écriture. Choisir un nouveau préfixe pour chaque génération afin de préserver les rapports précédents.

Un exemple versionné peut citer le commit qui porte le banc, avant l’ajout du rapport lui-même. Vérifier également l’exécution sur le commit final du lot.

## Droits et validation humaine

Toute modification de `manifest.yaml` doit conserver ou réduire les droits. Tout élargissement requiert un accord explicite du mainteneur. À partir de TG-V2a, le plugin accède aux tâches en lecture seule. Le mainteneur décide de leur passage en Done. Les questions et approbations officielles sont traitées dans Kandev. Les outils de retour projet proposés pour TG-V2b servent uniquement à recueillir, lire et accuser réception d'avis consultatifs.

## Idempotence de notify_user

Conserver la clé formée du workspace, du destinataire et de `idempotency_key` ainsi que le traitement des envois incertains documenté dans l'[audit](docs/AUDIT-P0.md#idempotence-de-notify_user). Une réservation sans résultat peut correspondre à un envoi accepté. Préserver la protection contre une répétition et couvrir tout changement de cette logique par des tests dédiés.

## Dépendances

Réutiliser le SDK et le code du fork. Si une nouvelle dépendance s'avère nécessaire, documenter son besoin et les possibilités examinées avant de l'introduire.

## Git, sécurité et revue

En développement, en revue et en QA, exécuter `make check-privacy` sur l’arbre du SHA contrôlé. Utiliser des rôles génériques et garder les UUID de tâches, versions installées, chemins locaux, adresses IP privées et noms de machine hors des fichiers, messages de commit, textes de PR, captures et rapports publiés. Le fichier facultatif `PRIVACY_EXTRA_TERMS_FILE` contient un terme local par ligne et reste hors du dépôt. Pour inventorier les détections dans l’historique accessible depuis HEAD, utiliser `sh scripts/privacy-check.sh --history` et consigner les catégories et les nombres.

Vérifier le message de commit et, à l’étape de préparation de la publication, le fichier contenant le titre et le corps de la PR avec `sh scripts/privacy-check.sh --text FICHIER`. Effectuer ce contrôle avant `github_publish`, en plus des scans de sécurité.

Conserver la branche assignée par Kandev. Pour le commit local, utiliser `git_commit` dans Dev Tools avec le SHA attendu et les seuls fichiers autorisés. Exécuter séquentiellement Gitleaks fichiers, Gitleaks historique et Semgrep via Dev Tools. Consigner les codes de sortie et les preuves sur le SHA contrôlé dans le plan Kandev, puis transmettre à la revue indépendante. Le workflow de développement s'arrête aux opérations Git locales. La publication, la fusion et le déploiement suivent les autorisations distinctes du mainteneur.
