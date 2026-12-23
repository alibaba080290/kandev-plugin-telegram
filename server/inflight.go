package main

import (
	"context"
	"log"
)

const stateKeyInflight = "inflight_command"

// inflightCommand is the command being handled. The update offset is stored
// before a command runs, so a restart mid-command drops it rather than
// replaying it; this record lets the next start tell the sender instead of
// going silent.
type inflightCommand struct {
	ChatID    int64
	MessageID int64
	Command   string
}

// beginCommand records msg as in flight. It is best effort: a failed write
// only costs the notice after a restart.
func (b *bot) beginCommand(ctx context.Context, msg *tgMessage, command string) {
	rec := map[string]any{"chat_id": msg.Chat.ID, "message_id": msg.MessageID, "command": command}
	if err := b.store.set(ctx, stateKeyInflight, rec); err != nil && ctx.Err() == nil {
		log.Printf("telegram: %v", err)
	}
}

// endCommand clears the record once the reply has been sent.
func (b *bot) endCommand(ctx context.Context) {
	if err := b.store.set(ctx, stateKeyInflight, map[string]any{}); err != nil && ctx.Err() == nil {
		log.Printf("telegram: %v", err)
	}
}

func (b *bot) inflight(ctx context.Context) (inflightCommand, bool, error) {
	value, err := b.store.get(ctx, stateKeyInflight)
	if err != nil {
		return inflightCommand{}, false, err
	}
	chatID, _ := value["chat_id"].(float64)
	messageID, _ := value["message_id"].(float64)
	command, _ := value["command"].(string)
	if chatID == 0 || command == "" {
		return inflightCommand{}, false, nil
	}
	return inflightCommand{ChatID: int64(chatID), MessageID: int64(messageID), Command: command}, true, nil
}

// reportInterrupted tells the sender of a command a restart cut short, then
// clears the record so the notice is sent once.
func (b *bot) reportInterrupted(ctx context.Context) {
	rec, ok, err := b.inflight(ctx)
	if err != nil {
		log.Printf("telegram: %v", err)
		return
	}
	if !ok {
		return
	}
	out := outMessage{Text: "Votre commande /" + rec.Command + " a été interrompue par un redémarrage du plugin. Renvoyez-la."}
	if rec.Command == "new" {
		out.Text = "Votre dernière commande a été interrompue par un redémarrage du plugin. Envoyez /aide pour voir les commandes disponibles."
	}
	if _, err := b.sendWithFallback(ctx, rec.ChatID, out, rec.MessageID); err != nil && ctx.Err() == nil {
		log.Printf("telegram: reporting an interrupted command: %v", err)
	}
	b.endCommand(ctx)
}
