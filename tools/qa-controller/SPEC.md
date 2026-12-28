# Contrôleur administré de recette Telegram

Le contrôleur utilise l’instance Kandev TEST existante, la version cible 0.109.0 et le bot dédié. Il fonctionne côté hôte. Le mainteneur installe le contrôleur, prépare les données factices et confirme leur cloisonnement. Les appels MCP proposés seront admis à l’étape QA sur le SHA relu. Ils ne transportent que les arguments indiqués.

| Opération | Entrée | Résultat |
| --- | --- | --- |
| `status` | aucune | Disponibilité du verrou et du service. |
| `run --sha SHA` | SHA complet en minuscules | Installe le paquet attesté, exécute la suite et renvoie l’identifiant du reçu et l’état du run. |
| `receipt --run ID` | identifiant opaque du run | Reçu JSON publié atomiquement dans le dossier du run. |
| `logs --run ID` | identifiant opaque du run | Journal déjà expurgé. |

Toutes les autres entrées sont rejetées. Les opérations de démarrage, d’arrêt et de redémarrage sont internes à `run`. Le service MCP doit injecter la configuration de confiance et interdire à l’appelant de choisir un chemin, un conteneur, une commande, un endpoint ou des variables d’environnement.

## Admission et cycle de vie

1. Prendre le verrou inter-contrôleurs partagé par TEST et les contrôleurs lourds. Refuser immédiatement un second run.
2. Vérifier le paquet dans un répertoire d’artefacts administré en lecture seule. La chaîne de build approuvée y dépose une archive `SHA.tar.gz` et une attestation `SHA.json` contenant `sha`, `sha_base`, `sdk_commit`, `plugin_version` et `package_sha256`. Comparer les octets du paquet et le SDK épinglé à la configuration. Les agents proposent cette intégration. Le producteur des attestations et le service qui les consomme appartiennent à la frontière de confiance de l’hôte.
3. Vérifier le nom, l’identifiant immuable, le label TEST, l’identifiant d’image et la liste blanche d’un réseau et de volumes dédiés. Admettre un conteneur arrêté, sans privilège, sans montage hôte, sans accès au socket Docker, avec politique de redémarrage désactivée. Le mainteneur vérifie que le réseau, les volumes et la publication en boucle locale sont dédiés à TEST et compatibles avec la politique réseau. Le serveur HTTP de TEST est joint uniquement par le port déclaré par Docker pour cette cible précise.
4. Mettre à jour la cible existante avec `--memory`, `--memory-swap` égal à la mémoire et `--cpus`. Vérifier les plafonds effectifs avant le démarrage. Toute mutation Docker utilise l’identifiant immuable vérifié.
5. Démarrer TEST, vérifier sa disponibilité selon le contrat ci-dessous et présenter une seule fois le paquet local par POST multipart. Vérifier l’acceptation, l’état de chargement, le manifeste de lecture et le statut du plugin.
6. Exécuter les scénarios avant et après `docker restart`, en gardant les mêmes volumes. Les scénarios déclaratifs précisent les observations que le contrôleur exige de l’adaptateur de test. L’adaptateur est installé par le mainteneur uniquement quand les contrats HTTP et le client utilisateur de test sont admis. Une observation manquante produit un résultat incomplet ou un échec.
7. Échantillonner la mémoire avec `docker stats --no-stream` pendant les scénarios. Consigner le maximum observé en octets, la méthode et le nombre d’échantillons. Ce maximum dépend de la cadence et de la disponibilité de Docker. La première mesure RÉEL reste à relever.
8. Arrêter TEST et vérifier que Docker confirme l’arrêt. SIGTERM, SIGINT et SIGHUP interrompent immédiatement le sondage ou le scénario en cours. Les résultats déjà enregistrés sont conservés et aucun scénario suivant ne démarre. Le nettoyage mène à terme l’arrêt, la collecte des journaux, leur expurgation et la publication du reçu. Tout signal reçu pendant ce nettoyage est enregistré sans interrompre ces opérations. SIGKILL exige une vérification d’arrêt par le superviseur de service. Préserver le conteneur, les volumes et les données de test.

Après engagement du démarrage, une interruption donne un reçu `interrupted` et un code de sortie 1. Ce résultat est prioritaire sur `failed`, `incomplete` et `passed`. Le reçu contient le diagnostic `interrupted` une seule fois et conserve `stop_unverified` si l’arrêt n’a pas pu être confirmé. Si le signal arrive pendant les vérifications préalables au démarrage, la commande libère le verrou et renvoie `{"status":"blocked","reason":"interrupted"}` avec le code 2, sans démarrer TEST ni publier de reçu.

Sous Linux, le contrôleur masque ces trois signaux avant d’écrire le journal et les deux formats dans le dossier de préparation. Le point d’engagement est le relevé des signaux en attente immédiatement après le renommage du dossier. Un signal déjà traité pendant le nettoyage ou en attente à ce point engage le résultat `interrupted`. Le contrôleur recalcule l’empreinte et remplace chaque rapport atomiquement avant d’annoncer le résultat. Les signaux reçus après ce point restent masqués jusqu’à la fin du processus CLI. Lors d’un appel en mémoire, le contrôleur vide les signaux en attente et rétablit le masque initial pendant le nettoyage.

Après l’installation puis après le redémarrage, attendre que le statut du bot confirme `configured`, `running` et `connected`. Chaque phase commence par un sondage immédiat et dispose d’une échéance fixe de 60 secondes. Après un statut incomplet, une réponse JSON invalide ou une erreur HTTP, attendre deux secondes au plus avant de sonder de nouveau. Le sommeil et le délai d’inactivité HTTP sont limités au temps restant. Le contrôleur exige un statut valide avant l’échéance et rapporte `test_bot_not_connected` à son expiration.

Le reçu porte le résultat `failed` avec `suite_invalid` si la suite contient une phase inconnue ou une identité dupliquée, et avec `suite_incomplete` si les deux phases s’achèvent sans rendre exactement les résultats attendus. Un résultat `passed` exige une version Kandev vérifiée, une preuve pour chaque scénario attendu et une liste d’erreurs vide.

## Disponibilité et installation

Au démarrage puis après le redémarrage, sonder `GET /ready`. La réponse JSON doit porter `service=kandev` et exactement la version cible configurée, avec ou sans le préfixe minuscule `v`. HTTP 503 correspond à `status=starting` et HTTP 200 à `status=ok`. Deux réponses 200 valides consécutives, espacées d’une seconde, précèdent une lecture authentifiée de `GET /api/plugins/kandev-plugin-telegram`. Cette lecture doit renvoyer HTTP 200 et un objet JSON avec l’identifiant du plugin. Le contrat établi au démarrage alimente `ready_contract.version` et `kandev_version` avec la version cible sans préfixe. La comparaison après redémarrage porte sur cette version normalisée. Le scénario R1 échoue si la version fournie par l’adaptateur diffère de celle observée par le contrôleur.

Un statut HTTP inattendu sur `/ready`, un JSON illisible ou des champs absents ou incompatibles donnent `ready_contract_unverified`. Les indisponibilités de transport et les échecs de lecture du plugin empêchent de confirmer la disponibilité dans le délai. À son expiration, le reçu porte `test_not_ready`. La sonde de vivacité `/health` continue à répondre pendant l’amorçage du SDK et ne sert pas de preuve de disponibilité.

Les trois clés sont optionnelles et acceptent uniquement des nombres entiers dans les bornes inclusives. Une configuration hors bornes donne `invalid_configuration`.

| Clé | Défaut (s) | Intervalle (s) | Portée |
| --- | ---: | --- | --- |
| `startup_timeout_seconds` | 120 | 10 à 300 | Chaque séquence de disponibilité, avec sommeil et lecture authentifiée. |
| `install_timeout_seconds` | 120 | 30 à 300 | Connexion, envoi multipart et réponse d’installation. |
| `http_timeout_seconds` | 8 | 2 à 30 | Autres échanges HTTP, dans la limite de l’échéance de leur phase. |

Chaque séquence de disponibilité et chaque installation HTTP dispose d’une échéance monotone fixe. La connexion, la lecture et les attentes utilisent au plus le temps restant. Le contrôleur borne aussi la réponse HTTP complète par cette échéance, y compris si le serveur transmet progressivement des octets. Une réponse arrivée à l’échéance ou après celle-ci est rejetée.

| Code | Observation |
| --- | --- |
| `test_http_unavailable` | Échec de connexion avant tout envoi. |
| `test_http_response_unavailable` | Échec du transport ou du protocole après connexion pour une lecture. |
| `install_rejected_starting` | Réponse d’installation HTTP 503 avec `status=starting`. |
| `package_version_conflict` | Réponse d’installation HTTP 409. Résultat `failed`, aucun scénario crédité. |
| `install_timeout` | Délai d’installation dépassé pendant l’envoi ou l’attente de la réponse. |
| `install_response_lost` | Réponse d’installation absente ou interrompue après le début de l’envoi. |
| `install_not_applied` | Après un envoi incertain, la version lue diffère de celle du paquet présenté. Résultat `failed`. |
| `install_identity_unverified` | Après un envoi incertain, la version lue correspond au paquet présenté. Résultat `incomplete`. |
| `plugin_manifest_or_handshake_unverified` | La réponse d’installation contient un avertissement, le plugin n’est pas actif ou son manifeste n’est pas conforme. |

Après `install_timeout` ou `install_response_lost`, effectuer une seule relecture authentifiée du plugin. La présence de l’ancienne version donne `install_not_applied` et `failed`. La version attendue donne `install_identity_unverified` et `incomplete`. L’API ne fournit pas d’empreinte des octets installés et la version visible ne suffit pas à identifier le paquet présenté. Une relecture impossible ou sans version exploitable donne `failed`. Aucun de ces parcours ne crédite de scénario ni ne déclenche un deuxième POST. Un échec de nettoyage ou de collecte reste bloquant, et l’interruption reste prioritaire.

Le SDK expose `requires_review` dans le contexte d’approbation d’un workspace. Le contrôleur n’observe pas ce champ. Le mainteneur établit et consigne la preuve de réapprobation lors des gestes A02 et B01 de la [matrice](../../docs/QA-MATRICE.md). Le contrôleur rejette les avertissements d’installation sans interpréter leur texte.

Les SHA de ce cycle partagent la même version du paquet. Après une installation qui laisse cette version sur TEST, un run sur un nouveau SHA rencontrera HTTP 409. Avant chaque nouveau SHA, le mainteneur prépare un état pré-installation compatible avec la lecture authentifiée du plugin et l’installation de la version cible. Il peut restaurer un instantané des volumes TEST ou effectuer une désinstallation administrée suivie de la préparation de la version de départ requise. Le mainteneur choisit et effectue cette opération.

## Preuves et décisions humaines

Le reçu JSON versionné inclut le SHA demandé, le SHA de base, l’image, la version Kandev établie sur TEST, le SDK, la version du plugin, l’empreinte du paquet, le label, les scénarios, les empreintes des preuves, le journal expurgé haché, les horodatages et l’empreinte mémoire échantillonnée. Le SHA-256 du JSON canonique sans les horodatages d’enveloppe ni le champ `receipt_sha256` est enregistré dans ce champ. Le Markdown reprend les mêmes résultats. L’empreinte établit l’intégrité du contenu. L’authenticité repose sur le canal de publication administré. Un canal externe peut ajouter à l’enveloppe une authentification HMAC avec une clé détenue côté hôte.

La version du schéma reste `1`. Les nouveaux champs s’ajoutent au contrat existant.

- `ready_contract` vaut `null` tant que la disponibilité initiale n’est pas établie. Ensuite, il contient `version` et `observed` (`starting_then_ok` si un 503 conforme a précédé la disponibilité, sinon `ok_first`).
- `install_attempts` compte les tentatives d’envoi engagées après connexion. Il vaut zéro ou un.
- `phase_reached` indique la dernière phase entrée parmi `start`, `ready`, `install`, `handshake`, `before_restart`, `restart`, `after_restart` et `stop`. La valeur `stop` consigne l’entrée dans le nettoyage. Le diagnostic `stop_unverified` signale un arrêt non confirmé.
- `failure_phase` contient la première phase en échec dans cette même liste fermée, ou `null` en l’absence d’échec. Un arrêt ou un nettoyage ultérieur peut faire évoluer `phase_reached` sans modifier `failure_phase`.

Dans sa projection B-8, le broker valide chaque entrée de `errors` contre la liste fermée `ERROR_CODES` de `controller.py`, puis les restitue dans `error_codes`. Un code inconnu provoque le refus du rapport. Le broker valide `phase_reached` et les valeurs non nulles de `failure_phase` contre `PHASES`. La projection utilise ces valeurs fermées et exclut le texte libre, les chemins et les secrets. Le mainteneur met à jour le broker séparément. Si la projection installée omet un champ, le résumé de QA indique cette limite.

Le journal ne conserve que des événements bornés du run et une fenêtre des journaux Docker expurgés avant leur persistance. Le filtre masque les valeurs locales déclarées, les jetons Bot API et les identifiants Telegram de test déclarés. Les réponses HTTP, la sortie brute de l’adaptateur, les informations de configuration et les commandes authentifiées restent dans la frontière du service. Les résumés publics omettent les identités réelles et les versions installées.

La réapprobation éventuelle des droits R3 et R-V2b-5, la résolution des interactions officielles et le parcours de réveil TG-V2c restent des actions humaines. Le verdict du contrôleur et le rapport de QA distinguent leurs preuves. Un run dont la configuration charge l’adaptateur réel et le bot déployé peut produire un reçu `REAL`. Les essais unitaires avec Docker et API factices sont `SIMULATED`. Les quatre réserves restent ouvertes jusqu’aux preuves RÉEL requises par la [matrice](../../docs/QA-MATRICE.md).
