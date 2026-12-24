# Automatisation de la recette Telegram RÉEL

Le premier palier recommandé utilise un bot dédié sur le Bot API principal, avec un Kandev TEST isolé et un compte de test piloté manuellement pour les gestes utilisateur. Le contrôleur automatise l’installation, la collecte des preuves, les vérifications Kandev et le redémarrage. Le mainteneur décide ensuite si la fréquence des recettes justifie l’admission d’un client utilisateur automatisé.

## Bot dédié sur le Bot API principal

Le bot dédié permet d’observer la connexion et les envois réels du plugin, de séparer les destinataires des destinataires de production et de reproduire les réglages de recette. Une première interaction avec le bot et un compte de test sont nécessaires pour les parcours en chat privé. Garder un seul consommateur de mises à jour pour ce jeton. L’observation des messages à l’autre bout du chat utilise le compte de test. [FAQ officielle des bots](https://core.telegram.org/bots/faq) et [réception de mises à jour](https://core.telegram.org/bots/api#getupdates).

Telegram documente des échanges entre bots avec un mode et des conditions explicites. Le SMOKE exige les gestes d’un utilisateur, dont les clics sur le clavier, les réponses à des messages et le filtrage par identité. Un second bot peut éventuellement aider à une fixture dédiée. Chaque résultat doit correspondre au parcours réellement exercé. [Communication entre bots](https://core.telegram.org/bots/features#bot-to-bot-communication).

## Compte utilisateur dédié et client MTProto

Un compte de test dédié permet d’exercer des commandes, les boutons, les réponses et le filtrage de bout en bout avec le véritable service Telegram. Le mainteneur doit disposer d’un numéro sous son contrôle, fournir un identifiant d’application propre au client selon la procédure Telegram, réaliser l’authentification initiale et autoriser les actions du client. L’étape de groupe ou hors liste demande aussi des identités et des données de test dédiées. L’utilisation ordinaire d’un compte personnel de production sort du périmètre.

Telegram surveille les comptes utilisant des clients non officiels et applique des sanctions en cas d’abus, notamment spam et dépassements délibérés. Restreindre l’adaptateur à un bot, des chats factices autorisés et des opérations bornées. Évaluer les conditions de l’API avant toute adoption, notamment le consentement aux actes effectués pour un utilisateur et la protection des données de session. L’activation initiale, les renouvellements éventuels et la révocation d’une session restent des interventions du mainteneur. [Obtention de l’identifiant d’application](https://core.telegram.org/api/obtaining_api_id), [autorisation utilisateur](https://core.telegram.org/api/auth) et [conditions Telegram API](https://core.telegram.org/api/terms).

## Serveur de test officiel

Le serveur de test Telegram est un environnement séparé qui demande un compte et un bot créés pour cet environnement. Ses règles de validation et ses limites peuvent différer. Le point d’accès Bot API ajoute un segment de chemin de test après le jeton. Le plugin actuel utilise le chemin standard. Ce lot conserve le code de production. Si le mainteneur souhaite expérimenter ce serveur, prévoir une vérification d’interopérabilité dédiée et relever explicitement l’environnement de la preuve avant de décider quelles réserves elle peut satisfaire. [Environnement de test Telegram](https://core.telegram.org/bots/features#dedicated-test-environment).

## Secrets, débit et interventions

- Garder le jeton du bot, le matériel d’authentification du client utilisateur et les identifiants TEST dans le service hôte. Restreindre les droits des fichiers et protéger la session utilisateur avec les mêmes exigences que les autres identifiants persistants. Prévoir la révocation et la rotation. Consigner dans les reçus les empreintes des preuves expurgées. [Conditions de confidentialité et de sécurité de l’API](https://core.telegram.org/api/terms).
- Séquencer les gestes Telegram et attendre les réponses. La FAQ recommande environ un message par seconde par chat et documente des limites propres aux groupes. Respecter `retry_after` du Bot API et les délais `FLOOD_WAIT` du client utilisateur. Rejouer les fautes 429 et les coupures dans le banc simulé. Après un envoi incertain, conserver la clé d’idempotence et examiner la preuve avant toute relance. [Limites Bot API](https://core.telegram.org/bots/faq#how-can-i-avoid-hitting-limits), [délai de reprise Bot API](https://core.telegram.org/bots/api#responseparameters) et [erreurs API utilisateur](https://core.telegram.org/api/errors).
- Le premier palier conserve le coût humain des clics, des avis texte, de la lecture sur téléphone, de l’éventuelle réapprobation et du réveil Kandev. L’adaptateur utilisateur peut automatiser les gestes répétitifs. La lisibilité sur appareil, la décision sur les permissions et les interactions officielles restent des vérifications humaines.

## Décisions du mainteneur

1. Installer le [contrôleur](../tools/qa-controller/INSTALL.md), préparer TEST avec l’image provisionnée, le réseau isolé et le verrou commun, puis fournir le jeton via un fichier privé.
2. Confirmer l’interface d’intégration de Kandev TEST, les fixtures et l’exposition MCP à opérations fermées sur le SHA relu. Conserver les preuves d’image, de paquet et de version côté hôte.
3. Choisir le palier de recette utilisateur. Pour une automatisation MTProto, décider du numéro et du compte dédiés, du client admis, de la protection de la session et des conditions de révocation. Décider séparément d’une expérimentation sur le serveur officiel de test.
4. Recueillir les reçus RÉEL et les observations manuelles par réserve avant toute décision de déploiement.
