package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/kandev/kandev/pkg/pluginsdk"
	"github.com/stretchr/testify/require"
)

const testBase = "https://kandev.example"

func TestTruncateRunes(t *testing.T) {
	require.Equal(t, "short", truncateRunes("short", 10))
	require.Equal(t, "abcd…", truncateRunes("abcdefgh", 5))
	// Multi-byte runes are never split.
	got := truncateRunes("🚀🚀🚀🚀🚀🚀", 4)
	require.True(t, utf8.ValidString(got))
	require.Equal(t, "🚀🚀🚀…", got)
	got = truncateRunes("日本語のタスク名です", 5)
	require.True(t, utf8.ValidString(got))
	require.Equal(t, 5, utf8.RuneCountInString(got))
}

func TestTaskURL(t *testing.T) {
	require.Equal(t, "https://kandev.example/t/task-1", taskURL("https://kandev.example", "task-1"))
	require.Equal(t, "https://kandev.example/t/task-1", taskURL("https://kandev.example/", "task-1"))
	require.Equal(t, "https://kandev.example/needs-you-inbox", inboxURL("https://kandev.example/"))
}

func TestInteractionAlert_Permission(t *testing.T) {
	a := interactionAlert(pluginsdk.Interaction{
		ID: "i1", Kind: pluginsdk.InteractionKindPermission, TaskID: "task-1",
		Title: "Run npm test", ActionType: "execute",
	}, "Fix login")
	require.Equal(t, alert{Kind: alertPermission, TaskID: "task-1", TaskTitle: "Fix login", Detail: "Run npm test (execute)"}, a)
}

func TestInteractionAlert_ClarificationUsesFirstLineOfFirstQuestion(t *testing.T) {
	a := interactionAlert(pluginsdk.Interaction{
		ID: "i2", Kind: pluginsdk.InteractionKindClarification, TaskID: "task-2",
		Questions: []pluginsdk.InteractionQuestion{{Prompt: "\nWhich database?\nWe have two options."}},
	}, "Add cache")
	require.Equal(t, alertClarification, a.Kind)
	require.Equal(t, "Which database?", a.Detail)

	a = interactionAlert(pluginsdk.Interaction{
		Kind: pluginsdk.InteractionKindClarification, Title: "Fallback title",
	}, "Add cache")
	require.Equal(t, "Fallback title", a.Detail)
}

func TestFormatAlerts_Single(t *testing.T) {
	msg := formatAlerts([]alert{{Kind: alertPermission, TaskID: "task-1", TaskTitle: "Fix login", Detail: "Run npm test (execute)"}}, testBase)
	require.Equal(t, "Autorisation demandée : Fix login\nRun npm test (execute)\nAction : répondre dans Kandev.", msg.Text)
	require.Equal(t, []linkButton{
		{Text: "Ouvrir la tâche", URL: testBase + "/t/task-1"},
		{Text: "Actualiser", Data: "r:task-1"}, {Text: "Muter", Data: "m:task-1"},
	}, msg.Buttons)
}

func TestFormatAlerts_SingleWithoutDetail(t *testing.T) {
	msg := formatAlerts([]alert{{Kind: alertCompleted, TaskID: "task-1", TaskTitle: "Fix login"}}, testBase)
	require.Equal(t, "Terminée : Fix login", msg.Text)
	require.Equal(t, []linkButton{{Text: "Ouvrir la tâche", URL: testBase + "/t/task-1"}, {Text: "Actualiser", Data: "r:task-1"}, {Text: "Muter", Data: "m:task-1"}}, msg.Buttons,
		"les mêmes actions restent disponibles après la fin")
}

func TestFormatAlerts_BatchHasNoActionButtons(t *testing.T) {
	msg := formatAlerts([]alert{
		{Kind: alertFailed, TaskID: "task-1", TaskTitle: "A"},
		{Kind: alertFailed, TaskID: "task-2", TaskTitle: "B"},
	}, testBase)
	for _, b := range msg.Buttons {
		require.False(t, b.isAction(), "actions are only offered when the message is about one task")
	}
}

func TestFormatAlerts_BatchesManyAlertsIntoOneMessage(t *testing.T) {
	var alerts []alert
	for i := 0; i < 13; i++ {
		alerts = append(alerts, alert{Kind: alertFailed, TaskID: fmt.Sprintf("task-%d", i), TaskTitle: fmt.Sprintf("Task %d", i)})
	}
	msg := formatAlerts(alerts, testBase)
	lines := strings.Split(msg.Text, "\n")
	require.Equal(t, "13 mises à jour Kandev", lines[0])
	require.Equal(t, "- Échec : Task 0", lines[1])
	require.Equal(t, "… et 3 de plus", lines[len(lines)-1])
	require.Len(t, msg.Buttons, maxButtons)
	require.Equal(t, "Task 0", msg.Buttons[0].Text)
	require.Equal(t, testBase+"/t/task-0", msg.Buttons[0].URL)
}

func TestFormatAlerts_OneButtonPerTask(t *testing.T) {
	msg := formatAlerts([]alert{
		{Kind: alertPermission, TaskID: "task-1", TaskTitle: "A", Detail: "x"},
		{Kind: alertClarification, TaskID: "task-1", TaskTitle: "A", Detail: "y"},
	}, testBase)
	require.Len(t, msg.Buttons, 1)
}

func TestFormatAlerts_TruncatesLongFieldsAndCapsMessage(t *testing.T) {
	long := strings.Repeat("x", 10000)
	msg := formatAlerts([]alert{{Kind: alertPermission, TaskID: "t", TaskTitle: long, Detail: long}}, testBase)
	require.LessOrEqual(t, utf8.RuneCountInString(msg.Text), maxMessageUnits)
	require.LessOrEqual(t, utf8.RuneCountInString(msg.Buttons[0].Text), maxButtonTextRunes)
	require.Less(t, utf8.RuneCountInString(msg.Text), 1000)
}

func TestCapMessage(t *testing.T) {
	for _, unit := range []string{"a", "é", "😀"} {
		t.Run(unit, func(t *testing.T) {
			got := capMessage(strings.Repeat(unit, 5000))
			require.LessOrEqual(t, len(utf16.Encode([]rune(got))), 4096)
			require.True(t, utf8.ValidString(got))
			require.Contains(t, got, "[message tronqué, voir Kandev]")
		})
	}
	exact := strings.Repeat("😀", 2048)
	require.Equal(t, exact, capMessage(exact))
}

func TestFormatStatus_PreservesLinkWhenTruncated(t *testing.T) {
	var entries []statusEntry
	for range 10 {
		entries = append(entries, statusEntry{alert: alert{
			Kind: alertPermission, TaskID: "task-1", TaskTitle: strings.Repeat("😀", 120), Detail: strings.Repeat("😀", 300),
		}})
	}
	got := renderStatus(sortedStatus(entries), 10, 0, testBase).Text
	require.LessOrEqual(t, len(utf16.Encode([]rune(got))), 4096)
	require.Contains(t, got, "[message tronqué, voir Kandev]")
	require.True(t, strings.HasSuffix(got, testBase+"/needs-you-inbox"))
}

func TestFormatAlerts_NoEmDash(t *testing.T) {
	for _, kind := range []alertKind{alertPermission, alertClarification, alertCompleted, alertFailed, alertReview} {
		single := formatAlerts([]alert{{Kind: kind, TaskID: "t", TaskTitle: "T", Detail: "d"}}, testBase)
		multi := formatAlerts([]alert{{Kind: kind, TaskID: "t", TaskTitle: "T"}, {Kind: kind, TaskID: "u", TaskTitle: "U"}}, testBase)
		require.NotContains(t, single.Text, "—")
		require.NotContains(t, multi.Text, "—")
	}
}

func TestFormatAlerts_HumanIntervention(t *testing.T) {
	b, _, _ := newHumanAlertBot(t)
	a, ok := columnEvent(t, b, eventTaskMoved, moved("task-1", "agent", "validation", "tr-1"))
	require.True(t, ok)

	msg := formatAlerts([]alert{a}, testBase)
	require.Equal(t, "Intervention requise : Fix login\nColonne « Validation humaine ». Action : lire le rapport final dans Kandev et décider (accepter, corriger ou bloquer).\nAucune décision ne peut être prise depuis Telegram.", msg.Text)
	require.Equal(t, []linkButton{
		{Text: "Ouvrir la tâche", URL: testBase + "/t/task-1"},
		{Text: "Actualiser", Data: "r:task-1"},
		{Text: "Muter", Data: "m:task-1"},
	}, msg.Buttons)
	require.Equal(t, msg.Buttons[1:], formatAlerts([]alert{a}, "").Buttons)

	batch := formatAlerts([]alert{a, {Kind: alertClarification, TaskID: "task-2", TaskTitle: "Question factice"}}, testBase)
	require.Contains(t, batch.Text, "- Intervention requise : Fix login. Colonne « Validation humaine ». Action : lire le rapport final")
	require.Contains(t, batch.Text, "- Question en attente : Question factice. Action : répondre dans Kandev.")
	require.True(t, strings.HasSuffix(batch.Text, "\nAucune décision ne peut être prise depuis Telegram."))
	require.Len(t, batch.Buttons, 2)
}

func TestFormatAlerts_HumanInterventionLongFields(t *testing.T) {
	b, host, _ := newHumanAlertBot(t)
	longName := strings.Repeat("😀", 600)
	b.cfg.HumanSteps = []string{longName}
	host.data().steps["wf-1"] = append(host.data().steps["wf-1"], pluginsdk.WorkflowStep{ID: "custom", Name: longName})
	columnEvent(t, b, eventTaskCreated, taskEvent("task-1", "agent", "TODO", "t1"))
	event := taskEvent("task-1", "custom", "REVIEW", "t2")
	event["title"] = strings.Repeat("à", 600)
	a, ok := columnEvent(t, b, eventTaskUpdated, event)
	require.True(t, ok)
	require.LessOrEqual(t, utf8.RuneCountInString(a.Detail), maxDetailRunes)
	msg := formatAlerts([]alert{a}, testBase)
	require.Contains(t, msg.Text, "… ». Action : ouvrir la tâche dans Kandev et intervenir.")
	require.True(t, strings.HasSuffix(msg.Text, "Aucune décision ne peut être prise depuis Telegram."))
	require.LessOrEqual(t, len(utf16.Encode([]rune(msg.Text))), maxMessageUnits)
}
