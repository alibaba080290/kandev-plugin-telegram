# Plugin Telegram pour Kandev

Consultez les tâches Kandev depuis un chat Telegram privé. Le bot envoie aussi des alertes aux utilisateurs autorisés et permet de gérer leur mise en sourdine. La création, le passage en Done par Florent et les réponses aux demandes officielles se font dans Kandev.

## Construire, installer et démarrer

Le SDK Kandev est résolu via le checkout voisin `../kandev`, à la révision indiquée dans `.kandev-sdk-ref`. Dans le workspace administré, suivez la procédure d’extraction et les chemins du SDK et du cache en lecture seule. [Contrôles hors ligne](AGENTS.md#contrôles-hors-ligne)

Sur un environnement de compilation autorisé, `make verify-package-host` construit et vérifie l’archive de la plateforme courante. `make verify-package` vérifie l’archive multiplateforme. Une fois l’installation autorisée, importez le fichier produit `kandev-plugin-telegram-<version>.tar.gz` dans **Paramètres → Plugins** sur l’instance de test. Kandev démarre le binaire et le redémarre quand les paramètres du plugin sont enregistrés.

1. Créez un bot dédié avec `/newbot` dans Telegram via [BotFather](https://t.me/BotFather). Conservez le jeton dans le champ secret **Jeton du bot**.
2. Renseignez **Utilisateurs Telegram autorisés** avec les identifiants numériques séparés par des virgules. Une liste vide désactive les réponses et les envois.
3. Pour activer les liens, renseignez **URL Kandev** avec une adresse HTTP ou HTTPS accessible depuis le téléphone. Le bot peut fonctionner avec ce champ vide.
4. Si Kandev demande d’approuver les capacités du plugin, vérifiez l’autorisation en lecture pour les tâches et les interactions.
5. Dans le chat privé du bot, envoyez `/start`. Dans les réglages, vérifiez l’état **Connecté**, puis choisissez **Envoyer un message de test**.

Utilisez un seul poller par bot. Pour la recette, Florent prépare une instance Kandev et un bot de test distincts de la production. Vérifiez la compatibilité avec la version de Kandev installée sur cet environnement avant tout déploiement. [Recette de test](docs/SMOKE.md)

À la mise à niveau, les paramètres historiques `triage_agent_profile` et `start_agent` peuvent rester enregistrés. Le plugin les ignore. Kandev peut demander une nouvelle approbation des droits à l’installation du manifeste réduit.

## Commandes et boutons

| Commande | Effet |
| --- | --- |
| `/status` | Liste les tâches en cours et les demandes en attente. L’espace de travail, le workflow et la colonne apparaissent quand ils sont lisibles. Le message indique aussi les tâches en sourdine et les heures calmes actives. |
| `/task <mots>` | Cherche les titres contenant tous les mots. Affiche une fiche si la tâche est unique, ou jusqu’à dix résultats. |
| `/mute <mots>` | Met en sourdine les alertes d’une tâche lorsque son titre correspond seul. |
| `/unmute` | Liste les tâches en sourdine. Ajoutez des mots du titre pour rétablir les alertes correspondantes, ou `all` pour toutes. |
| `/aide`, `/help`, `/start` | Affiche l’aide. |

Une fiche présente le titre, l’espace, le workflow, la colonne, l’état, les dates exposées, la tâche parente et le nombre d’interactions en attente si le SDK autorise leur lecture. Les plans et feuilles de route sont consultables dans Kandev. Les dates suivent le **Fuseau des fiches et des heures calmes**. La valeur par défaut est `Europe/Amsterdam`. Pour une fiche, un fuseau invalide revient à UTC. Une configuration d’heures calmes active exige un fuseau valide.

Les fiches et alertes individuelles proposent **Ouvrir la tâche** si l’URL est configurée, **Actualiser** pour recevoir une nouvelle fiche dans le chat et **Muter** pour suspendre les alertes de cette tâche. Les alertes groupées proposent un lien par tâche lorsque l’URL est configurée. En cas de refus d’un lien par Telegram, le bot réessaie avec les boutons d’action, puis en texte seul si nécessaire.

Un ancien bouton Done reçoit un refus explicite. L’ancienne commande `/new` dirige vers Kandev pour la création. Le bot ignore les commandes des comptes hors liste et des chats de groupe. Les boutons absents du clavier d’origine ou invalides sont refusés avant tout accès aux tâches.

## Alertes et limites

- Le plugin relit les demandes d’autorisation et les questions en attente toutes les 15 secondes et après les événements Kandev pertinents. L’état persistant évite de répéter les alertes déjà traitées.
- Les réglages permettent d’alerter sur la fin d’une tâche, un échec au démarrage, l’entrée en revue ou un changement de colonne. Les alertes de revue et de colonne sont désactivées par défaut. Les alertes de tâche dépendent des événements livrés par Kandev.
- Les **Heures calmes** diffèrent les envois jusqu’à la fin du créneau indiqué, par exemple `22:00-07:00`. **Limiter les alertes à ces workflows** filtre les alertes par nom. Le filtre ne restreint pas `/status` et `/task`.
- Une rafale d’alertes est regroupée en un message. La file stocke jusqu’à 50 alertes de tâche. En cas de saturation, les alertes les plus anciennes sont écartées. Le bot respecte `retry_after` en cas de réponse Telegram 429 et conserve le suivi par destinataire.
- Le texte est envoyé sans mode de formatage et plafonné à 4096 unités UTF-16. Les messages raccourcis portent une mention explicite et gardent le lien final lorsqu’il tient dans la limite. Les données de bouton sont limitées à 64 octets.
- La position du poller est persistée avant le traitement de chaque mise à jour. Une commande interrompue en cours de traitement peut être perdue. Au redémarrage, la commande enregistrée en cours reçoit un avis si possible.

## Notifications des agents

Kandev expose `notify_user` aux agents dans les tâches Kanban et Office. Utilisez `message` pour le texte brut de 1 à 3500 caractères, `idempotency_key` comme clé stable de 1 à 128 caractères par événement et, facultativement, `recipient` pour cibler un utilisateur autorisé. Une clé commence par une lettre ou un chiffre et accepte ensuite aussi `.`, `_`, `:`, `/` et `-`. Kandev fournit la tâche et l’espace de travail depuis le contexte de l’appel. Le bot ajoute à la notification la ligne de tâche et son lien si disponible.

La clé est rattachée à l’espace, au destinataire et à `idempotency_key`. Réutiliser la clé renvoie le résultat enregistré sans réexpédier le message. Une réservation sans résultat peut correspondre à un envoi accepté. Pour un résultat `uncertain`, vérifiez la réception avant toute nouvelle tentative et gardez la même clé. Pendant l’attente imposée par Telegram, l’outil indique `retry_after_seconds` sans réserver la clé. Les actions de mise en sourdine concernent les alertes et laissent arriver ces notifications explicites.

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
