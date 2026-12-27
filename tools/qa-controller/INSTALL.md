# Installation par le mainteneur

Cette procédure concerne le contrôleur hôte et le Kandev TEST existant. Les essais du dépôt s’exécutent avec `make test-qa-controller` et un faux Docker. L’admission du contrôleur et la configuration de l’hôte relèvent du mainteneur.

## Préparer TEST et les artefacts

1. Vérifier la version cible Kandev 0.109.0 et épingler l’image déjà provisionnée. Si elle manque, la provisionner côté administration. Conserver le conteneur et ses données factices. Pour une instance existante, vérifier le label, les volumes, le réseau, le port publié en boucle locale et l’absence de montage hôte ou de socket Docker. Réserver le label et les ressources au seul TEST.
2. Préparer sur TEST des espaces et des tâches factices, une demande officielle à traiter dans Kandev et un bot distinct. Fournir l’URL de test pour les parcours de liens. Configurer le bot dans l’instance TEST et dans le fichier privé du contrôleur. Vérifier que ce bot a un seul poller et que l’administration de TEST n’accorde aucun accès à la production.
3. Depuis la chaîne de packaging approuvée, produire le paquet hôte du SHA complet demandé avec le SDK épinglé, puis exécuter `make verify-package-host`. Déposer l’archive sous le nom `SHA.tar.gz` et l’attestation `SHA.json` décrite dans la [spécification](SPEC.md). Le dépôt d’artefacts est géré côté hôte et accessible en lecture seule au contrôleur. Le SHA doit être celui de l’instantané construit. Réserver les droits d’écriture à la chaîne qui établit cette provenance.
4. Si l’hôte refuse une installation parce que la version est déjà présente, conserver les données et le reçu d’échec. Le mainteneur détermine comment rendre le paquet exact installable par l’API supportée. Traiter toute réapprobation éventuelle dans Kandev, après lecture du manifeste.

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

Personnaliser la copie locale en dehors de Git. Choisir `memory_mib` et `cpu_millis` selon les ressources admises pour TEST. Diriger `lock_file` vers un fichier de verrou existant ou créable dans un répertoire administré et partagé avec les autres contrôleurs lourds. Configurer ces contrôleurs avec le même verrou avant tout run. Les durées maximales du service doivent couvrir les scénarios, dont l’attente d’expiration d’une heure. Prévoir une vérification d’arrêt de TEST par le superviseur si le processus est tué sans exécuter son nettoyage.

Pour interrompre un run, le superviseur envoie SIGTERM et accorde au minimum 45 secondes avant SIGKILL. Le délai couvre l’arrêt Docker demandé avec `--time 10`, le délai de commande de 30 secondes et une marge de publication. Prévoir une fenêtre plus longue si les commandes de vérification ou de collecte risquent d’atteindre leur propre délai.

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
