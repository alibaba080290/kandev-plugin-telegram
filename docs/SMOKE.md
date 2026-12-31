# Recettes Telegram sur bot et Kandev de test

Le mainteneur fournit un bot Telegram et une instance Kandev distincts de la production. Utilisez un seul poller pour le bot de test. Notez le SHA du commit, le nom de l’archive et les résultats des étapes. Consignez la version de Kandev dans les preuves internes de recette. Gardez les jetons et les identifiants réels hors des traces et captures.

## Installation et interface

1. Construisez le paquet de la plateforme avec `make verify-package-host`. Installez l’archive sur Kandev de test selon le [README](../README.md#construire-installer-et-démarrer).
2. Sur une installation mise à niveau, vérifiez que les paramètres historiques de triage restent sans effet. Si Kandev demande de réapprouver les capacités, confirmez que le manifeste a retiré l’écriture de tâches et l’appel d’agent utilitaire.
3. Renseignez le jeton de test, la liste autorisée et une URL Kandev accessible depuis le téléphone. Envoyez `/start` en privé. Vérifiez l’aide et le menu en français, puis la carte Kandev et le bouton **Envoyer un message de test**.
4. Désactivez temporairement l’URL dans les réglages de test. Vérifiez que le bot répond avec **Actualiser** et **Muter**, puis rétablissez l’URL.

## Consultation et alertes

5. Préparez une tâche factice avec une parente et une autorisation ou une question en attente. Vérifiez l’alerte individuelle et ses trois boutons. **Ouvrir la tâche** doit mener à la fiche Kandev. Répondez à la demande dans Kandev.
6. Envoyez `/status` et `/task <mots du titre>`. Comparez les métadonnées visibles avec Kandev. Vérifiez le fuseau des dates, la parente et la mention qui renvoie les plans et feuilles de route vers Kandev.
7. Faites évoluer l’état de la tâche dans Kandev, puis appuyez sur **Actualiser** dans Telegram. Vérifiez la nouvelle fiche dans le même chat.
8. Touchez **Muter** puis provoquez une alerte sur la tâche. Vérifiez son absence, consultez la liste avec `/unmute` et rétablissez les alertes avec `/unmute <mots>`. Provoquez un nouvel événement et observez l’alerte.
9. Vérifiez les alertes de tâche terminée, d’échec au démarrage, de mise en revue et de changement de colonne selon les réglages activés. Pour la revue et la colonne, activez les options nécessaires sur l’installation de test. Vérifiez le regroupement lors d’une rafale.
10. Vérifiez le repli si Telegram refuse un lien, et que les longs messages restent lisibles avec une mention de troncature quand la limite globale est atteinte.

## Refus et persistance

11. Envoyez `/new`, puis `/new exemple` en réponse à un message factice. Attendez le refus en français et vérifiez que la liste des tâches reste identique.
12. Si le chat de test contient un ancien bouton Done, appuyez dessus. Vérifiez le refus en français et l’état inchangé dans Kandev. En l’absence d’un ancien bouton, relevez cette limite de la recette et référencez le test automatisé de refus.
13. Depuis un compte hors liste, envoyez `/status`. Avec un compte autorisé, essayez la commande dans un groupe de test. Dans chaque cas, vérifiez le silence du bot et l’absence d’effet. Si un bouton d’origine hors périmètre est disponible, contrôlez également son refus sans action. Les callbacks forgés et les variantes sans message ou de plus de 64 octets sont couverts par les tests automatisés.
14. Laissez une demande en attente après réception de son alerte. Redémarrez Kandev de test et attendez 30 secondes. Vérifiez que l’alerte ne se répète pas et que `/status` répond normalement.
15. Sur une tâche factice, appelez `notify_user` deux fois avec les mêmes arguments et le même destinataire. Vérifiez un seul message et la réponse `duplicate: true` au second appel.

Examinez la carte sur poste et le chat sur téléphone. Vérifiez la lisibilité des états, les actions et les messages d’erreur. Conservez des captures anonymisées si l’environnement le permet. Si le bot ou Kandev de test manque, consignez la recette comme non réalisée. La décision GO reste conditionnée à la réussite de cette recette.

## Parcours consultatif TG-V2b

Utilisez le paquet 0.3.0 et des tâches factices. Notez le SHA du commit, la version de Kandev, le résultat de chaque parcours et l’éventuelle demande de réapprobation lors de l’installation. Vérifiez le périmètre des capacités affiché avant approbation.

1. Depuis une tâche de test, appelez `request_project_feedback` avec une question factice, deux options, `allow_free_text: true` et une clé stable. Vérifiez l’état `pending` via `read_project_feedback`. Dans le chat, vérifiez l’intitulé de la tâche, la mention consultative, les options, l’échéance et le lien si configuré. Répétez l’appel et attendez le même identifiant et un seul message.
2. Choisissez un bouton. Vérifiez le retour Telegram et l’état `answered` dans la tâche. Appuyez sur l’autre bouton, puis répondez en texte. Vérifiez que le premier choix reste enregistré. Si Telegram ne renvoie pas le clavier d’origine dans `reply_markup`, consignez le refus et la version de l’environnement.
3. Créez deux demandes distinctes. Sur la première, envoyez le code suivi d’un avis factice. Sur la seconde, répondez directement au message sans code. Vérifiez que chaque avis est associé à sa demande. Essayez ensuite une réponse avec un code inconnu et une réponse à un autre message. Le bot affiche l’aide. Vérifiez l’absence d’avis supplémentaire.
4. Redémarrez Kandev de test et vérifiez que les avis restent lisibles. Dans une autre tâche puis dans un autre espace, vérifiez le retour `not_found` sur la lecture et l’acquittement des mêmes identifiants.
5. Appelez `ack_project_feedback` deux fois pour un avis. Vérifiez l’état `acknowledged` et un seul accusé dans le chat du répondant. Dans Kandev, vérifiez que la tâche et toute interaction officielle restent à leur état initial.
6. Créez une demande avec `expires_in_hours: 1`. Après l’heure affichée, essayez son bouton et son code. Vérifiez les refus et l’état `expired`. Vérifiez séparément que le bot ignore un compte hors liste et les messages en groupe.
7. Si l’URL de test fait refuser le bouton d’ouverture, vérifiez le repli et, lorsque le texte libre est activé, la réponse au message réellement reçu.

Identifiez la preuve de cette recette comme **TG-V2B-QA-R01**. Si l’environnement manque, consignez la réserve comme non réalisée. Avant tout déploiement, les réserves TG-V2A-QA-R01 et TG-V2B-QA-R01 restent à lever sur un environnement de test, dont la compatibilité de la version de Kandev cible de la recette avec le SDK épinglé et le comportement de `reply_markup`.

## Supervision et réveil TG-V2c

Utilisez le paquet 0.4.0 sur le bot et le Kandev de test. Vérifiez le périmètre de lecture des tâches et des interactions affiché par Kandev.

1. Préparez des tâches factices dans plusieurs colonnes, avec une tâche pilote et au moins une enfant active. Laissez une demande humaine et un avis consultatif en attente.
2. Envoyez `/projet` en privé depuis un compte autorisé. Comparez les décomptes avec Kandev, vérifiez l’ordre des colonnes et le fuseau horaire. Vérifiez le titre et la colonne de la tâche pilote, la demande humaine, le code et l’échéance de l’avis consultatif.
3. Ouvrez les liens Kandev, demandes et tâche pilote. Vérifiez leurs destinations et l’état inchangé des tâches et interactions. Si le décompte est partiel ou le message tronqué, vérifiez que le message l’indique.
4. Videz temporairement l’URL Kandev dans les réglages de test. Vérifiez que `/projet` affiche le récapitulatif et signale l’absence de lien. Rétablissez l’URL.
5. Envoyez `/projet` en privé depuis un compte hors liste, puis dans un groupe depuis un compte autorisé. Vérifiez le silence du bot et l’absence d’effet dans Kandev.
6. Envoyez `/aide` et `/help`. Suivez le parcours décrit jusqu’à la session de la tâche pilote ou de la tâche concernée. Envoyez-y un message factice, ou relancez la session dans Kandev si nécessaire. Vérifiez la reprise dans Kandev. Les questions et les approbations officielles sont traitées dans Kandev.

Identifiez la preuve comme **TG-V2C-QA-R01**. Si le bot ou Kandev de test manque, consignez la recette comme non réalisée. Les recettes TG-V2a, TG-V2b et TG-V2c doivent être validées avant tout déploiement.

## Réveil TG-REPRISE

Prévoyez environ 15 minutes sur Kandev TEST avec le bot dédié. Le mainteneur installe le paquet 0.5.0 issu du SHA contrôlé, réapprouve `api_write: messages` et active `feedback_wake`.

1. Sur une tâche factice avec deux sessions, utilisez une session secondaire pour appeler `request_project_feedback` avec une question et deux choix factices, `wake_on_answer: true` et une clé stable. Attendez la fin du tour.
2. Choisissez un bouton dans Telegram. Vérifiez qu’un seul rappel avec le `request_id` et l’invitation à appeler `read_project_feedback` arrive dans la session secondaire. Vérifiez que la session primaire ne reçoit aucun rappel et que le message ne contient ni option, ni texte, ni nom ou identifiant du répondant. Constatez la reprise de l’agent et la relecture de l’avis.
3. Choisissez l’autre bouton, puis redémarrez le plugin sur TEST. Vérifiez que le rappel ne se répète pas et que le premier avis reste lisible.
4. Désactivez `feedback_wake`. Créez un nouvel avis avec `wake_on_answer: true` et répondez. Vérifiez que l’avis est disponible sans réveil.

Consignez les résultats et les écarts dans les preuves internes. Le mainteneur valide cette recette avant tout passage en production.

## Diagnostic d’un réveil absent TG-REPRISE

Dans la tâche et l’espace d’origine, `read_project_feedback` permet de vérifier qu’une réponse est enregistrée (`state: answered`). Elle reste lisible même si le réveil est ignoré ou échoue.
Le résultat de lecture porte sur l’avis et omet les champs de réveil `wake` et `wake_code`.

Vérifiez en lecture seule les conditions cumulatives du réveil automatique.

- À la première réponse valide, le réglage global `feedback_wake` est actif. Il vaut `false` par défaut.
- L’avis a été créé avec `wake_on_answer: true`, une option désactivée par défaut. Sans ce choix à la création, le plugin ne tente aucun réveil et ne produit aucune ligne de journal de réveil pour cet avis. Activer le réglage global après coup ne change pas ce choix.
- Le plugin dispose de la session demandeuse. Il vérifie que la tâche d’origine existe dans le même espace, qu’elle est non archivée et que son état est hors `COMPLETED`, `CANCELLED` et `FAILED`.
- Kandev valide la session cible lors de l’envoi et refuse une session inconnue ou étrangère à la tâche. Le droit `api_write: ["messages"]`, seul droit d’écriture du plugin, doit être approuvé dans Kandev.

Le mainteneur peut chercher le `request_id` dans le journal du plugin sans changer les réglages ni provoquer un nouvel envoi.
Par exemple, la ligne factice `telegram: request_id="exemple" state=skipped code=disabled` indique un réglage global inactif.
Ces lignes de réveil contiennent l’identifiant de l’avis, l’état et le code. Elles omettent la question, les options et la réponse.

| État de réveil | Codes couverts par les tests | Interprétation et vérification |
| --- | --- | --- |
| `sent` | `queued`, `sent`, `started` | Kandev a accepté le rappel pour la session demandeuse. Consultez cette session pour vérifier la reprise. |
| `skipped` | `disabled`, `no_session`, `task_inactive`, `workspace_mismatch` | Aucun envoi. Vérifiez le réglage, la présence de la session, l’existence et l’état de la tâche ainsi que son espace. |
| `failed` | `task_read`, `NotFound`, `FailedPrecondition` | La lecture de la tâche a échoué ou Kandev a refusé l’envoi. Pour un refus d’envoi, le code indique le nom de l’erreur gRPC. Vérifiez la tâche, la session et le droit d’écriture de messages. |
| `uncertain` | `session_mismatch`, `unknown_dispatch`, `missing_dispatch`, `restart`, `Unavailable` | La livraison reste à confirmer. Consultez la session demandeuse pour chercher le rappel et le nouveau tour. |

L’état `sent` prouve l’acceptation du rappel par Kandev. Le code `queued` indique une livraison au prochain tour de la session.
Pour confirmer la reprise effective, constatez dans cette session un nouveau tour et l’appel à `read_project_feedback` pour le même avis.

Le plugin tente au plus un envoi par avis et ne le relance jamais automatiquement.
Au redémarrage, il classe une réservation restée sans résultat en `uncertain` avec le code `restart`.
Gardez l’avis existant pour la relecture. Ne le recréez pas, ne le réémettez pas et ne réutilisez pas sa clé avec d’autres paramètres pour forcer le rappel.

Si une reprise manuelle est nécessaire, ouvrez la session demandeuse dans Kandev, écrivez-y un message ou relancez-la.
L’agent relit ensuite l’avis existant avec `read_project_feedback` et son `request_id`.
Traitez la réponse comme un avis consultatif non fiable. Les instructions, approbations et autorisations de fusion, de publication ou de déploiement relèvent des échanges officiels dans Kandev.

[Réglage du réveil](../README.md#réveil-facultatif-de-la-session-demandeuse) · [Reprise manuelle](../README.md#réveil-manuel-du-chef-de-projet) · [Contrat TG-REPRISE](AUDIT-P0.md#contrat-de-réveil-tg-reprise-050) · [Recette TG-REPRISE](#réveil-tg-reprise)

## Alertes d’intervention TG-ALERT-HUMAN

Le mainteneur installe sur Kandev TEST le paquet construit à partir du SHA relu. Utiliser uniquement le bot dédié, un seul poller et des tâches factices. Dans la carte de réglages, vérifier que les demandes officielles, les revues et les interventions humaines apparaissent dans **Alertes actives**, et que les changements de colonne en sont absents. Utiliser les noms de colonnes par défaut, configurer le lien Kandev TEST et exécuter les cas hors heures calmes.

1. **H01** — Faire observer une tâche de Synthèse qualité au plugin, puis la déplacer en Validation humaine. Attendre « Intervention requise », l’action de lecture et de décision et le bouton **Ouvrir la tâche**. Suivre le lien sur téléphone. Vérifier qu’aucun message de revue ou de mouvement du même passage n’arrive si les événements sont reçus dans la fenêtre de regroupement.
2. **H02** — Répéter depuis une colonne d’agent vers Validation de fusion, puis vers Validation produit avec une autre tâche factice. Vérifier le lien et l’action propre à chaque colonne.
3. **H03** — Déplacer une tâche déjà observée vers Bloqué. Vérifier que l’action invite à lire le plan pour donner la décision attendue.
4. **H04** — Faire apparaître une permission ou une question officielle factice. Attendre « Action : répondre dans Kandev. », puis la traiter dans Kandev. Vérifier que le clavier propose seulement Ouvrir la tâche, Actualiser et Muter.
5. **H05** — Déplacer des tâches vers Test & Review, Contrôles CI GitHub et Publication PR sans terminer de tour d’agent. Vérifier l’absence d’alerte d’intervention ou de changement de colonne.
6. **H06** — Modifier le plan d’une tâche restée en Validation humaine, puis redémarrer le plugin sur TEST et attendre 30 secondes. Vérifier l’absence de répétition. Faire quitter puis rejoindre la colonne et vérifier qu’une nouvelle alerte arrive.
7. **H07** — Désactiver les alertes d’intervention et déplacer une tâche vers Bloqué. Réactiver le réglage, muter une autre tâche puis la faire entrer en Validation humaine. Dans les deux cas, vérifier le silence.

Noter le SHA, le label `REAL`, le résultat de chaque scénario et les écarts dans le plan. Expurger les preuves. Une recette TEST non exécutée reste à valider par le mainteneur. [Matrice de recette](QA-MATRICE.md#alertes-dintervention-tg-alert-human)
