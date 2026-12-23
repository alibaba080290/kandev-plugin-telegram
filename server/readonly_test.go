package main

import (
	"context"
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

	commands := []string{"/status", "/task fix", "/mute fix", "/unmute all", "/help", "/aide", "/new exemple"}
	for i, command := range commands {
		b.handleUpdate(ctx, privateText(int64(i+1), 42, command))
	}
	require.Len(t, tg.sentMessages(), len(commands))
	for _, data := range []string{"m:task-1", "d:task-1", "x:task-1"} {
		require.NotEmpty(t, press(t, b, tg, 42, data))
	}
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
}
