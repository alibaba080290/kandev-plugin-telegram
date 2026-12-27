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
5. Démarrer TEST, attendre sa disponibilité et installer par envoi multipart du paquet local. Vérifier l’acceptation, l’état de chargement, le manifeste de lecture et le statut du plugin. Les chemins HTTP natifs proviennent du contrat du SDK épinglé. Leur compatibilité avec TEST est à vérifier au premier run réel. En cas de conflit de version, refuser le run et conserver l’installation en place jusqu’à ce que le mainteneur prépare un chemin autorisé pour le SHA demandé.
6. Exécuter les scénarios avant et après `docker restart`, en gardant les mêmes volumes. Les scénarios déclaratifs précisent les observations que le contrôleur exige de l’adaptateur de test. L’adaptateur est installé par le mainteneur uniquement quand les contrats HTTP et le client utilisateur de test sont admis. Une observation manquante produit un résultat incomplet ou un échec.
7. Échantillonner la mémoire avec `docker stats --no-stream` pendant les scénarios. Consigner le maximum observé en octets, la méthode et le nombre d’échantillons. Ce maximum dépend de la cadence et de la disponibilité de Docker. La première mesure RÉEL reste à relever.
8. Arrêter TEST et vérifier que Docker confirme l’arrêt. SIGTERM, SIGINT et SIGHUP interrompent immédiatement le sondage ou le scénario en cours. Les résultats déjà enregistrés sont conservés et aucun scénario suivant ne démarre. Le nettoyage mène à terme l’arrêt, la collecte des journaux, leur expurgation et la publication du reçu. Tout signal reçu pendant ce nettoyage est enregistré sans interrompre ces opérations. SIGKILL exige une vérification d’arrêt par le superviseur de service. Préserver le conteneur, les volumes et les données de test.

Après engagement du démarrage, une interruption donne un reçu `interrupted` et un code de sortie 1. Ce résultat est prioritaire sur `failed`, `incomplete` et `passed`. Le reçu contient le diagnostic `interrupted` une seule fois et conserve `stop_unverified` si l’arrêt n’a pas pu être confirmé. Si le signal arrive pendant les vérifications préalables au démarrage, la commande libère le verrou et renvoie `{"status":"blocked","reason":"interrupted"}` avec le code 2, sans démarrer TEST ni publier de reçu.

Sous Linux, le contrôleur masque ces trois signaux avant d’écrire le journal et les deux formats dans le dossier de préparation. Le point d’engagement est le relevé des signaux en attente immédiatement après le renommage du dossier. Un signal déjà traité pendant le nettoyage ou en attente à ce point engage le résultat `interrupted`. Le contrôleur recalcule l’empreinte et remplace chaque rapport atomiquement avant d’annoncer le résultat. Les signaux reçus après ce point restent masqués jusqu’à la fin du processus CLI. Lors d’un appel en mémoire, le contrôleur vide les signaux en attente et rétablit le masque initial pendant le nettoyage.

Après l’installation puis après le redémarrage, attendre que le statut du bot confirme `configured`, `running` et `connected`. Chaque phase commence par un sondage immédiat et dispose d’une échéance fixe de 60 secondes. Après un statut incomplet, une réponse JSON invalide ou une erreur HTTP, attendre deux secondes au plus avant de sonder de nouveau. Le sommeil et le délai d’inactivité HTTP sont limités au temps restant. Le contrôleur exige un statut valide avant l’échéance et rapporte `test_bot_not_connected` à son expiration.

Le reçu porte le résultat `failed` avec `suite_invalid` si la suite contient une phase inconnue ou une identité dupliquée, et avec `suite_incomplete` si les deux phases s’achèvent sans rendre exactement les résultats attendus.

## Preuves et décisions humaines

Le reçu JSON versionné inclut le SHA demandé, le SHA de base, l’image, la version Kandev établie sur TEST, le SDK, la version du plugin, l’empreinte du paquet, le label, les scénarios, les empreintes des preuves, le journal expurgé haché, les horodatages et l’empreinte mémoire échantillonnée. Le SHA-256 du JSON canonique sans les horodatages d’enveloppe ni le champ `receipt_sha256` est enregistré dans ce champ. Le Markdown reprend les mêmes résultats. L’empreinte établit l’intégrité du contenu. L’authenticité repose sur le canal de publication administré. Un canal externe peut ajouter à l’enveloppe une authentification HMAC avec une clé détenue côté hôte.

Le journal ne conserve que des événements bornés du run et une fenêtre des journaux Docker expurgés avant leur persistance. Le filtre masque les valeurs locales déclarées, les jetons Bot API et les identifiants Telegram de test déclarés. Les réponses HTTP, la sortie brute de l’adaptateur, les informations de configuration et les commandes authentifiées restent dans la frontière du service. Les résumés publics omettent les identités réelles et les versions installées.

La réapprobation éventuelle des droits R3 et R-V2b-5, la résolution des interactions officielles et le parcours de réveil TG-V2c restent des actions humaines. Le verdict du contrôleur et le rapport de QA distinguent leurs preuves. Un run dont la configuration charge l’adaptateur réel et le bot déployé peut produire un reçu `REAL`. Les essais unitaires avec Docker et API factices sont `SIMULATED`. Les quatre réserves restent ouvertes jusqu’aux preuves RÉEL requises par la [matrice](../../docs/QA-MATRICE.md).
