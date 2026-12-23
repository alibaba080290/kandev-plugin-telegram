# Cadrage du plugin Telegram pour Kandev

Le plugin permet de suivre le travail des agents et de consulter les tâches depuis un téléphone. Le premier besoin est de signaler qu’un agent attend une réponse humaine, même lorsque Kandev est ouvert sur un autre appareil.

TG-V2a met les tâches en lecture seule dans Telegram. Le périmètre courant couvre la consultation, les alertes, la mise en sourdine, la carte de connexion et les notifications explicites des agents. Les décisions officielles et le passage en Done restent dans Kandev. [Feuille de route](../ROADMAP.md#tg-v2a--consultation-des-tâches-en-français)

Le binaire Go interroge la Bot API par long polling. Les notifications s’appuient sur les interactions persistées et sur les événements de tâche, puis sur l’état du plugin pour éviter les répétitions. La carte de réglages utilise les composants de Kandev et ses points d’accès authentifiés. Les messages et les réglages du plugin sont en français.

Le cadrage initial de la v1 reste consultable dans l’historique Git du document. Pour l’installation et la validation du lot actuel, utilisez le [README](../README.md) et la [recette TG-V2a](SMOKE.md).
