package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/pkg/pluginsdk"
	"github.com/stretchr/testify/require"
)

func projectReply(t *testing.T, b *bot, tg *fakeTelegram, command string) outMessage {
	t.Helper()
	before := len(tg.sentMessages())
	b.handleUpdate(context.Background(), privateText(1, 42, command))
	sent := tg.sentMessages()
	require.Len(t, sent, before+1)
	return sent[before].Msg
}

func TestProjectCommand_NoWorkspace(t *testing.T) {
	b, _, tg := newAlertBot(t)
	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "Point projet")
	require.Contains(t, text, "Aucun espace de travail")
}

func TestProjectCommand_EmptyWorkspace(t *testing.T) {
	b, host, tg := newActionBot(t)
	host.data().tasks = nil
	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "Personal")
	require.Contains(t, text, "Aucune tâche active")
}

func TestProjectCommand_GroupsByStepInPositionOrder(t *testing.T) {
	b, host, tg := newActionBot(t)
	host.addTask(pluginsdk.Task{ID: "review", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-review"})
	host.addTask(pluginsdk.Task{ID: "done", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-done"})
	host.addTask(pluginsdk.Task{ID: "orphan", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "deleted"})
	host.addTask(pluginsdk.Task{ID: "other", WorkspaceID: "ws-2", WorkflowID: "wf-1", WorkflowStepID: "step-backlog"})
	archivedAt := "2026-10-24T11:00:00Z"
	host.addTask(pluginsdk.Task{ID: "archived", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-backlog", ArchivedAt: &archivedAt})
	host.addTask(pluginsdk.Task{ID: "ephemeral", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-backlog", IsEphemeral: true})

	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "Solo Dev : Backlog 1 · Review 1 · Done 1 · colonne inconnue 1")
	require.Contains(t, text, "Development : To do 1")
	require.Equal(t, []string{"ws-1"}, host.data().lastTaskFilter.WorkspaceIDs)
	require.False(t, host.data().lastTaskFilter.IncludeArchived)
	require.False(t, host.data().lastTaskFilter.IncludeEphemeral)
}

func TestProjectCommand_PartialCountWhenMorePages(t *testing.T) {
	b, host, tg := newActionBot(t)
	host.data().tasks = nil
	for i := range 501 {
		host.addTask(pluginsdk.Task{ID: fmt.Sprint(i), WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-backlog"})
	}
	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "Backlog 500")
	require.Contains(t, text, "décompte partiel (au moins 500 tâches)")
	require.Equal(t, 5, host.data().taskListCalls)
}

func TestProjectCommand_LimitsWorkspaces(t *testing.T) {
	b, host, tg := newAlertBot(t)
	for i := range 7 {
		host.data().workspaces = append(host.data().workspaces, pluginsdk.Workspace{ID: fmt.Sprint(i), Name: fmt.Sprintf("Espace %d", i+1)})
	}
	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "Espace 5")
	require.NotContains(t, text, "Espace 6")
	require.Contains(t, text, "2 autres espaces")
}

func TestProjectCommand_ListsPilotTasks(t *testing.T) {
	b, host, tg := newActionBot(t)
	parent := "task-1"
	host.data().tasks[1].ParentID = &parent
	msg := projectReply(t, b, tg, "/projet")
	require.Contains(t, msg.Text, "Tâches pilotes")
	require.Contains(t, msg.Text, "Fix login (Backlog)")
	require.Contains(t, msg.Buttons, linkButton{Text: "Ouvrir : Fix login", URL: testBase + "/t/task-1"})
}

func TestProjectCommand_PendingInteractions(t *testing.T) {
	b, host, tg := newActionBot(t)
	host.setPending(permission("i1", "task-1", "Détail réservé à Kandev"),
		pluginsdk.Interaction{TaskID: "task-2", Kind: pluginsdk.InteractionKindClarification, Status: pluginsdk.InteractionStatusPending})
	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "En attente d’une action humaine : 2")
	require.Contains(t, text, "Fix login")
	require.Contains(t, text, "Add login cache")
	require.Contains(t, text, "À traiter dans Kandev")
	require.NotContains(t, text, "Détail réservé à Kandev")
}

func TestProjectCommand_PendingFeedbackExcludesExpired(t *testing.T) {
	b, _, tg := newActionBot(t)
	ctx := context.Background()
	now := b.clock.Now()
	entry := feedbackEntry{ID: "avis-test", TaskID: "task-1", Code: "AVIS-TEST", State: "pending", ExpiresAt: now.Add(time.Hour)}
	require.NoError(t, b.saveFeedbackRecord(ctx, &feedbackRecord{feedbackEntry: entry}))
	entry.TaskID, entry.Code = "task-2", "AVIS-INDEX"
	require.NoError(t, b.saveFeedbackIndex(ctx, feedbackIndex{
		entry,
		{TaskID: "task-2", Code: "AVIS-EXPIRE", State: "pending", ExpiresAt: now},
		{TaskID: "task-2", Code: "AVIS-LU", State: "answered", ExpiresAt: now.Add(time.Hour)},
	}))
	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "Avis consultatifs en attente : 1")
	require.Contains(t, text, "Fix login · AVIS-TEST · échéance")
	require.Contains(t, text, "consultatif, aucune décision")
	require.NotContains(t, text, "AVIS-INDEX")
	require.NotContains(t, text, "AVIS-EXPIRE")
	require.NotContains(t, text, "AVIS-LU")
}

type projectReadOnlyStateHost struct{ pluginsdk.Host }

func (projectReadOnlyStateHost) SetState(context.Context, string, string, string, map[string]any) error {
	panic("/projet wrote plugin state")
}

func (projectReadOnlyStateHost) DeleteState(context.Context, string, string, string) error {
	panic("/projet deleted plugin state")
}

func TestProjectCommand_FeedbackIndexStaleAfterAnswer(t *testing.T) {
	b, host, tg := newActionBot(t)
	ctx := context.Background()
	entry := feedbackEntry{ID: "avis-test", TaskID: "task-1", Code: "AVIS-PERIME", State: "pending", ExpiresAt: b.clock.Now().Add(time.Hour)}
	require.NoError(t, b.saveFeedbackIndex(ctx, feedbackIndex{entry}))
	entry.State = "answered"
	require.NoError(t, b.saveFeedbackRecord(ctx, &feedbackRecord{
		feedbackEntry: entry,
		Answer:        &feedbackAnswer{Kind: "text", Text: "Réponse fictive"},
	}))
	b.store.host = projectReadOnlyStateHost{host}

	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "Avis consultatifs en attente : 0")
	require.NotContains(t, text, "AVIS-PERIME")
	require.NotContains(t, text, "Réponse fictive")
}

func TestProjectCommand_FeedbackRecordUnreadable(t *testing.T) {
	b, host, tg := newActionBot(t)
	ctx := context.Background()
	entry := feedbackEntry{ID: "avis-illisible", TaskID: "task-1", Code: "AVIS-ILLISIBLE", State: "pending", ExpiresAt: b.clock.Now().Add(time.Hour)}
	require.NoError(t, b.saveFeedbackIndex(ctx, feedbackIndex{entry}))
	require.NoError(t, b.saveFeedbackRecord(ctx, &feedbackRecord{feedbackEntry: entry}))
	host.getStateFailures = map[string]int{feedbackRecordPrefix + entry.ID: 1}

	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "Avis consultatifs en attente : non disponible")
	require.NotContains(t, text, "AVIS-ILLISIBLE")
}

func TestProjectCommand_FeedbackRecordMissing(t *testing.T) {
	b, _, tg := newActionBot(t)
	ctx := context.Background()
	deadline := b.clock.Now().Add(time.Hour)
	available := feedbackEntry{ID: "avis-disponible", Code: "AVIS-DISPONIBLE", State: "pending", ExpiresAt: deadline}
	missing := feedbackEntry{ID: "avis-absent", Code: "AVIS-ABSENT", State: "pending", ExpiresAt: deadline}
	require.NoError(t, b.saveFeedbackIndex(ctx, feedbackIndex{available, missing}))
	require.NoError(t, b.saveFeedbackRecord(ctx, &feedbackRecord{feedbackEntry: available}))

	text := projectReply(t, b, tg, "/projet").Text
	require.Contains(t, text, "Avis consultatifs en attente : non disponible")
	require.NotContains(t, text, "AVIS-DISPONIBLE")
	require.NotContains(t, text, "AVIS-ABSENT")
}

type projectHostWithoutInteractions struct{ pluginsdk.Host }

func TestProjectCommand_UnavailableSources(t *testing.T) {
	failure := errors.New("host connection failed: INTERNAL-TEST-DETAIL")
	for _, tc := range []struct {
		name, line string
		fail       func(*bot, *fakeHost)
	}{
		{"workspaces", "Espaces de travail", func(_ *bot, h *fakeHost) { h.data().listWorkspacesErr = failure }},
		{"tasks", "Tâches", func(_ *bot, h *fakeHost) { h.data().listTasksErr = failure }},
		{"workflows", "Workflows", func(_ *bot, h *fakeHost) { h.data().listWorkflowsErr = failure }},
		{"steps", "Colonnes", func(_ *bot, h *fakeHost) { h.data().listStepsErr = failure }},
		{"interactions", "En attente d’une action humaine", func(_ *bot, h *fakeHost) { h.data().listPendingErr = failure }},
		{"interactions absentes", "En attente d’une action humaine", func(b *bot, h *fakeHost) { b.host = projectHostWithoutInteractions{h} }},
		{"feedback", "Avis consultatifs en attente", func(_ *bot, h *fakeHost) { h.getStateFailures = map[string]int{feedbackIndexKey: 1} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, host, tg := newActionBot(t)
			tc.fail(b, host)
			text := projectReply(t, b, tg, "/projet").Text
			require.Contains(t, text, tc.line+" : non disponible")
			require.Contains(t, text, testBase)
			require.NotContains(t, text, "INTERNAL-TEST-DETAIL")
			if tc.name != "feedback" {
				require.Contains(t, text, "Avis consultatifs en attente : 0")
			} else {
				require.Contains(t, text, "En attente d’une action humaine : 0")
			}
		})
	}
}

func TestProjectCommand_WithoutKandevURL(t *testing.T) {
	b, _, tg := newActionBot(t)
	b.cfg.KandevURL = ""
	msg := projectReply(t, b, tg, "/projet")
	require.Contains(t, msg.Text, "Lien Kandev non configuré")
	require.Contains(t, msg.Text, "voir /aide")
	require.Empty(t, msg.Buttons)
}

func TestProjectCommand_TruncatesExplicitlyUnder4096(t *testing.T) {
	b, host, tg := newActionBot(t)
	for i := range 70 {
		step := fmt.Sprintf("step-%d", i)
		host.data().steps["wf-1"] = append(host.data().steps["wf-1"], pluginsdk.WorkflowStep{
			ID: step, Name: strings.Repeat("🧪", 80), Position: int32(i + 4),
		})
		host.addTask(pluginsdk.Task{ID: fmt.Sprint(i), WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: step})
	}
	text := projectReply(t, b, tg, "/projet").Text
	require.LessOrEqual(t, messageUnits(text), 4096)
	require.Contains(t, text, "message tronqué")
	require.Contains(t, text, testBase)
}

func TestProjectCommand_OnlyURLButtons(t *testing.T) {
	b, _, tg := newActionBot(t)
	msg := projectReply(t, b, tg, "/projet")
	require.Len(t, msg.Buttons, 2)
	for _, button := range msg.Buttons {
		require.Empty(t, button.Data)
		require.True(t, strings.HasPrefix(button.URL, testBase))
	}
}

func TestProjectCommand_IgnoresUnauthorizedAndGroupChats(t *testing.T) {
	b, host, tg := newActionBot(t)
	group := privateText(2, 42, "/projet")
	group.Message.Chat.Type = "group"
	for _, update := range []tgUpdate{privateText(1, 99, "/projet"), group} {
		b.handleUpdate(context.Background(), update)
	}
	require.Empty(t, tg.sentMessages())
	require.Zero(t, host.data().workspaceCalls)
	require.Zero(t, host.data().taskListCalls)
	require.Zero(t, host.data().listCalls)
}

func TestProjectAlias(t *testing.T) {
	b, _, tg := newActionBot(t)
	require.Contains(t, projectReply(t, b, tg, "/project").Text, "Point projet")
}

func TestBotCommandsIncludeProjet(t *testing.T) {
	require.Contains(t, botCommands, tgBotCommand{Command: "projet", Description: "Voir le point de supervision du projet"})
}

func TestForgedProjectCallbacksRejected(t *testing.T) {
	b, host, tg := newActionBot(t)
	for _, data := range []string{"p:x", "projet", "inconnu:x", "r:" + strings.Repeat("a", 63)} {
		require.Equal(t, "Ce bouton n’est plus valide.", press(t, b, tg, 42, data))
	}
	require.Empty(t, tg.sentMessages())
	require.Zero(t, host.data().taskGetCalls)
	require.Zero(t, host.data().workspaceCalls)
}
