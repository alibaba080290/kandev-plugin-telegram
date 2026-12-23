package main

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestInflight_ClearedAfterEachCommand(t *testing.T) {
	b, _, tg := newActionBot(t)
	tg.queueUpdates(privateText(1, 42, "/status"), privateText(2, 42, "/status"))

	_, err := b.pollOnce(context.Background(), 0)
	require.NoError(t, err)
	_, ok, err := b.inflight(context.Background())
	require.NoError(t, err)
	require.False(t, ok)
}

func TestReportInterrupted_LegacyNew(t *testing.T) {
	b, host, tg := newActionBot(t)
	ctx := context.Background()
	require.NoError(t, b.store.set(ctx, stateKeyInflight, map[string]any{
		"chat_id": 42, "message_id": 10, "command": "new", "task_id": "task-1",
	}))
	b.reportInterrupted(ctx)
	b.reportInterrupted(ctx)
	sent := tg.sentMessages()
	require.Len(t, sent, 1)
	require.Equal(t, int64(42), sent[0].ChatID)
	require.Equal(t, int64(10), sent[0].ReplyTo)
	require.Contains(t, sent[0].Msg.Text, "Votre dernière commande a été interrompue")
	require.NotContains(t, sent[0].Msg.Text, "/new")
	require.Empty(t, sent[0].Msg.Buttons)
	require.Zero(t, host.data().taskGetCalls)
}

func TestReportInterrupted_Status(t *testing.T) {
	b, _, tg := newActionBot(t)
	ctx := context.Background()
	b.beginCommand(ctx, &tgMessage{MessageID: 30, Chat: tgChat{ID: 42}}, "status")
	b.reportInterrupted(ctx)
	require.Equal(t, "Votre commande /status a été interrompue par un redémarrage du plugin. Renvoyez-la.", tg.sentMessages()[0].Msg.Text)
}

func TestSetHost_ReportsACommandCutShortByARestart(t *testing.T) {
	host := newFakeHost()
	host.config = validConfig()
	require.NoError(t, host.SetState(context.Background(), stateScope, "", stateKeyInflight,
		map[string]any{"chat_id": int64(42), "message_id": int64(10), "command": "new", "task_id": ""}))
	tg := newFakeTelegram()
	ctx, cancel := context.WithCancel(context.Background())
	tg.onDrained = cancel
	p, _ := newTestPlugin(ctx, tg)

	p.SetHost(host)
	p.wait(2 * time.Second)

	sent := tg.sentMessages()
	require.Len(t, sent, 1)
	require.Equal(t, "Votre dernière commande a été interrompue par un redémarrage du plugin. Envoyez /aide pour voir les commandes disponibles.", sent[0].Msg.Text)
	require.Equal(t, int64(10), sent[0].ReplyTo)
}

func TestReportInterrupted_NothingInFlight(t *testing.T) {
	b, _, tg := newActionBot(t)
	b.reportInterrupted(context.Background())
	require.Empty(t, tg.sentMessages())
}
