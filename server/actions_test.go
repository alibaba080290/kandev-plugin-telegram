package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/kandev/kandev/pkg/pluginsdk"
	"github.com/stretchr/testify/require"
)

// newActionBot has task-1 "Fix login" in wf-1 / Backlog, with a Done column.
func newActionBot(t *testing.T) (*bot, *fakeHost, *fakeTelegram) {
	t.Helper()
	b, host, tg := newAlertBot(t)
	d := host.data()
	d.workspaces = []pluginsdk.Workspace{{ID: "ws-1", Name: "Personal"}}
	d.workflows = []pluginsdk.Workflow{{ID: "wf-1", WorkspaceID: "ws-1", Name: "Solo Dev"}, {ID: "wf-2", WorkspaceID: "ws-1", Name: "Development"}}
	d.steps = map[string][]pluginsdk.WorkflowStep{
		"wf-1": {{ID: "step-backlog", Name: "Backlog", Position: 1}, {ID: "step-done", Name: "Done", Position: 3}, {ID: "step-review", Name: "Review", Position: 2}},
		"wf-2": {{ID: "step-todo", Name: "To do", Position: 1}, {ID: "step-shipped-later", Name: "Later", Position: 2}},
	}
	d.mu.Lock()
	d.tasks = []pluginsdk.Task{
		{ID: "task-1", Title: "Fix login", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-backlog", State: "TODO", UpdatedAt: "2026-10-24T10:00:00Z"},
		{ID: "task-2", Title: "Add login cache", WorkspaceID: "ws-1", WorkflowID: "wf-2", WorkflowStepID: "step-todo", State: "IN_PROGRESS", UpdatedAt: "2026-10-24T09:00:00Z"},
	}
	d.mu.Unlock()
	return b, host, tg
}

func press(t *testing.T, b *bot, tg *fakeTelegram, from int64, data string) string {
	t.Helper()
	before := len(tg.sentAnswers())
	msg := &tgMessage{MessageID: 10, Chat: tgChat{ID: from, Type: "private"}}
	setCallbackButtons(t, msg, data)
	b.handleUpdate(context.Background(), tgUpdate{UpdateID: 1, CallbackQuery: &tgCallbackQuery{
		ID: "cb-1", From: tgUser{ID: from}, Data: data, Message: msg,
	}})
	answers := tg.sentAnswers()
	if len(answers) == before {
		return ""
	}
	return answers[len(answers)-1].Text
}

func setCallbackButtons(t *testing.T, msg *tgMessage, data string) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"reply_markup": map[string]any{"inline_keyboard": [][]tgInlineButton{{{Text: "Action", CallbackData: data}}}},
	})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(payload, msg))
}

func TestTaskActions(t *testing.T) {
	require.Len(t, taskActions("task-1"), 2)
	require.Empty(t, taskActions(strings.Repeat("a", 63)))
	require.NotEmpty(t, taskActions(strings.Repeat("a", 62)))
}

func TestCallback_MuteButton(t *testing.T) {
	b, _, tg := newActionBot(t)
	require.Equal(t, "Tâche mise en sourdine : Fix login. Utilisez /unmute pour rétablir les alertes.", press(t, b, tg, 42, "m:task-1"))
	muted, err := b.store.mutedTasks(context.Background())
	require.NoError(t, err)
	require.Equal(t, mutedList{"task-1"}, muted)
	require.Equal(t, "Fix login est déjà en sourdine. Utilisez /unmute pour rétablir les alertes.", press(t, b, tg, 42, "m:task-1"))
}

func TestCallback_RejectsLegacyDoneWithoutHostReads(t *testing.T) {
	b, host, tg := newActionBot(t)
	require.Equal(t, "Le passage en Done se fait uniquement dans Kandev. Ce bouton n’est plus disponible.", press(t, b, tg, 42, "d:task-1"))
	require.Zero(t, host.data().taskGetCalls)
}

func TestCallback_RejectsInvalidOrForgedDataWithoutHostReads(t *testing.T) {
	for _, data := range []string{"garbage", "x:task-1", "m:", "m:task/1", "m:" + strings.Repeat("a", 63), "m:task-2"} {
		t.Run(data, func(t *testing.T) {
			b, host, tg := newActionBot(t)
			q := &tgCallbackQuery{
				ID: "cb-1", From: tgUser{ID: 42}, Data: data,
				Message: &tgMessage{Chat: tgChat{ID: 42, Type: "private"}},
			}
			setCallbackButtons(t, q.Message, "m:task-1")
			b.handleUpdate(context.Background(), tgUpdate{CallbackQuery: q})
			require.Equal(t, []fakeAnswer{{CallbackID: "cb-1", Text: "Ce bouton n’est plus valide."}}, tg.sentAnswers())
			require.Zero(t, host.data().taskGetCalls)
			require.Empty(t, tg.sentMessages())
		})
	}
}

func TestCallback_RefreshRepliesToOriginalMessage(t *testing.T) {
	b, host, tg := newActionBot(t)
	host.data().tasks[0].Title = "Titre actualisé"
	require.Equal(t, "Fiche actualisée.", press(t, b, tg, 42, "r:task-1"))
	sent := tg.sentMessages()
	require.Len(t, sent, 1)
	require.Equal(t, int64(42), sent[0].ChatID)
	require.Equal(t, int64(10), sent[0].ReplyTo)
	require.Contains(t, sent[0].Msg.Text, "Titre actualisé")
}

func TestCallback_RefreshHandlesUnreadableTaskAndNetworkError(t *testing.T) {
	b, host, tg := newActionBot(t)
	require.Equal(t, "Tâche introuvable ou inaccessible.", press(t, b, tg, 42, "r:absente"))
	host.data().getTaskErr = map[string]error{"task-2": errors.New("permission denied: autre espace")}
	require.Equal(t, "Tâche introuvable ou inaccessible.", press(t, b, tg, 42, "r:task-2"))
	require.Zero(t, tg.sendAttempts())
	tg.sendErr = errors.New("network down")
	require.Equal(t, "Impossible d’envoyer la fiche actualisée.", press(t, b, tg, 42, "r:task-1"))
	require.Equal(t, 1, tg.sendAttempts())
}

func TestTaskButtons_RequireKandevURLOnlyForOpen(t *testing.T) {
	b, _, _ := newActionBot(t)
	ctx := context.Background()
	require.Equal(t, []linkButton{
		{Text: "Ouvrir la tâche", URL: testBase + "/t/task-1"},
		{Text: "Actualiser", Data: "r:task-1"}, {Text: "Muter", Data: "m:task-1"},
	}, b.taskCommand(ctx, "fix").Buttons)
	b.cfg.KandevURL = ""
	require.Equal(t, []linkButton{{Text: "Actualiser", Data: "r:task-1"}, {Text: "Muter", Data: "m:task-1"}}, b.taskCommand(ctx, "fix").Buttons)
}

func TestCallback_StrangersAreIgnored(t *testing.T) {
	b, host, tg := newActionBot(t)
	require.Empty(t, press(t, b, tg, 999, "d:task-1"))
	require.Zero(t, host.data().taskGetCalls)
	require.Empty(t, tg.sentAnswers())
}

func TestCallback_RequiresPrivateMessage(t *testing.T) {
	for _, chatType := range []string{"group", "supergroup", "channel", "absent"} {
		t.Run(chatType, func(t *testing.T) {
			b, host, tg := newActionBot(t)
			q := &tgCallbackQuery{ID: "cb-1", From: tgUser{ID: 42}, Data: "m:task-1"}
			if chatType != "absent" {
				q.Message = &tgMessage{Chat: tgChat{Type: chatType}}
			}
			b.handleUpdate(context.Background(), tgUpdate{CallbackQuery: q})
			require.Zero(t, host.data().taskGetCalls)
			require.Empty(t, tg.sentMessages())
		})
	}
}

func TestTaskCommand(t *testing.T) {
	b, _, _ := newActionBot(t)
	ctx := context.Background()

	one := b.taskCommand(ctx, "FIX")
	require.Contains(t, one.Text, "Fix login\nEspace de travail : Personal\nWorkflow : Solo Dev\nColonne : Backlog\nÉtat : À faire")
	require.Contains(t, one.Text, "Mise à jour : 2026-10-24 10:00 UTC")
	require.True(t, strings.HasSuffix(one.Text, "Kandev : "+testBase+"/t/task-1"))
	require.Equal(t, []linkButton{
		{Text: "Ouvrir la tâche", URL: testBase + "/t/task-1"},
		{Text: "Actualiser", Data: "r:task-1"},
		{Text: "Muter", Data: "m:task-1"},
	}, one.Buttons)

	many := b.taskCommand(ctx, "login")
	require.Contains(t, many.Text, "Plusieurs tâches correspondent")
	require.Contains(t, many.Text, "- Fix login (À faire)")
	require.Contains(t, many.Text, "- Add login cache (En cours)")

	require.Equal(t, noTaskMatch, b.taskCommand(ctx, "payroll").Text)
	require.Equal(t, taskUsage, b.taskCommand(ctx, "  ").Text)
	require.Equal(t, noTaskMatch, b.taskCommand(ctx, "login fix cache").Text, "every word must match")
}

func TestTaskCard_UsesHostMetadataAndConfiguredTimeZone(t *testing.T) {
	b, host, _ := newActionBot(t)
	cfg, err := loadConfig(map[string]any{"timezone": "Europe/Zurich"})
	require.NoError(t, err)
	b.cfg = cfg
	parent := "task-parent"
	host.addTask(pluginsdk.Task{ID: parent, Title: "Préparer la livraison", WorkspaceID: "ws-1"})
	task := &host.data().tasks[0]
	task.ParentID = &parent
	task.CreatedAt = "2026-10-24T08:30:00Z"
	started, completed := "2026-10-24T09:00:00Z", "2026-10-24T09:55:00Z"
	task.StartedAt, task.CompletedAt = &started, &completed
	host.setPending(permission("i1", "task-1", "Vérifier"), permission("i2", "task-2", "Autre"),
		pluginsdk.Interaction{ID: "i3", TaskID: "task-1", Kind: pluginsdk.InteractionKindClarification})

	text := b.taskCommand(context.Background(), "fix").Text
	for _, line := range []string{
		"Espace de travail : Personal", "Workflow : Solo Dev", "Colonne : Backlog", "État : À faire",
		"Création : 2026-10-24 10:30", "Mise à jour : 2026-10-24 12:00",
		"Démarrage : 2026-10-24 11:00", "Fin : 2026-10-24 11:55", "Tâche parente : Préparer la livraison",
		"Besoin humain : 2", "autorisation", "question", "Plan et feuille de route : non disponibles dans Telegram",
	} {
		require.Contains(t, text, line)
	}
}

func TestTaskCard_ReportsUnavailableData(t *testing.T) {
	b, host, _ := newActionBot(t)
	cfg, err := loadConfig(map[string]any{"timezone": "invalid"})
	require.NoError(t, err)
	b.cfg = cfg
	host.data().listPendingErr = errors.New("permission denied")
	parent := "unreadable"
	host.addTask(pluginsdk.Task{ID: "another", Title: "Isolée", ParentID: &parent, UpdatedAt: "2026-10-24T10:00:00Z"})
	text := b.taskCommand(context.Background(), "isolée").Text
	for _, line := range []string{
		"Espace de travail : non disponible", "Workflow : non disponible", "Colonne : non disponible",
		"État : non disponible", "Mise à jour : 2026-10-24 10:00 UTC", "Création : non disponible",
		"Tâche parente : inaccessible", "Besoin humain : non disponible",
	} {
		require.Contains(t, text, line)
	}
	require.NotContains(t, text, "permission denied")
}

func TestTaskCommand_SearchStopsAtThePageCap(t *testing.T) {
	b, host, _ := newActionBot(t)
	for i := 0; i < taskSearchPageSize*taskSearchMaxPages+20; i++ {
		host.addTask(pluginsdk.Task{ID: fmt.Sprintf("bulk-%d", i), Title: "Bulk", UpdatedAt: fmt.Sprintf("2026-10-25T%05d", i)})
	}
	found, err := b.findTasks(context.Background(), "bulk")
	require.NoError(t, err)
	require.Len(t, found, taskSearchPageSize*taskSearchMaxPages)
	require.Equal(t, taskSearchMaxPages, host.data().taskListCalls)
}

func TestMuteAndUnmuteCommands(t *testing.T) {
	b, _, _ := newActionBot(t)
	ctx := context.Background()

	require.Equal(t, "Aucune tâche en sourdine.", b.unmuteCommand(ctx, "").Text)
	require.Contains(t, b.muteCommand(ctx, "login").Text, "Plusieurs tâches correspondent")
	require.Equal(t, "Tâche mise en sourdine : Fix login. Utilisez /unmute pour rétablir les alertes.", b.muteCommand(ctx, "fix").Text)
	require.Equal(t, "Fix login est déjà en sourdine.", b.muteCommand(ctx, "fix login").Text)
	require.Equal(t, muteUsage, b.muteCommand(ctx, "").Text)
	b.muteCommand(ctx, "cache")

	list := b.unmuteCommand(ctx, "").Text
	require.Contains(t, list, "- Fix login")
	require.Contains(t, list, "- Add login cache")
	require.Equal(t, "Alertes rétablies pour Fix login.", b.unmuteCommand(ctx, "fix").Text)
	require.Equal(t, "Aucune tâche en sourdine ne correspond. Utilisez /unmute pour les afficher.", b.unmuteCommand(ctx, "fix").Text)
	require.Equal(t, "Alertes rétablies pour Add login cache.", b.unmuteCommand(ctx, "all").Text, "one task is named")
	require.Equal(t, "Aucune tâche en sourdine.", b.unmuteCommand(ctx, "").Text)

	b.muteCommand(ctx, "fix")
	b.muteCommand(ctx, "cache")
	require.Equal(t, "Alertes rétablies pour 2 tâches.", b.unmuteCommand(ctx, "ALL").Text)
}

func TestPollOnce_RoutesNewCommands(t *testing.T) {
	b, _, tg := newActionBot(t)
	tg.queueUpdates(privateText(1, 42, "/task fix"), privateText(2, 42, "/mute fix"), privateText(3, 42, "/unmute"))
	_, err := b.pollOnce(context.Background(), 0)
	require.NoError(t, err)
	sent := tg.sentMessages()
	require.Len(t, sent, 3)
	require.Contains(t, sent[0].Msg.Text, "Workflow : Solo Dev")
	require.Contains(t, sent[1].Msg.Text, "Tâche mise en sourdine : Fix login")
	require.Contains(t, sent[2].Msg.Text, "- Fix login")
}

func TestHelpMentionsTheNewCommands(t *testing.T) {
	for _, c := range []string{"/status", "/task", "/mute", "/unmute", "/aide", "Actualiser", "Muter"} {
		require.Contains(t, helpText, c)
	}
	require.NotContains(t, helpText, "/new")
	require.NotContains(t, helpText, "Done")
	b, _, tg := newActionBot(t)
	b.registerCommands(context.Background())
	var commands []string
	for _, cmd := range tg.commands {
		commands = append(commands, cmd.Command)
	}
	require.Equal(t, []string{"projet", "status", "task", "mute", "unmute", "help", "aide"}, commands)
}
