package main

import (
	"strings"
	"unicode"
)

// command is a parsed bot command such as "/task exemple".
type command struct {
	Name string
	Args string
}

// parseCommand reads a leading "/name[@bot] args" from text. It reports false
// for plain text and for commands addressed to a different bot.
func parseCommand(text, botUsername string) (command, bool) {
	text = strings.TrimLeftFunc(text, unicode.IsSpace)
	if !strings.HasPrefix(text, "/") {
		return command{}, false
	}
	head, rest := text, ""
	if i := strings.IndexFunc(text, unicode.IsSpace); i >= 0 {
		head, rest = text[:i], text[i:]
	}
	name := strings.TrimPrefix(head, "/")
	if at := strings.IndexByte(name, '@'); at >= 0 {
		if !strings.EqualFold(name[at+1:], botUsername) {
			return command{}, false
		}
		name = name[:at]
	}
	if name == "" {
		return command{}, false
	}
	return command{Name: strings.ToLower(name), Args: strings.TrimSpace(rest)}, true
}

const helpText = "Commandes Telegram\n" +
	"/projet : Consulter les tâches par colonne, les demandes et les avis consultatifs en attente.\n" +
	"/status : Voir les tâches en cours et les demandes en attente.\n" +
	"/task <mots> : Chercher une tâche par son titre.\n" +
	"/mute <mots> : Mettre une tâche en sourdine.\n" +
	"/unmute : Lister les tâches en sourdine. Ajoutez des mots du titre ou all pour rétablir les alertes.\n" +
	"/aide ou /help : Afficher cette aide.\n\n" +
	"Les fiches et les alertes individuelles proposent Actualiser, Muter et Ouvrir la tâche si le lien est configuré. " +
	"Les alertes d’intervention indiquent la colonne et l’action attendue. Les demandes officielles se traitent dans Kandev.\n\n" +
	"Avis consultatifs : utilisez les boutons ou, si le texte libre est proposé, répondez au message de la demande ou commencez votre avis par son code.\n\n" +
	"Réveil du chef de projet\n" +
	"1. Utilisez /projet ou /task <mots> pour trouver la tâche. Ouvrez son lien Kandev si disponible.\n" +
	"2. Dans Kandev, ouvrez la tâche pilote ou la tâche concernée. Écrivez un message dans sa session ou relancez-la si nécessaire.\n" +
	"3. Traitez les questions et les approbations officielles dans Kandev. Telegram ne relance pas les agents et ne vaut pas autorisation."
