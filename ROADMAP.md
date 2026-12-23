# Feuille de route du fork Telegram

Florent a autorisé TG-P0, TG-V2a, TG-V2b et TG-V2c dans cet ordre. Un seul lot est actif à la fois. Chaque lot passe par la revue indépendante et la validation humaine avant son intégration.

Tous les lots utilisent les [contrôles hors ligne](AGENTS.md#contrôles-hors-ligne), la comparaison des résultats à la base et les scans Gitleaks fichiers, Gitleaks historique et Semgrep via Kandev Dev Tools. La recette TG-V2 exige un bot Telegram distinct et une instance Kandev de test. L'inscription du fork à la liste autorisée de Dev Tools est requise pour les opérations GitHub du workflow de publication. Elle est distincte des contrôles locaux de développement.

## TG-P0 · Cadrage documentaire

- **État** — Intégré par la PR #1 dans `5e22b55`.
- **Objectif** — Établir les règles de travail, la feuille de route et l'inventaire du SDK épinglé à partir du fork v0.1.6.
- **Dépendances** — Checkout exact du SDK et cache Go administrés. Le contrôleur Go Backend fournit un reçu pour les tests qui utilisent des sockets de boucle locale.
- **Critères d'acceptation** — [AGENTS.md](AGENTS.md), cette feuille de route et [docs/AUDIT-P0.md](docs/AUDIT-P0.md) sont en français. L'audit cite les sources, identifie les API disponibles et précise les points non vérifiés. Le diff est documentaire et les trois documents sont exempts de données réelles.
- **Contrôles** — Vérifier liens, citations, périmètre et absence de données réelles. Comparer les contrôles du commit final à la base, dont les 210 identités de tests Go et les 11 tests UI. Appliquer les scans communs.

## TG-V2a · Consultation des tâches en français

- **État** — Intégré par la PR #2 dans `fb96b0c`, recette à faire.
- **Objectif** — Consulter les tâches et gérer les notifications depuis Telegram.
- **Dépendances** — TG-P0 intégré. Préparer le bot et le Kandev de test avant la recette.
- **Critères d'acceptation** — Supprimer le bouton Done et la commande `/new`. Refuser les anciens callbacks `d:`. Retirer `api_write: [tasks]` du manifeste. Enrichir `/status` et `/task` en français. Présenter les actions Ouvrir, Actualiser et Muter. Réserver commandes et callbacks aux chats privés et aux utilisateurs autorisés. Florent reste responsable du passage en Done.
- **Contrôles** — Appliquer les contrôles communs. Tester les anciens boutons, les expéditeurs ou chats hors périmètre, la consultation et les trois actions. Adapter et exécuter le [scénario SMOKE](docs/SMOKE.md) sur le bot et le Kandev de test.

## TG-V2b · Retours consultatifs sur le projet

- **État** — En cours.
- **Objectif** — Permettre à un agent de recueillir et de prendre en compte un retour projet transmis par Telegram.
- **Dépendances** — Florent a autorisé le démarrage après l’intégration de TG-V2a, avec recette différée. La réserve TG-V2A-QA-R01 reste à lever avant tout déploiement, y compris R1 (compatibilité de Kandev 0.109.0 avec le SDK épinglé à vérifier), R2, R3 et le comportement de `reply_markup`. La recette TG-V2b utilise aussi un bot et un Kandev de test.
- **Critères d'acceptation** — `request_project_feedback`, `read_project_feedback` et `ack_project_feedback` servent uniquement à des échanges consultatifs. Les retours et leur état persistent après redémarrage. Les boutons transportent des callbacks opaques de 64 octets au maximum. Une réponse libre s'associe à la demande par code ou par réponse au message d'origine. Les décisions officielles et les autorisations restent dans Kandev.
- **Contrôles** — Appliquer les contrôles communs. Tester la reprise après redémarrage, la limite en octets, les deux modes de réponse, les réponses non associables et les répétitions. Vérifier le parcours consultatif sur le bot et le Kandev de test avec le [scénario SMOKE TG-V2b](docs/SMOKE.md#parcours-consultatif-tg-v2b).

## TG-V2c · Supervision et réveil

- **Objectif** — Donner un point d'entrée de supervision du projet et une procédure de réveil.
- **Dépendances** — TG-V2b intégré. Tout réveil natif dépend d'un contrat établi par l'[audit SDK](docs/AUDIT-P0.md#données-de-tâche-et-réveil), d'une capacité autorisée et d'une vérification sur le Kandev de test.
- **Critères d'acceptation** — `/projet` présente les informations disponibles sur le projet, et `/aide` décrit les commandes actives et le parcours de réveil. Utiliser un réveil manuel tant que les conditions du réveil natif restent à établir.
- **Contrôles** — Appliquer les contrôles communs. Tester les deux commandes, les données indisponibles et le parcours de réveil retenu dans un SMOKE sur le bot et le Kandev de test.

## Phases ultérieures

### TG-V3a · Vocal, phase ultérieure, autorisation distincte

- **Objectif** — Transcrire localement les messages vocaux.
- **Dépendances** — TG-V2 validée, autorisation distincte du lot et décision sur l'éventuel téléchargement ou usage de modèle.
- **Critères d'acceptation** — Transcription locale démontrée avec des vocaux de test. Les formats et limites sont précisés lors du cadrage autorisé.
- **Contrôles** — Contrôles communs et SMOKE avec des vocaux de test après autorisation.

### TG-V3b · Fichiers et rapports, phase ultérieure, autorisation distincte

- **Objectif** — Transmettre des rapports et fichiers générés au moyen d'une file d'envoi.
- **Dépendances** — TG-V2 validée et autorisation distincte du lot.
- **Critères d'acceptation** — Génération, mise en file et envoi vérifiés sur des données de test. Les formats, limites et règles de reprise sont précisés lors du cadrage autorisé.
- **Contrôles** — Contrôles communs et SMOKE de génération, d'envoi et de reprise après autorisation.
