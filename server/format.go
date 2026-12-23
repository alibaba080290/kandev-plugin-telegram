package main

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/kandev/kandev/pkg/pluginsdk"
)

// Bot messages are plain text (no parse_mode), so titles never need escaping.
const (
	maxMessageUnits    = 4096 // conservative limit in UTF-16 code units
	maxButtons         = 10
	maxButtonTextRunes = 40
	maxTitleRunes      = 120
	maxDetailRunes     = 300
	maxListedAlerts    = 10
)

type alertKind string

const (
	alertPermission    alertKind = "permission"
	alertClarification alertKind = "clarification"
	alertCompleted     alertKind = "completed"
	alertFailed        alertKind = "failed"
	alertReview        alertKind = "review"
	alertMoved         alertKind = "moved"
	alertRunning       alertKind = "running" // only used by /status
)

var alertLabels = map[alertKind]string{
	alertPermission:    "Autorisation demandée",
	alertClarification: "Question en attente",
	alertCompleted:     "Terminée",
	alertFailed:        "Échec",
	alertReview:        "En attente de revue",
	alertMoved:         "Changement de colonne",
	alertRunning:       "En cours",
}

// alert is one thing worth telling the allowed users about.
type alert struct {
	Kind      alertKind
	TaskID    string
	TaskTitle string
	Detail    string
	// WorkflowID is used by the workflow filter; empty means unknown.
	WorkflowID string
}

// linkButton is an inline keyboard button: a URL button, or an action button
// whose Data comes back to the bot as a callback query when pressed.
type linkButton struct {
	Text string
	URL  string
	Data string
}

func (b linkButton) isAction() bool { return b.Data != "" }

// withoutLinks keeps only the action buttons of msg.
func (m outMessage) withoutLinks() outMessage {
	out := outMessage{Text: m.Text, SeparateActionRows: m.SeparateActionRows}
	for _, b := range m.Buttons {
		if b.isAction() {
			out.Buttons = append(out.Buttons, b)
		}
	}
	return out
}

func (m outMessage) hasLinks() bool {
	for _, b := range m.Buttons {
		if !b.isAction() {
			return true
		}
	}
	return false
}

// outMessage is a bot message before it is addressed to a chat.
type outMessage struct {
	Text               string
	Buttons            []linkButton
	SeparateActionRows bool
}

// interactionAlert describes a pending permission or clarification: the
// permission title and action type, or the first line of the first question.
func interactionAlert(in pluginsdk.Interaction, taskTitle string) alert {
	a := alert{Kind: alertPermission, TaskID: in.TaskID, TaskTitle: taskTitle}
	if in.Kind == pluginsdk.InteractionKindClarification {
		a.Kind = alertClarification
		if len(in.Questions) > 0 {
			a.Detail = firstLine(in.Questions[0].Prompt)
			if a.Detail == "" {
				a.Detail = firstLine(in.Questions[0].Title)
			}
		}
		if a.Detail == "" {
			a.Detail = firstLine(in.Title)
		}
		return a
	}
	a.Detail = firstLine(in.Title)
	if in.ActionType != "" {
		if a.Detail == "" {
			a.Detail = in.ActionType
		} else {
			a.Detail = fmt.Sprintf("%s (%s)", a.Detail, in.ActionType)
		}
	}
	return a
}

// formatAlerts renders one alert in full, or a burst as a single list so a
// busy moment never floods the chat or hits the rate limit.
func formatAlerts(alerts []alert, base string) outMessage {
	if len(alerts) == 1 {
		a := alerts[0]
		text := alertLabels[a.Kind] + " : " + truncateRunes(a.TaskTitle, maxTitleRunes)
		if a.Detail != "" {
			text += "\n" + truncateRunes(a.Detail, maxDetailRunes)
		}
		link := taskURL(base, a.TaskID)
		return outMessage{Text: capMessage(text), Buttons: taskMessageButtons(a.TaskID, link)}
	}

	lines := []string{fmt.Sprintf("%d mises à jour Kandev", len(alerts))}
	for i, a := range alerts {
		if i == maxListedAlerts {
			lines = append(lines, fmt.Sprintf("… et %d de plus", len(alerts)-maxListedAlerts))
			break
		}
		line := "- " + alertLabels[a.Kind] + " : " + truncateRunes(a.TaskTitle, maxTitleRunes)
		if a.Detail != "" {
			line += ". " + truncateRunes(a.Detail, maxDetailRunes)
		}
		lines = append(lines, line)
	}
	return outMessage{Text: capMessage(strings.Join(lines, "\n")), Buttons: taskButtons(alerts, base)}
}

// taskButtons builds one button per distinct task, in order, up to maxButtons.
func taskButtons(alerts []alert, base string) []linkButton {
	var buttons []linkButton
	seen := map[string]bool{}
	for _, a := range alerts {
		if len(buttons) == maxButtons {
			break
		}
		if seen[a.TaskID] {
			continue
		}
		seen[a.TaskID] = true
		if link := taskURL(base, a.TaskID); link != "" {
			buttons = append(buttons, linkButton{Text: truncateRunes(a.TaskTitle, maxButtonTextRunes), URL: link})
		}
	}
	return buttons
}

func taskMessageButtons(taskID, link string) []linkButton {
	return append(openTaskButtons(link), taskActions(taskID)...)
}

func openTaskButtons(link string) []linkButton {
	if link == "" {
		return nil
	}
	return []linkButton{{Text: "Ouvrir la tâche", URL: link}}
}

func kandevFooter(link string) string {
	if link == "" {
		return ""
	}
	return "Kandev : " + link
}

func taskURL(base, taskID string) string {
	if base == "" || taskID == "" {
		return ""
	}
	return strings.TrimRight(base, "/") + "/t/" + url.PathEscape(taskID)
}

func inboxURL(base string) string {
	return strings.TrimRight(base, "/") + "/needs-you-inbox"
}

// truncateRunes shortens s to at most max runes, ending with an ellipsis.
func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max-1]) + "…"
}

func capMessage(text string) string {
	return capMessageWithFooter(text, "")
}

// The footer contains a link built from the plugin configuration. Reserve
// space for it before truncating the message body.
func capMessageWithFooter(text, footer string) string {
	if footer != "" {
		footer = "\n" + footer
	}
	const marker = "\n… [message tronqué, voir Kandev]"
	footerUnits := messageUnits(footer)
	if messageUnits(text)+footerUnits <= maxMessageUnits {
		return text + footer
	}
	if footerUnits+messageUnits(marker) >= maxMessageUnits {
		footer = ""
		footerUnits = 0
	}
	budget := maxMessageUnits - messageUnits(marker) - footerUnits
	for i, r := range text {
		budget--
		if r > 0xFFFF {
			budget--
		}
		if budget < 0 {
			return text[:i] + marker + footer
		}
	}
	return text + marker + footer
}

func messageUnits(text string) int {
	units := 0
	for _, r := range text {
		units++
		if r > 0xFFFF {
			units++
		}
	}
	return units
}

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}
