# Feuille de route du fork Telegram

Le mainteneur a autorisé TG-P0, TG-V2a, TG-V2b et TG-V2c dans cet ordre. Un seul lot est actif à la fois. Chaque lot passe par la revue indépendante et la validation humaine avant son intégration. TG-V3a est retiré.

Tous les lots utilisent les [contrôles hors ligne](AGENTS.md#contrôles-hors-ligne), la comparaison des résultats à la base et les scans Gitleaks fichiers, Gitleaks historique et Semgrep via Kandev Dev Tools. La recette TG-V2 exige un bot Telegram distinct et une instance Kandev de test. L'inscription du fork à la liste autorisée de Dev Tools est requise pour les opérations GitHub du workflow de publication. Elle est distincte des contrôles locaux de développement.

## TG-P0 · Cadrage documentaire

- **État** — Intégré par la PR #1 dans `5e22b55`.
- **Objectif** — Établir les règles de travail, la feuille de route et l'inventaire du SDK épinglé à partir du fork v0.1.6.
- **Dépendances** — Checkout exact du SDK et cache Go administrés. Le contrôleur Go Backend fournit un reçu pour les tests qui utilisent des sockets de boucle locale.
- **Critères d'acceptation** — [AGENTS.md](AGENTS.md), cette feuille de route et [docs/AUDIT-P0.md](docs/AUDIT-P0.md) sont en français. L'audit cite les sources, identifie les API disponibles et précise les points non vérifiés. Le diff est documentaire et les trois documents sont exempts de données réelles.
- **Contrôles** — Vérifier liens, citations, périmètre et absence de données réelles. Comparer les contrôles du commit final à la base, dont les 210 identités de tests Go et les 11 tests UI. Appliquer les scans communs.

## TG-V2a · Consultation des tâches en français

- **État** — Accepté en utilisation courante (0.4.0) par le mainteneur le 2026-12-29. Intégré par la PR #2 dans `fb96b0c`.
- **Objectif** — Consulter les tâches et gérer les notifications depuis Telegram.
- **Dépendances** — TG-P0 intégré. Préparer le bot et le Kandev de test avant la recette.
- **Critères d'acceptation** — Supprimer le bouton Done et la commande `/new`. Refuser les anciens callbacks `d:`. Retirer `api_write: [tasks]` du manifeste. Enrichir `/status` et `/task` en français. Présenter les actions Ouvrir, Actualiser et Muter. Réserver commandes et callbacks aux chats privés et aux utilisateurs autorisés. Le mainteneur reste responsable du passage en Done.
- **Contrôles** — Appliquer les contrôles communs. Tester les anciens boutons, les expéditeurs ou chats hors périmètre, la consultation et les trois actions. Adapter et exécuter le [scénario SMOKE](docs/SMOKE.md) sur le bot et le Kandev de test.

## TG-V2b · Retours consultatifs sur le projet

- **État** — Accepté en utilisation courante (0.4.0) par le mainteneur le 2026-12-29. Intégré par la PR #3 dans `79e2760`.
- **Objectif** — Permettre à un agent de recueillir et de prendre en compte un retour projet transmis par Telegram.
- **Dépendances** — Le mainteneur a autorisé le démarrage après l’intégration de TG-V2a, avec recette différée. La recette TG-V2b utilise aussi un bot et un Kandev de test. Voir les [réserves](#réserves) pour les décisions du mainteneur.
- **Critères d'acceptation** — `request_project_feedback`, `read_project_feedback` et `ack_project_feedback` servent uniquement à des échanges consultatifs. Les retours et leur état persistent après redémarrage. Les boutons transportent des callbacks opaques de 64 octets au maximum. Une réponse libre s'associe à la demande par code ou par réponse au message d'origine. Les décisions officielles et les autorisations restent dans Kandev.
- **Contrôles** — Appliquer les contrôles communs. Tester la reprise après redémarrage, la limite en octets, les deux modes de réponse, les réponses non associables et les répétitions. Vérifier le parcours consultatif sur le bot et le Kandev de test avec le [scénario SMOKE TG-V2b](docs/SMOKE.md#parcours-consultatif-tg-v2b).

## TG-V2c · Supervision et réveil

- **État** — Accepté en utilisation courante (0.4.0) par le mainteneur le 2026-12-29. Intégré par la PR #5 dans `7eccda4`.
- **Objectif** — Donner un point d'entrée de supervision du projet et une procédure de réveil.
- **Dépendances** — TG-V2b intégré. Tout réveil natif dépend d'un contrat établi par l'[audit SDK](docs/AUDIT-P0.md#données-de-tâche-et-réveil), d'une capacité autorisée et d'une vérification sur le Kandev de test.
- **Critères d'acceptation** — `/projet` présente les informations disponibles sur le projet, et `/aide` décrit les commandes actives et le parcours de réveil. Utiliser un réveil manuel tant que les conditions du réveil natif restent à établir.
- **Contrôles** — Appliquer les contrôles communs. Tester les deux commandes, les données indisponibles et le parcours de réveil retenu dans un SMOKE sur le bot et le Kandev de test.

## Vérifications observées en utilisation courante (0.4.0)

| Périmètre | Vérification observée |
| --- | --- |
| Outils MCP | Les outils de notification et de retour consultatif ont été utilisés. |
| Notifications et idempotence | La notification a été reçue. Le même appel `notify_user` avec la même clé a signalé un doublon sans nouvel envoi. |
| Commandes de consultation et liens | Les commandes de consultation ont répondu et les liens vers Kandev ont permis d'ouvrir les éléments concernés. |
| Avis consultatifs | Les réponses par boutons et par texte libre ont été reçues. |
| Relecture et acquittement | L'avis a pu être relu. La répétition de l'acquittement a conservé le même état. |
| Réveil manuel | L'agent demandeur a été réveillé manuellement après la réponse. |

## Réserves

Le mainteneur a arrêté cette classification le 2026-12-29.

- **Réserves levées par le mainteneur** — R1 (compatibilité entre le Kandev cible et le SDK épinglé observée en réel), TG-V2B-QA-R01 et TG-V2C-QA-R01.
- **Risques résiduels acceptés**
  - **R2** — L'isolation des anciennes clés d'état reste à démontrer en réel. Les clés sont inertes depuis le retrait du droit d'écriture sur les tâches.
  - **R1-b** — Outillage de recette uniquement.
  - **D-8** — La présence du clavier d'origine dans les callbacks reste partiellement vérifiée. Les boutons d'avis ont fonctionné. Il reste à tester explicitement Actualiser et Muter sur une alerte.
  - **OBS-5** — Libellé ambigu des doublons.
- **Reste à vérifier en usage** — La part non observée de TG-V2A-QA-R01 (V-USAGE) couvre le refus de `/new`, le silence en groupe et hors liste, les boutons Actualiser et Muter sur une alerte et l'absence de répétition après redémarrage.

## TG-QA · Automatisation de la recette

- **État** — Intégré par la PR #6 dans `7cf7dbd`. Banc SIMULÉ disponible. Les travaux de recette RÉELLE sont suspendus.
- **Objectif** — Créer un banc simulé et un contrôleur administré sur une instance Kandev de test existante. Identifier chaque rapport comme SIMULÉ ou RÉEL selon l’environnement effectivement utilisé.
- **Dépendances** — TG-V2c intégré, SDK épinglé, instance TEST existante et bot dédié. Le mainteneur installe et admet le [contrôleur](tools/qa-controller/INSTALL.md).
- **Critères d’acceptation** — Couvrir les scénarios automatisables de la [matrice](docs/QA-MATRICE.md), vérifier le contrôleur avec Docker factice et produire les rapports Markdown et JSON sur le SHA testé.
- **Contrôles** — La CI exécute `make test`, qui inclut `test-qa-controller` et `test-qa-report`.

## TG-RECETTE · Première recette Telegram RÉELLE

- **État** — Premier palier intégré dans `main` par la PR #7 (`0bed14e`), avec l’outillage et la [procédure de recette via Dev Tools](AGENTS.md#recette-réel-avec-dev-tools-07).
- **Suite des travaux** — La poursuite de la recette automatisée, dont la production des premiers reçus `REAL` et TG-RECETTE-AUTO, est suspendue. Les travaux sont conservés et reprendront sur décision du mainteneur.
- **Objectif** — Produire les premiers reçus `REAL` sur le SHA relu via les opérations de recette de Kandev Dev Tools 0.7. Le mainteneur effectue les gestes utilisateur prévus par la [matrice](docs/QA-MATRICE.md), et le pilote consigne leurs résultats.
- **Dépendances** — TG-QA intégré, contrôleur admis, instance TEST isolée et bot dédié.
- **Réserves** — Voir la [classification du mainteneur](#réserves).

## TG-RECETTE-AUTO

- **État** — Suspendu, travaux conservés, reprise sur décision du mainteneur.

## TG-R1B

- **État** — Suspendu, travaux conservés, reprise sur décision du mainteneur.

## TG-REPRISE · Reprise après un avis consultatif

- **État** — En cours pour la version 0.5.0. Le mainteneur a autorisé le droit `api_write: messages` pour ce périmètre après l’intégration de la mise à jour documentaire 0.4.0.
- **Objectif** — Réveiller automatiquement l'agent demandeur après une réponse Telegram à un avis consultatif.
- **Moyen** — Utiliser exclusivement le SDK natif et le droit `api_write: messages` pour envoyer un message fixe, sans le texte de l'utilisateur, à la seule session à l'origine de l'avis.
- **Conditions** — Activation volontaire, désactivée par défaut. Un seul réveil par avis, y compris après redémarrage. Exclure les tâches terminées ou archivées. Garder les tâches en lecture seule. Une réponse consultative n'autorise jamais une fusion, une publication ni un déploiement. Toute nouvelle capacité exige l'accord explicite du mainteneur.
- **Contrôle** — Vérifier la CI `base-floor` sur le SHA de la PR et exécuter la [recette TG-REPRISE](docs/SMOKE.md#réveil-tg-reprise) sur Kandev TEST avant la production.

## TG-REL-2

- **REL-2** — Clos par TG-REL-2. Le [vérificateur de version](scripts/verify-release-version.sh) applique la même règle au manifeste source et au manifeste archivé. Il accepte la version avec des guillemets doubles, des guillemets simples ou sans guillemets. La version reste 0.5.0.

## TG-ALERT-HUMAN · Alertes des interventions humaines

- **État** — Lot K09 en cours pour la version 0.6.0.
- **Objectif** — Alerter sur l’entrée en Validation humaine, Validation de fusion, Validation produit ou Bloqué, avec l’action attendue et le lien Kandev. Les demandes officielles en attente continuent à utiliser le signal des interactions. Les colonnes d’agent et les attentes ordinaires sont silencieuses pour les alertes d’intervention.
- **Périmètre** — Utiliser les événements et les lectures du SDK déjà autorisés, la file durable et les boutons de consultation existants. La carte de réglages affiche les alertes actives.
- **Limites** — Le SDK ne donne pas accès à l’autorisation locale de publication. L’agent de publication signale l’attente via `notify_user`. Renommer une colonne exige de mettre à jour `human_steps`. Une entrée dans Bloqué alerte également pour un incident d’infrastructure. Un message de revue déjà envoyé peut précéder un message d’intervention.
- **Contrôles** — Comparer les tests et reçus Go au commit de référence, puis vérifier les cas positifs et négatifs avec le mainteneur sur un bot et une instance TEST dédiés. [Recette des alertes d’intervention](docs/SMOKE.md#alertes-dintervention-tg-alert-human)

## Phases ultérieures

### TG-V3b · Fichiers et rapports, autorisation distincte

- **Objectif** — Envoyer via Telegram des rapports, des fichiers, des captures d'écran et des preuves de tests.
- **Dépendances** — TG-V2 validée, recettes TG-V2a et TG-V2b comprises, et autorisation distincte du lot.
- **Cadrage** — Préciser la file d'envoi, les formats, les limites et les règles de reprise.

### TG-V3a

Retiré par décision du mainteneur (2026-12-23), aucune dépendance de reconnaissance vocale.

## Backlog priorisé

### P1

- **V-USAGE** — Vérifier en usage le refus de `/new`, le silence en groupe et hors liste, les boutons Actualiser et Muter sur une alerte et l'absence de répétition après redémarrage.

### P2

- **R-V2b-4** — Limiter aux PR l'annulation des exécutions concurrentes de CI. Traité dans TG-V2c.
- **R-V2b-1** — Une réponse peut être perdue en cas d'arrêt brutal après la persistance de l'offset du poller.
- **OBS-3** — Une interruption entre deux réservations peut laisser une demande en attente d'un envoi.
- **OBS-5** — Un appel répété à `notify_user` affiche `detail: "Sent."` avec `duplicate: true`. Clarifier le libellé, par exemple `Already sent.`, en conservant la sémantique actuelle.
- **B-4** — Dev Tools ne met pas à jour le corps d'une PR existante avec `github_publish`.
- **B-6** — Réconcilier `github_publish` après un push lorsque la lecture de l’état distant reflète le changement avec retard.
- **B-7** — Étendre `tools/qa-report` aux reçus `REAL` sur décision du mainteneur.
- **B-1** — Dev Tools reçoit une réponse HTTP 400 à la consultation des alertes Dependabot.
- **CONF-02** — Examiner l’ajout de `make check-privacy` à la CI.

### P3

- **R2-RES** — L'isolation des anciennes clés d'état reste à démontrer en réel. Le mainteneur accepte ce risque résiduel depuis le retrait du droit d'écriture sur les tâches.
- **REC-SIM** — Cas couverts uniquement par le banc simulé : rafale, troncature, expiration réelle, repli du lien, décompte partiel et URL absente.
- **REL-1** — Reporté par le mainteneur le 2026-12-29. Aucune étiquette ni release `v0.4.0` pour le moment. La publication via [`release.yml`](.github/workflows/release.yml) reste soumise à sa décision.
- **OBS-1** — Au-delà de 100 entrées, une demande terminée peut être évincée avant sept jours.
- **OBS-2** — Le verrou reste détenu pendant l'envoi Telegram, jusqu'à 20 secondes.
- **OBS-4** — Après `receipt_not_saved`, la réponse doit utiliser le code.
- **OBS-6** — Les lignes `telegram: request_id=…` du plugin n’apparaissent pas dans `docker logs` du conteneur. L’état du réveil est observable uniquement en lisant la base.
- **R-V2b-2** — Réutiliser une clé d'idempotence après la purge crée une nouvelle demande.
- **B-3** — Le dépôt reste hors du périmètre du contrôleur QA web.
- **NIT-1** — Deux libellés sont intervertis dans le tableau CI du rapport TG-V2b.
- **CONF-01** — Examiner la configuration de l’identité d’auteur des commits Dev Tools.
