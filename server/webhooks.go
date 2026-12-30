package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"

	"github.com/kandev/kandev/pkg/pluginsdk"
)

const testMessageText = "Message de test de Kandev. Les alertes arriveront dans ce chat."

// HandleWebhook serves the settings card. Both webhooks are declared with
// access: authenticated, so only a signed-in kandev user reaches them.
func (p *telegramPlugin) HandleWebhook(ctx context.Context, req *pluginsdk.WebhookRequest) (*pluginsdk.WebhookResponse, error) {
	host := p.Host()
	if host == nil {
		return jsonResponse(http.StatusServiceUnavailable, map[string]any{"error": "Le plugin est en cours de démarrage."}), nil
	}
	switch req.WebhookKey {
	case "status":
		if req.Method != http.MethodGet {
			return jsonResponse(http.StatusMethodNotAllowed, map[string]any{"error": "Utilisez GET."}), nil
		}
		return p.statusWebhook(ctx, host), nil
	case "test":
		if req.Method != http.MethodPost {
			return jsonResponse(http.StatusMethodNotAllowed, map[string]any{"error": "Utilisez POST."}), nil
		}
		return p.testWebhook(ctx, host), nil
	default:
		return jsonResponse(http.StatusNotFound, map[string]any{"error": "Point d’accès inconnu."}), nil
	}
}

// statusWebhook reports configuration and connection state, never the token.
func (p *telegramPlugin) statusWebhook(ctx context.Context, host pluginsdk.Host) *pluginsdk.WebhookResponse {
	body := map[string]any{"configured": false, "missing": []string{}, "warnings": []string{}, "running": p.currentBot() != nil}

	raw, err := host.GetConfig(ctx)
	if err != nil {
		body["config_error"] = "Impossible de lire les paramètres."
	} else if cfg, err := loadConfig(raw); err != nil {
		body["config_error"] = err.Error()
	} else {
		missing := cfg.missingSettings()
		if missing == nil {
			missing = []string{}
		}
		body["missing"] = missing
		body["configured"] = len(missing) == 0
		body["allowed_users"] = len(cfg.AllowedUserIDs)
		body["alerts"] = map[string]any{
			"interactions":     cfg.AlertInteractions,
			"completed":        cfg.AlertCompleted,
			"failed":           cfg.AlertFailed,
			"review":           cfg.AlertReview,
			"column_moves":     cfg.AlertColumnMoves,
			"human_steps":      cfg.AlertHumanSteps,
			"human_step_names": cfg.HumanSteps,
		}
		if warnings := cfg.warnings(); warnings != nil {
			body["warnings"] = warnings
		}
	}

	st, err := stateStore{host: host}.botStatus(ctx)
	if err == nil {
		body["connected"] = st.Connected
		body["username"] = st.Username
		body["last_update_at"] = st.LastUpdateAt
		body["last_error"] = st.LastError
		body["alert_error"] = st.AlertError
	}
	return jsonResponse(http.StatusOK, body)
}

// testWebhook checks the token with getMe and sends one message to every
// allowed user, reporting who could not be reached.
func (p *telegramPlugin) testWebhook(ctx context.Context, host pluginsdk.Host) *pluginsdk.WebhookResponse {
	b := p.currentBot()
	if b == nil {
		reason := "démarrage en cours."
		if st, err := (stateStore{host: host}).botStatus(ctx); err == nil && st.LastError != "" {
			reason = st.LastError
		}
		return jsonResponse(http.StatusConflict, map[string]any{"ok": false, "error": "Le bot est à l’arrêt : " + reason})
	}

	// Waiting out retry_after here would outlast the webhook request.
	if wait := b.tg.HoldRemaining(); wait > 0 {
		seconds := int64(math.Ceil(wait.Seconds()))
		return jsonResponse(http.StatusOK, map[string]any{"ok": false, "error": fmt.Sprintf("Telegram demande d’attendre %d s avant le prochain envoi. Réessayez ensuite.", seconds)})
	}

	me, err := b.tg.GetMe(ctx)
	if err != nil {
		return jsonResponse(http.StatusOK, map[string]any{"ok": false, "error": telegramNotice(err)})
	}
	if len(b.cfg.AllowedUserIDs) == 0 {
		return jsonResponse(http.StatusOK, map[string]any{"ok": false, "username": me.Username, "error": "Aucun utilisateur Telegram autorisé."})
	}

	sent := 0
	failed := 0
	for _, userID := range b.cfg.AllowedUserIDs {
		if err := b.tg.SendMessage(ctx, userID, outMessage{Text: testMessageText}, 0); err != nil {
			failed++
			continue
		}
		sent++
	}
	body := map[string]any{"ok": failed == 0, "username": me.Username, "sent": sent}
	if failed > 0 {
		body["error"] = fmt.Sprintf("Échec de l’envoi à %d utilisateur(s). Chaque utilisateur autorisé doit d’abord envoyer /start à @%s.", failed, me.Username)
	}
	return jsonResponse(http.StatusOK, body)
}

func jsonResponse(status int, body map[string]any) *pluginsdk.WebhookResponse {
	data, err := json.Marshal(body)
	if err != nil {
		status, data = http.StatusInternalServerError, []byte(`{"error":"Impossible de préparer la réponse."}`)
	}
	return &pluginsdk.WebhookResponse{
		Status:  int32(status),
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    data,
	}
}
