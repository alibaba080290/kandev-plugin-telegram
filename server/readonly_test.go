package main

import (
	"context"
	"strings"
	"testing"

	"github.com/kandev/kandev/pkg/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestTelegramTaskWorkflowsAreReadOnly(t *testing.T) {
	ctx := context.Background()
	b, host, tg := newActionBot(t)
	b.cfg.AlertColumnMoves = true
	p := newTelegramPlugin(ctx)
	p.UnimplementedPlugin.SetHost(host)
	p.bot = b

	commands := []string{"/status", "/projet", "/project", "/task fix", "/mute fix", "/unmute all", "/help", "/aide", "/new exemple"}
	for i, command := range commands {
		b.handleUpdate(ctx, privateText(int64(i+1), 42, command))
	}
	require.Len(t, tg.sentMessages(), len(commands))
	for _, data := range []string{"m:task-1", "d:task-1", "x:task-1"} {
		require.NotEmpty(t, press(t, b, tg, 42, data))
	}
	for _, data := range []string{"p:x", "projet", "inconnu:x", "r:" + strings.Repeat("a", 63)} {
		require.Equal(t, "Ce bouton n’est plus valide.", press(t, b, tg, 42, data))
	}
	require.Len(t, tg.sentMessages(), len(commands))
	require.Equal(t, "Fiche actualisée.", press(t, b, tg, 42, "r:task-1"))
	b.handleUpdate(ctx, privateText(20, 42, "/unmute all"))

	host.setPending(permission("i1", "task-1", "Vérifier"))
	for _, state := range []string{"COMPLETED", "FAILED", "REVIEW"} {
		require.NoError(t, p.OnEvent(ctx, &pluginsdk.Event{EventType: eventTaskStateChanged,
			Payload: stateChanged("task-1", "IN_PROGRESS", state, "2026-10-24T11:00:00Z")}))
	}
	require.NoError(t, p.OnEvent(ctx, &pluginsdk.Event{EventType: eventTaskMoved,
		Payload: moved("task-1", "step-backlog", "step-review", "transition-1")}))
	before := len(tg.sentMessages())
	b.flushAlerts(ctx)
	require.Len(t, tg.sentMessages(), before+1)
	result := invoke(t, p, notifyRequest(notifyArgsMap("Vérification terminée.", "fixture:1")))
	require.Equal(t, "delivered", result["status"])

	button := callFeedback(t, p, requestFeedbackTool, feedbackRequestArgs("readonly-button")).StructuredContent
	require.Equal(t, "delivered", button["status"])
	sent := tg.sentMessages()
	last := sent[len(sent)-1]
	for _, option := range last.Msg.Buttons {
		if option.Data != "" {
			require.Equal(t, "Avis enregistré (consultatif).", feedbackPress(t, b, tg, last.ID, 42, 42, "private", option.Data, option.Data))
			break
		}
	}
	text := callFeedback(t, p, requestFeedbackTool, feedbackRequestArgs("readonly-text")).StructuredContent
	require.Equal(t, "delivered", text["status"])
	b.handleUpdate(ctx, privateText(21, 42, text["reply_code"].(string)+" Avis factice"))
	for _, req := range []map[string]any{button, text} {
		input := map[string]any{"request_id": req["request_id"]}
		require.Equal(t, "answered", callFeedback(t, p, readFeedbackTool, input).StructuredContent["state"])
		require.Equal(t, "delivered", callFeedback(t, p, ackFeedbackTool, input).StructuredContent["status"])
	}

}
