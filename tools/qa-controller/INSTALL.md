# Installation par le mainteneur

Cette procédure concerne le contrôleur hôte et le Kandev TEST existant. Les essais du dépôt s’exécutent avec `make test-qa-controller` et un faux Docker. L’admission du contrôleur et la configuration de l’hôte relèvent du mainteneur.

## Préparer TEST et les artefacts

1. Vérifier la version cible Kandev 0.109.0 et épingler l’image déjà provisionnée. Si elle manque, la provisionner côté administration. Conserver le conteneur et ses données factices. Pour une instance existante, vérifier le label, les volumes, le réseau, le port publié en boucle locale et l’absence de montage hôte ou de socket Docker. Réserver le label et les ressources au seul TEST.
2. Préparer sur TEST des espaces et des tâches factices, une demande officielle à traiter dans Kandev et un bot distinct. Fournir l’URL de test pour les parcours de liens. Configurer le bot dans l’instance TEST et dans le fichier privé du contrôleur. Vérifier que ce bot a un seul poller et que l’administration de TEST n’accorde aucun accès à la production.
3. Depuis la chaîne de packaging approuvée, produire le paquet hôte du SHA complet demandé avec le SDK épinglé, puis exécuter `make verify-package-host`. Déposer l’archive sous le nom `SHA.tar.gz` et l’attestation `SHA.json` décrite dans la [spécification](SPEC.md). Le dépôt d’artefacts est géré côté hôte et accessible en lecture seule au contrôleur. Le SHA doit être celui de l’instantané construit. Réserver les droits d’écriture à la chaîne qui établit cette provenance.
4. Avant chaque nouveau SHA, le mainteneur vérifie que TEST est dans un état pré-installation. La lecture authentifiée du plugin doit renvoyer un enregistrement existant et la version du paquet demandé doit être installable. Tous les SHA du cycle partagent la même version. Une fois cette version installée, un nouveau SHA reçoit HTTP 409 (`package_version_conflict`) tant que TEST reste dans cet état. Le mainteneur choisit entre la restauration d’un instantané des volumes TEST et une désinstallation administrée avec préparation de la version de départ nécessaire. Conserver le reçu d’un éventuel refus. Traiter toute réapprobation dans Kandev après lecture du manifeste.

## Installer le service

Créer un compte système dédié au contrôleur. Le lanceur POSIX utilise Python 3 et la bibliothèque standard. Le contrôleur utilise le client Docker autorisé par le mainteneur via un environnement de service fixe. Épingler le daemon et le contexte Docker dans cette configuration. Le compte d’exécution et son service disposent des droits nécessaires à TEST. Les agents accèdent uniquement au futur outil MCP.

Définir localement les variables de cette séquence avec les chemins et le compte choisis pour l’hôte. Installer le code relu en lecture seule et préparer les dossiers privés du service.

```sh
sudo install -d -m 0755 "$controller_install_dir/suite"
sudo install -m 0755 kandev-qa-recette "$controller_install_dir/kandev-qa-recette"
sudo install -m 0644 controller.py "$controller_install_dir/controller.py"
sudo install -m 0644 suite/scenarios.json "$controller_install_dir/suite/scenarios.json"
sudo install -d -o "$controller_account" -m 0700 "$controller_config_dir" "$controller_reports_dir"
sudo install -o "$controller_account" -m 0600 config.example "$controller_config_file"
```

Personnaliser la copie locale en dehors de Git. Choisir `memory_mib` et `cpu_millis` selon les ressources admises pour TEST. Diriger `lock_file` vers un fichier de verrou existant ou créable dans un répertoire administré et partagé avec les autres contrôleurs lourds. Configurer ces contrôleurs avec le même verrou avant tout run.

Le [contrat des délais](SPEC.md#disponibilité-et-installation) couvre deux démarrages de 120 s par défaut et une installation de 120 s. Ajouter deux attentes de connexion du bot de 60 s, 4 650 s pour la suite complète avec adaptateur et jusqu’à 310 s pour les commandes Docker et l’échantillonnage. Avec une marge de publication, prévoir au minimum 95 minutes pour la suite complète avec les réglages par défaut et 105 minutes avec les délais maximaux. Recalculer ce budget si la suite change.

Pour interrompre un run, le superviseur envoie SIGTERM et accorde au moins 120 secondes avant SIGKILL. Le nettoyage peut consommer 5 s d’échantillonnage, 30 s pour l’arrêt Docker (dont `--time 10`), 30 s pour la vérification et 30 s pour les logs. Le reste couvre l’expurgation et la publication du reçu. Prévoir une vérification d’arrêt de TEST par le superviseur si le processus est tué avant la fin de son nettoyage.

Créer les fichiers privés en mode `0600`, avec le compte du contrôleur comme propriétaire. Le fichier du jeton contient uniquement le jeton du bot TEST. Le fichier d’authentification contient un objet JSON avec les seuls en-têtes admis `Authorization`, `Cookie` et `Origin` selon l’authentification TEST validée. Le fichier d’expurgation contient une valeur littérale par ligne, dont les identifiants Telegram utilisés, valeurs de cookies, chemins locaux et autres valeurs sensibles susceptibles d’être journalisées. Inscrire aussi les variantes effectivement susceptibles d’être émises par le runtime. Les outils MCP doivent éviter de retourner les valeurs de configuration et les logs bruts.

Configurer `scenario_driver` avec le chemin absolu de l’adaptateur hôte approuvé, si disponible. Cet exécutable appartient au mainteneur ou au compte du contrôleur et utilise le [contrat des scénarios](suite/README.md). Valider sur TEST les routes HTTP, l’authentification, les appels d’outils et les fixtures. Laisser la valeur à `null` tant que ce contrat est incomplet. Les scénarios dépendants restent indisponibles dans le reçu.

## Vérifier et exposer les opérations

Tester d’abord la configuration en lecture, puis lancer un run avec le SHA approuvé depuis le service. Les variables ci-dessous sont définies localement.

```sh
sudo -u "$controller_account" env KANDEV_QA_CONFIG="$controller_config_file" \
    "$controller_install_dir/kandev-qa-recette" status
sudo -u "$controller_account" env KANDEV_QA_CONFIG="$controller_config_file" \
    "$controller_install_dir/kandev-qa-recette" run --sha "$sha_teste"
```

Le contrôleur imprime l’identifiant du run, le résultat et l’empreinte du reçu. Lire les preuves avec `receipt --run ID` et `logs --run ID`. Après toute exécution, vérifier que le conteneur TEST est arrêté et consigner le maximum mémoire observé, la cadence et le nombre d’échantillons. Conserver les preuves dans l’espace administré.

Pour `run`, le code 0 correspond à un reçu `passed`. Le code 1 accompagne un reçu `failed`, `incomplete` ou `interrupted`. Une interruption avant le démarrage de TEST renvoie un statut `blocked` avec le motif `interrupted` et le code 2, sans reçu. Si un reçu indique `stop_unverified`, vérifier l’arrêt de TEST côté superviseur.

Prévoir dans la durée du service une fenêtre fixe de 60 secondes pour la connexion du bot après l’installation et une seconde fenêtre identique après le redémarrage. Le contrôleur sonde immédiatement et attend deux secondes au plus entre deux essais. Le reçu indique `test_bot_not_connected` si le bot n’a pas confirmé sa connexion à l’expiration de la fenêtre.

Pour l’exposition MCP, proposer les quatre opérations fermées de la [spécification](SPEC.md). Restreindre `run` au dépôt, à la tâche et à l’étape QA autorisés, au SHA relu et à un paquet de provenance établie. Filtrer les lectures de reçus et journaux sur les runs appartenant à la tâche appelante. Épingler le chemin du contrôleur et la configuration dans le service. Cette proposition requiert l’intervention du mainteneur sur Dev Tools.

## Vérifier les tests HTTP en boucle locale

Sur l’hôte administré, le mainteneur exécute la commande suivante avec `controller_checkout` sur l’arbre du SHA complet `sha_teste`. Elle utilise l’API Kandev factice en boucle locale et le faux Docker. Elle affiche les trois noms de tests en mode verbeux et le code de sortie. Une permission de socket manquante produit un échec. Conserver le SHA, les noms, les résultats et le code de sortie. La recette RÉEL exige un code 0 et les trois tests exécutés avec succès.

```sh
(
    rc=0
    cd "$controller_checkout" || exit 2
    if test "$(git rev-parse HEAD)" = "$sha_teste" &&
        git diff --quiet "$sha_teste" -- tools/qa-controller; then
        KANDEV_QA_REQUIRE_LOOPBACK=1 sh tools/qa-controller/test.sh -v \
            ControllerTest.test_loopback_startup_and_restart \
            ControllerTest.test_loopback_lost_response_after_upload \
            ControllerTest.test_loopback_install_timeout_after_upload || rc=$?
    else
        rc=2
    fi
    printf 'qa_controller_loopback_rc=%s\n' "$rc"
    exit "$rc"
)
```

## Mettre à jour et revenir à la version précédente

Le mainteneur attend la fin des runs puis suspend les nouvelles admissions avant la mise à jour. Il choisit localement `controller_checkout` (dépôt contenant le SHA livré), `sha_livre`, `controller_install_dir`, `controller_backup_dir` (répertoire de sauvegarde existant et privé) et `broker_service`. Les variables de compte et de configuration sont celles de l’installation initiale.

```sh
set -eu
backup="$controller_backup_dir/$(date -u +%Y%m%dT%H%M%SZ)"
sudo mkdir -m 0700 "$backup" "$backup/suite"
for file in kandev-qa-recette controller.py suite/scenarios.json; do
    sudo cp -p "$controller_install_dir/$file" "$backup/$file"
done

test "$(git -C "$controller_checkout" rev-parse HEAD)" = "$sha_livre"
for file in kandev-qa-recette controller.py suite/scenarios.json; do
    expected=$(git -C "$controller_checkout" show "$sha_livre:tools/qa-controller/$file" | sha256sum)
    source_hash=$(sha256sum "$controller_checkout/tools/qa-controller/$file")
    test "${source_hash%% *}" = "${expected%% *}"
    mode=0644
    if [ "$file" = kandev-qa-recette ]; then mode=0755; fi
    sudo install -m "$mode" "$controller_checkout/tools/qa-controller/$file" "$controller_install_dir/$file"
    installed_hash=$(sha256sum "$controller_install_dir/$file")
    test "${installed_hash%% *}" = "${expected%% *}"
done

sudo systemctl restart "$broker_service"
systemctl is-active "$broker_service"
sudo -u "$controller_account" env KANDEV_QA_CONFIG="$controller_config_file" \
    "$controller_install_dir/kandev-qa-recette" status
```

Le mainteneur vérifie le retour `idle` et le statut du broker avant de rouvrir les admissions. Il conserve la sauvegarde et les empreintes dans l’espace administré. Si une vérification échoue, garder les admissions suspendues et restaurer les trois fichiers depuis la sauvegarde horodatée, puis redémarrer et vérifier de nouveau.

```sh
for file in kandev-qa-recette controller.py suite/scenarios.json; do
    sudo cp -p "$backup/$file" "$controller_install_dir/$file"
    sudo cmp "$backup/$file" "$controller_install_dir/$file"
done
sudo systemctl restart "$broker_service"
systemctl is-active "$broker_service"
sudo -u "$controller_account" env KANDEV_QA_CONFIG="$controller_config_file" \
    "$controller_install_dir/kandev-qa-recette" status
```

## Mettre à jour et vérifier la projection du broker B-8

La projection est administrée sur l’hôte. Après la fin des runs, suspendre les admissions et sauvegarder le code et la configuration de la projection. Utiliser des variables locales. Par exemple, `broker_projection_file` désigne le fichier installé, `broker_projection_candidate` sa version relue, et `broker_projection_backup` un chemin de sauvegarde horodaté dans un répertoire privé. Pour une projection répartie sur plusieurs fichiers, sauvegarder chacun d’eux avant de les remplacer.

1. Construire la projection à partir d’une liste de champs admis. Valider chaque valeur de `errors` contre `ERROR_CODES` du contrôleur livré, puis l’exposer dans `error_codes`. Refuser entièrement un reçu contenant un code inconnu. Valider `phase_reached` et `failure_phase` contre `PHASES`, avec `null` autorisé pour `failure_phase` seul. Exclure les textes libres, les chemins des preuves et les secrets de la sortie MCP, y compris lors d’un refus.
2. Sauvegarder la projection puis déployer le candidat relu. Redémarrer et vérifier le service du broker.

   ```sh
   sudo cp -p "$broker_projection_file" "$broker_projection_backup"
   sudo cp "$broker_projection_candidate" "$broker_projection_file"
   sudo systemctl restart "$broker_service"
   systemctl is-active "$broker_service"
   ```

3. Via le banc de projection administré, présenter un reçu factice d’échec d’installation avec `errors=["package_version_conflict"]`, `failure_phase=install` et `phase_reached=stop`. Vérifier en sortie MCP `error_codes=["package_version_conflict"]` et les deux phases. Ajouter un code factice absent d’`ERROR_CODES` dans un second reçu et vérifier que le rapport est refusé avec un diagnostic fermé. Insérer des marqueurs factices de chemin et de secret dans des champs hors projection et vérifier leur absence dans les deux sorties MCP. Consigner les résultats et les empreintes des fichiers déployés avant de rouvrir les admissions. Ces essais utilisent des reçus construits pour la projection.
4. Si un essai échoue, maintenir les admissions suspendues, restaurer les fichiers sauvegardés, redémarrer le broker et vérifier le service. Pour le fichier d’exemple :

   ```sh
   sudo cp -p "$broker_projection_backup" "$broker_projection_file"
   sudo cmp "$broker_projection_backup" "$broker_projection_file"
   sudo systemctl restart "$broker_service"
   systemctl is-active "$broker_service"
   ```
