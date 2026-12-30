# Matrice de la recette Telegram

Les identifiants suivent l’ordre du [SMOKE](SMOKE.md). Une ligne peut couvrir plusieurs vérifications. Le banc **SIMULÉ** exécute le client HTTP du plugin contre un faux Bot API local et utilise un double du SDK Kandev. La colonne **RÉEL** désigne les contrôles à exécuter sur le Kandev TEST avec la véritable API Telegram et le bot dédié. « Client dédié » désigne un client utilisateur de test dont l’autorisation et la mise en place relèvent du mainteneur. Les preuves attendues pour une réserve sont celles du SHA installé.

## Installation, consultation, alertes et refus TG-V2a

| SMOKE | SIMULÉ automatisé | RÉEL automatisable | Manuel obligatoire |
| --- | --- | --- | --- |
| A01 · Construire et installer | `make verify-package-host` vérifie le paquet hors ligne. | Vérifier le paquet du SHA, l’installation et le handshake sur TEST. | Mise en service initiale du contrôleur et de TEST. |
| A02 · Mise à niveau et droits | `TestTelegramTaskWorkflowsAreReadOnly` garde les parcours en lecture seule. | Comparer les droits déclarés et effectifs et constater l’éventuel état qui exige une approbation. Vérifier les réglages historiques avec une fixture de mise à niveau. | Le mainteneur contrôle et confirme une éventuelle réapprobation. |
| A03 · Configuration, `/start`, menu et carte de test | `TestSmokeSim_A03_MenuEtMessageDeTest` | Envoyer `/start` depuis le client dédié et vérifier le webhook de test, son envoi et le menu publié. | Fourniture du jeton et première ouverture du chat. Lecture visuelle de la carte. |
| A04 · URL absente | `TestSmokeSim_A04_A05_A07_A08_Boutons` | Vider puis restaurer l’URL TEST et contrôler le clavier. | — |
| A05 · Demande en attente et lien de tâche | `TestSmokeSim_A04_A05_A07_A08_Boutons` | Préparer une demande factice et vérifier l’alerte, les trois boutons et la destination du lien. | Réponse officielle dans Kandev, qui exige une validation humaine. |
| A06 · `/status`, `/task`, parente et dates | `TestSmokeSim_A06_Consultation` | Comparer les messages du client dédié aux métadonnées TEST, au fuseau et au renvoi vers Kandev. | — |
| A07 · Actualiser | `TestSmokeSim_A04_A05_A07_A08_Boutons` | Modifier la fixture TEST et comparer la nouvelle fiche dans le même chat. | — |
| A08 · Muter et `/unmute` | `TestSmokeSim_A04_A05_A07_A08_Boutons` | Provoquer des événements factices avant et après le rétablissement des alertes. | — |
| A09 · États, colonne et rafale | `TestSmokeSim_A09_Rafale` | Activer les réglages de recette, produire les quatre événements TEST et constater le regroupement. | — |
| A10 · Lien refusé et limite de taille | `TestSmokeSim_A10_RepliEtTroncature` | Observer le comportement du véritable Bot API sur la fixture de lien et vérifier la présence du marqueur de troncature. | Lecture du message long sur un appareil, car la mise en page dépend du client utilisé. |
| A11 · Refus de `/new` et de la réponse `/new exemple` | `TestSmokeSim_A11_A12_A13_Refus` | Envoyer les deux variantes et comparer la liste des tâches avant et après. | — |
| A12 · Ancien bouton Done | `TestSmokeSim_A11_A12_A13_Refus` | Vérifier le refus et l’état inchangé si un ancien bouton est présent dans le chat de test. | Constater l’absence de fixture historique si le chat ne contient aucun bouton. |
| A13 · Hors liste, groupe et callbacks invalides | `TestSmokeSim_A11_A12_A13_Refus` et `TestCallback_RejectsInvalidOrForgedDataWithoutHostReads` | Utiliser un compte hors liste et un groupe dédiés, vérifier le silence et l’état de TEST. | — |
| A14 · Pas de répétition après redémarrage | `TestSmokeSim_A14_A15_Rejeu` recrée le bot avec son état conservé. | Redémarrer le conteneur TEST, observer la fenêtre de 30 secondes et vérifier `/status`. | — |
| A15 · `notify_user` dupliqué | `TestSmokeSim_A14_A15_Rejeu` | Répéter l’appel dans la même tâche pour le même destinataire et rapprocher les messages du résultat `duplicate`. | — |
| A16 · Carte, téléphone et captures | — | — | Examiner la lisibilité et les actions sur poste et téléphone. Anonymiser les captures avant de les conserver. |

## Avis consultatif TG-V2b

| SMOKE | SIMULÉ automatisé | RÉEL automatisable | Manuel obligatoire |
| --- | --- | --- | --- |
| B01 · Création, `pending`, contenu et doublon | `TestSmokeSim_B01_B02_B04_B05_AvisConsultatif` | Invoquer la demande deux fois, lire son état et contrôler le message, les options, l’échéance et le lien. | Éventuelle réapprobation du manifeste, selon A02. |
| B02 · Boutons et premier avis conservé | `TestSmokeSim_B01_B02_B04_B05_AvisConsultatif` | Vérifier le `reply_markup` fourni par Telegram, les réponses et le premier choix conservé avec le client dédié. | Observer la différence de comportement si le client cible diffère du client de recette. |
| B03 · Code, réponse au message et associations invalides | `TestSmokeSim_B03_B06_B07_ExpirationEtReponsesLibres` | Envoyer les deux formes de réponse, un code inconnu et une réponse à un autre message. | — |
| B04 · Redémarrage et périmètre tâche/espace | `TestSmokeSim_B01_B02_B04_B05_AvisConsultatif` | Après redémarrage du conteneur, relire l’avis et tester lecture et acquittement depuis une autre tâche puis un autre espace. | — |
| B05 · Acquittement idempotent et lecture seule | `TestSmokeSim_B01_B02_B04_B05_AvisConsultatif` et `TestTelegramTaskWorkflowsAreReadOnly` | Répéter l’acquittement, vérifier un seul accusé et comparer l’état de la tâche et des interactions. | — |
| B06 · Expiration, compte hors liste et groupe | `TestSmokeSim_B03_B06_B07_ExpirationEtReponsesLibres` | Attendre l’échéance réelle dans un run borné et vérifier code, bouton, état et filtrage. | — |
| B07 · Repli du clavier et réponse au message reçu | `TestSmokeSim_B03_B06_B07_ExpirationEtReponsesLibres` | Si la fixture fait refuser le lien en RÉEL, répondre au message effectivement livré et vérifier son association. | — |

## Supervision et réveil TG-V2c

| SMOKE | SIMULÉ automatisé | RÉEL automatisable | Manuel obligatoire |
| --- | --- | --- | --- |
| C01 · Préparer la parente, l’enfant et les demandes | `TestSmokeSim_C02_C03_C04_C05_C06_ProjetEtAide` crée les fixtures SDK. | Créer ou réutiliser les données de scénario dans les espaces TEST. | Toute réponse officielle reste dans Kandev. |
| C02 · Compteurs, ordre, fuseau, demandes et avis | `TestSmokeSim_C02_C03_C04_C05_C06_ProjetEtAide` et `TestProjectCommand_PendingFeedbackExcludesExpired` | Comparer le message avec les vues et l’heure de TEST. | — |
| C03 · Liens, état inchangé, décompte partiel ou troncature | `TestSmokeSim_C02_C03_C04_C05_C06_ProjetEtAide`, `TestSmokeSim_C03_ProjetTronque` et `TestProjectCommand_PartialCountWhenMorePages` | Vérifier les destinations, les données inchangées et les mentions de limite. | — |
| C04 · URL absente | `TestSmokeSim_C02_C03_C04_C05_C06_ProjetEtAide` | Vider puis restaurer l’URL TEST. | — |
| C05 · Hors liste et groupe | `TestSmokeSim_C02_C03_C04_C05_C06_ProjetEtAide` | Observer le silence et l’absence d’effet avec des comptes et chats de test. | — |
| C06 · `/aide`, `/help` et réveil | `TestSmokeSim_C02_C03_C04_C05_C06_ProjetEtAide` vérifie le texte des deux commandes. | Vérifier les deux réponses Telegram. | Suivre le lien, envoyer le message de réveil ou relancer la session dans Kandev. Le parcours de réveil TG-V2c demande une action humaine. |

## Alertes d’intervention TG-ALERT-HUMAN

| SMOKE | SIMULÉ automatisé | RÉEL sur TEST |
| --- | --- | --- |
| H01 · Validation humaine et revue associée | `TestSmokeSim_HumanStepPositive` et `TestSmokeSim_HumanStepReviewDedup` | Vérifier une alerte, le lien et l’action sur téléphone. |
| H02 · Validation de fusion et Validation produit | `TestSmokeSim_HumanStepPositive` | Vérifier les actions et les liens des deux tâches factices. |
| H03 · Blocage | `TestSmokeSim_HumanStepPositive` | Vérifier le motif et l’action dans Kandev. |
| H04 · Permission ou question officielle | `TestSmokeSim_HumanStepOfficialInteraction` et `TestFlushAlerts_ClarificationAndUnknownTaskTitle` | Vérifier la ligne d’action et répondre dans Kandev. |
| H05 · Attentes ordinaires et réglage des mouvements | `TestSmokeSim_HumanStepNegativeAgentSteps` et `TestSmokeSim_HumanStepColumnMovesOff` | Vérifier l’absence de nouvelles alertes pour les colonnes d’agent. |
| H06 · Répétition, redémarrage et nouvelle entrée | `TestSmokeSim_HumanStepRestart` et `TestHumanStepAlert_StaleTransitionDoesNotRepeatOrHideReentry` | Observer les notifications avant et après redémarrage, puis à la nouvelle entrée. |
| H07 · Réglage désactivé et tâche mutée | `TestHumanStepAlert_ExcludedEvents` et `TestHumanStepAlert_RespectsMuteAndWorkflowFilter` | Vérifier le silence dans les deux cas. |
| Reprise de livraison | `TestSmokeSim_HumanStepRetry` et `TestHumanStepAlert_QuietHoursAndRetryPerRecipient` | Vérifier le parcours normal à débit de test. L’injection d’erreurs est simulée. |

## Fautes de transport

`TestSmokeSim_Transport` vérifie le 429 avec `retry_after`, un 5xx, une coupure de connexion et une échéance HTTP. Ces fautes sont injectées sur le faux serveur. La recette RÉEL utilise des débits de test modérés.

## Exécution

```sh
go test -count=1 -json -run '^TestSmokeSim_' ./server/...
```

Utiliser le [SDK épinglé et les caches administrés](../AGENTS.md#contrôles-hors-ligne). Dans un bac à sable sans sockets, consulter le reçu Go Backend de l’étape sur le SHA exact.

Pour le RÉEL sur le SHA relu, suivre la [procédure QA avec Dev Tools 0.7](../AGENTS.md#recette-réel-avec-dev-tools-07). Les colonnes de la matrice indiquent les observations attendues et les gestes manuels. Les capacités disponibles du [contrôleur](../tools/qa-controller/SPEC.md) déterminent les scénarios qu’il peut exécuter. Consigner les scénarios restants et les preuves manuelles dans le plan du lot.
