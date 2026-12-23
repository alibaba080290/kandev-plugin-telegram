# Recette TG-V2a sur bot et Kandev de test

Florent fournit un bot Telegram et une instance Kandev distincts de la production. Utilisez un seul poller pour le bot de test. Notez le SHA du commit, le nom de l’archive, la version de Kandev et les résultats des étapes. Gardez les jetons et les identifiants réels hors des traces et captures.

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
