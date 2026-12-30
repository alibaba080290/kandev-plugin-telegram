# Plugin Telegram pour Kandev

Consultez les tâches Kandev depuis un chat Telegram privé. Le bot envoie aussi des alertes aux utilisateurs autorisés et permet de gérer leur mise en sourdine. La création, le passage en Done par le mainteneur et les réponses aux demandes officielles se font dans Kandev.

## Construire, installer et démarrer

Le SDK Kandev est résolu via le checkout voisin `../kandev`, à la révision indiquée dans `.kandev-sdk-ref`. Dans le workspace administré, suivez la procédure d’extraction et les chemins du SDK et du cache en lecture seule. [Contrôles hors ligne](AGENTS.md#contrôles-hors-ligne)

Sur un environnement de compilation autorisé, `make verify-package-host` construit et vérifie l’archive de la plateforme courante. `make verify-package` vérifie l’archive multiplateforme. Une fois l’installation autorisée, importez le fichier produit `kandev-plugin-telegram-<version>.tar.gz` dans **Paramètres → Plugins** sur l’instance de test. Kandev démarre le binaire et le redémarre quand les paramètres du plugin sont enregistrés.

1. Créez un bot dédié avec `/newbot` dans Telegram via [BotFather](https://t.me/BotFather). Conservez le jeton dans le champ secret **Jeton du bot**.
2. Renseignez **Utilisateurs Telegram autorisés** avec les identifiants numériques séparés par des virgules. Une liste vide désactive les réponses et les envois.
3. Pour activer les liens, renseignez **URL Kandev** avec une adresse HTTP ou HTTPS accessible depuis le téléphone. Le bot peut fonctionner avec ce champ vide.
4. Si Kandev demande d’approuver les capacités du plugin, vérifiez la lecture des tâches et des interactions ainsi que le droit `api_write: messages` utilisé pour le réveil facultatif à partir de la version 0.5.0.
5. Dans le chat privé du bot, envoyez `/start`. Dans les réglages, vérifiez l’état **Connecté**, puis choisissez **Envoyer un message de test**.

Utilisez un seul poller par bot. Pour la recette, le mainteneur prépare une instance Kandev et un bot de test distincts de la production. Vérifiez la compatibilité avec la version de Kandev installée sur cet environnement avant tout déploiement. [Recette de test](docs/SMOKE.md)

À la mise à niveau, les paramètres historiques `triage_agent_profile` et `start_agent` peuvent rester enregistrés. Le plugin les ignore. Kandev peut demander au mainteneur de réapprouver les droits après la mise à niveau.

## Commandes et boutons

| Commande | Effet |
| --- | --- |
| `/projet` (alias `/project`) | Présente en lecture seule les tâches par espace, workflow et colonne, les tâches pilotes repérées, les demandes humaines et les avis consultatifs en attente. Les boutons ouvrent Kandev si son URL est configurée. |
| `/status` | Liste les tâches en cours et les demandes en attente. L’espace de travail, le workflow et la colonne apparaissent quand ils sont lisibles. Le message indique aussi les tâches en sourdine et les heures calmes actives. |
| `/task <mots>` | Cherche les titres contenant tous les mots. Affiche une fiche si la tâche est unique, ou jusqu’à dix résultats. |
| `/mute <mots>` | Met en sourdine les alertes d’une tâche lorsque son titre correspond seul. |
| `/unmute` | Liste les tâches en sourdine. Ajoutez des mots du titre pour rétablir les alertes correspondantes, ou `all` pour toutes. |
| `/aide`, `/help`, `/start` | Affiche les commandes actives, les alertes d’intervention et le parcours de réveil manuel. |

Une fiche présente le titre, l’espace, le workflow, la colonne, l’état, les dates exposées, la tâche parente et le nombre d’interactions en attente si le SDK autorise leur lecture. Les plans et feuilles de route sont consultables dans Kandev. Les dates suivent le **Fuseau des fiches et des heures calmes**. La valeur par défaut est `Europe/Amsterdam`. Pour une fiche, un fuseau invalide revient à UTC. Une configuration d’heures calmes active exige un fuseau valide.

Les fiches et alertes individuelles proposent **Ouvrir la tâche** si l’URL est configurée, **Actualiser** pour recevoir une nouvelle fiche dans le chat et **Muter** pour suspendre les alertes de cette tâche. Les alertes groupées proposent un lien par tâche lorsque l’URL est configurée. En cas de refus d’un lien par Telegram, le bot réessaie avec les boutons d’action, puis en texte seul si nécessaire.

Un ancien bouton Done reçoit un refus explicite. L’ancienne commande `/new` dirige vers Kandev pour la création. Le bot ignore les commandes des comptes hors liste et des chats de groupe. Les boutons absents du clavier d’origine ou invalides sont refusés avant tout accès aux tâches.

## Réveil manuel du chef de projet

1. Envoyez `/projet` ou recherchez la tâche avec `/task <mots>`. Ouvrez le lien de la tâche s’il est disponible.
2. Dans Kandev, ouvrez la tâche pilote ou la tâche concernée. Écrivez un message dans sa session ou relancez-la si nécessaire.
3. Traitez les questions, les approbations et les autorisations officielles dans Kandev.

Telegram consulte les tâches et les interactions en lecture seule. La commande `/projet` indique si une source est indisponible ou si un décompte est partiel.

## Alertes et limites

- Le plugin relit les demandes d’autorisation et les questions en attente toutes les 15 secondes et après les événements Kandev pertinents. L’état persistant évite de répéter les alertes déjà traitées.
- Les réglages permettent d’alerter sur la fin d’une tâche, un échec au démarrage, l’entrée en revue ou un changement de colonne. Les alertes de revue et de colonne sont désactivées par défaut. Les alertes de tâche dépendent des événements livrés par Kandev.
- `alert_human_steps` est actif par défaut. Une entrée dans une colonne d’intervention déclenche une alerte avec la colonne, l’action attendue et le lien de la tâche si l’URL Kandev est configurée. Le réglage est indépendant de `alert_column_moves`.
- `human_steps` contient des noms de colonnes séparés par des virgules. La liste par défaut est « Validation humaine, Validation de fusion, Validation produit, Bloqué ». Une liste vide rétablit ces noms. La comparaison ignore la casse et les espaces et conserve les accents. En cas de renommage, reportez le nouveau nom dans ce réglage. Une entrée en Bloqué alerte aussi lorsqu’un incident d’infrastructure exige une intervention.
- Une première observation sans colonne précédente connue et les événements qui laissent la tâche dans la même colonne restent silencieux. Une sortie suivie d’une nouvelle entrée déclenche une nouvelle alerte. Le suivi conserve les 500 dernières tâches observées.
- Une alerte d’intervention remplace l’alerte de mouvement et peut remplacer une alerte de revue encore en file et réglée pour aucun destinataire. Une alerte de revue déjà envoyée, ou dont l’envoi a commencé avant l’événement de colonne, peut précéder l’alerte d’intervention.
- La carte de réglages affiche **Alertes actives**. Pour le parcours d’intervention prévu, vérifiez que les demandes officielles, les revues et les interventions humaines figurent dans la liste et que les changements de colonne en sont absents. Répondez aux permissions et questions officielles dans Kandev. [Recette des alertes d’intervention](docs/SMOKE.md#alertes-dintervention-tg-alert-human)
- Les **Heures calmes** diffèrent les envois jusqu’à la fin du créneau indiqué, par exemple `22:00-07:00`. **Limiter les alertes à ces workflows** filtre les alertes par nom. Le filtre concerne les alertes. `/projet`, `/status` et `/task` restent globaux.
- Une rafale d’alertes est regroupée en un message. La file stocke jusqu’à 50 alertes de tâche. En cas de saturation, les alertes les plus anciennes sont écartées. Le bot respecte `retry_after` en cas de réponse Telegram 429 et conserve le suivi par destinataire.
- Le texte est envoyé sans mode de formatage et plafonné à 4096 unités UTF-16. Les messages raccourcis portent une mention explicite et gardent le lien final lorsqu’il tient dans la limite. Les données de bouton sont limitées à 64 octets.
- La position du poller est persistée avant le traitement de chaque mise à jour. Une commande interrompue en cours de traitement peut être perdue. Au redémarrage, la commande enregistrée en cours reçoit un avis si possible.

## Notifications des agents

Kandev expose `notify_user` aux agents dans les tâches Kanban et Office. Utilisez `message` pour le texte brut de 1 à 3500 caractères, `idempotency_key` comme clé stable de 1 à 128 caractères par événement et, facultativement, `recipient` pour cibler un utilisateur autorisé. Une clé commence par une lettre ou un chiffre et accepte ensuite aussi `.`, `_`, `:`, `/` et `-`. Kandev fournit la tâche et l’espace de travail depuis le contexte de l’appel. Le bot ajoute à la notification la ligne de tâche et son lien si disponible.

La clé est rattachée à l’espace, au destinataire et à `idempotency_key`. Réutiliser la clé renvoie le résultat enregistré sans réexpédier le message. Une réservation sans résultat peut correspondre à un envoi accepté. Pour un résultat `uncertain`, vérifiez la réception avant toute nouvelle tentative et gardez la même clé. Pendant l’attente imposée par Telegram, l’outil indique `retry_after_seconds` sans réserver la clé. Les actions de mise en sourdine concernent les alertes et laissent arriver ces notifications explicites.

L’autorisation locale de publication attendue par Dev Tools n’est pas observable depuis le SDK du plugin. Lorsque l’appel `github_publish` retourne `approval_state=pending`, l’agent du workflow de publication utilise `notify_user` avec le motif, l’action attendue et la clé stable `publication-approval:<identifiant de demande>`. Par exemple, `publication-approval:demande-exemple`. Gardez la même clé pour la même demande.

## Avis consultatifs sur le projet

Dans une tâche Kanban ou Office, l’agent peut demander un avis en chat Telegram privé. Chaque demande précise son caractère consultatif. Les décisions officielles, approbations, autorisations et fusions restent dans Kandev.

| Outil | Utilisation |
| --- | --- |
| `request_project_feedback` | Fournissez `question`, une `idempotency_key` stable, et 2 à 6 `options` distinctes et/ou `allow_free_text: true`. La question accepte jusqu’à 1000 caractères et chaque option jusqu’à 40. Omettez `recipient` pour contacter tous les utilisateurs autorisés. `expires_in_hours` va de 1 à 168 et vaut 72 par défaut. Utilisez `wake_on_answer: true` pour demander un réveil à la première réponse. Conservez le `request_id` retourné. |
| `read_project_feedback` | Utilisez `request_id` dans la tâche et l’espace d’origine. La lecture retourne immédiatement l’état `pending`, `answered`, `expired`, `acknowledged` ou `failed`. Le résultat identifie explicitement la réponse comme un contenu utilisateur non fiable. Le texte est délimité et fourni en clair. |
| `ack_project_feedback` | Utilisez le même `request_id` après lecture de l’avis pour confirmer sa prise en compte au répondant. L’état devient `acknowledged` et le résultat indique séparément la livraison de l’accusé. Un appel répété ne renvoie pas d’accusé. |

Le destinataire peut choisir un bouton ou, si le texte libre est autorisé, répondre au message ou envoyer par exemple `ABCD23 Votre avis`. Le code est insensible à la casse. Le premier avis valide est conservé, y compris si plusieurs personnes ont été contactées. Le bot retire les caractères de contrôle et de formatage invisibles du texte, conserve les nouvelles lignes et tabulations et tronque à 2000 points de code. Il ne journalise ni la question, ni les options, ni la réponse.

La clé d’idempotence lie l’espace de travail, la tâche, le destinataire et la clé fournie par l’agent. La même demande renvoie le résultat enregistré, tandis qu’un changement de paramètres avec la même clé est rejeté. Une livraison ou un accusé incertain peut déjà avoir été reçu. Vérifiez le chat avant toute nouvelle demande et conservez la même clé pour consulter le résultat. Si seul le code a pu être conservé après une livraison incertaine, le code permet encore une réponse libre quand cette option est activée.

Les demandes restent disponibles après un redémarrage. Le plugin accepte jusqu’à 5 demandes ouvertes par tâche, 20 par espace et 100 demandes au total. Il conserve les réponses et les demandes closes pendant 7 jours après la réponse, l’acquittement, l’expiration ou l’échec. La purge se fait par lots de 20 au plus lors des appels et des réponses valides. À saturation, la plus ancienne demande close ou déjà répondue peut être purgée pour libérer une place. La purge retire aussi la réservation d’idempotence. Une clé réutilisée après purge crée une nouvelle demande.

Telegram peut livrer le texte seul s’il refuse les boutons. Dans ce cas, le destinataire peut répondre par texte quand cette option est activée. Si le poller s’arrête après avoir enregistré sa position et avant d’enregistrer l’avis, le destinataire peut répondre de nouveau. La règle du premier avis s’applique si la réponse a déjà été sauvegardée.

### Réveil facultatif de la session demandeuse

Le mainteneur peut activer **Autoriser le réveil de l’agent après un avis consultatif** (`feedback_wake`) dans les réglages Telegram. L’agent choisit ensuite `wake_on_answer: true` pour chaque avis concerné. Les deux options valent `false` par défaut. Les avis plus anciens restent accessibles par relecture manuelle.

À la première réponse valide, le plugin vérifie que la tâche d’origine est active dans le même espace. Il adresse à la seule session demandeuse un message fixe contenant le `request_id` et l’invitation à appeler `read_project_feedback`. Le rappel ne contient aucune donnée du répondant. L’avis reste non fiable et ne vaut jamais autorisation de fusion, de publication ou de déploiement.

Le plugin effectue au plus un envoi par avis, même après redémarrage. Si Kandev met le rappel en file d’attente, il le livre au prochain tour de la session en cours. Si l’envoi échoue ou reste incertain, l’agent peut relire l’avis manuellement. [Contrat du SDK](docs/AUDIT-P0.md#données-de-tâche-et-réveil) · [Recette TG-REPRISE](docs/SMOKE.md#réveil-tg-reprise)

## Dépannage

| Symptôme | Vérification |
| --- | --- |
| Le bot ne répond pas | Envoyez `/start` en privé, vérifiez la liste des utilisateurs autorisés et la dernière mise à jour dans la carte de réglages. |
| Un lien ne s’ouvre pas | Configurez une URL accessible depuis le téléphone. Les adresses de boucle locale peuvent être refusées par Telegram. |
| La carte indique 401 ou 409 | Pour 401, vérifiez le jeton dans les réglages. Pour 409, vérifiez qu’un seul poller utilise ce bot. |
| Une tâche ne déclenche plus d’alerte | Vérifiez `/unmute`, les heures calmes et le filtre des workflows. |
| Le menu montre des commandes anciennes | Rouvrez le chat ou redémarrez l’application Telegram pour actualiser son menu. |

Les contrôles incluent le formatage, `vet`, les tests Go, `npm run test:ui`, le vérificateur de paquet et la cohérence de la version. Les tests Go qui ouvrent une socket locale passent par le contrôleur Go Backend si le bac à sable empêche cette ouverture. [Règles de travail](AGENTS.md) · [Feuille de route](ROADMAP.md) · [Audit du SDK](docs/AUDIT-P0.md)

Licence [MIT](LICENSE).
