package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/kandev/kandev/pkg/pluginsdk"
	"github.com/stretchr/testify/require"
)

// The bot uses its production HTTP client. Only the Bot API and SDK host
// are simulated. No live Telegram account or Kandev instance is needed.
type smokeSim struct {
	t      *testing.T
	api    *fakeBotAPI
	client *httpTelegram
	clock  *fakeClock
	bot    *bot
	host   *fakeHost
}

func newSmokeSim(t *testing.T) *smokeSim {
	t.Helper()
	fixture, host, _ := newActionBot(t)
	api := newFakeBotAPI()
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	clk := newFakeClock()
	client := newTestClient(server, clk)
	return &smokeSim{t: t, api: api, client: client, clock: clk, host: host,
		bot: newBot(host, client, fixture.cfg, clk, "kandev_bot")}
}

func (s *smokeSim) restart() {
	s.bot = newBot(s.host, s.client, s.bot.cfg, s.clock, "kandev_bot")
}

func (s *smokeSim) poll(updates ...tgUpdate) {
	s.t.Helper()
	ctx := s.t.Context()
	offset, err := s.bot.store.offset(ctx)
	require.NoError(s.t, err)
	s.api.queueUpdates(updates...)
	_, err = s.bot.pollOnce(ctx, offset)
	require.NoError(s.t, err)
}

func (s *smokeSim) lastMessage() tgMessage {
	s.t.Helper()
	sent := s.api.messages()
	require.NotEmpty(s.t, sent)
	return sent[len(sent)-1]
}

func (s *smokeSim) press(updateID int64, msg *tgMessage, user int64, data string) string {
	s.t.Helper()
	id := fmt.Sprintf("callback-%d", updateID)
	s.poll(tgUpdate{UpdateID: updateID, CallbackQuery: &tgCallbackQuery{
		ID: id, From: tgUser{ID: user}, Message: msg, Data: data,
	}})
	for _, call := range s.api.recorded() {
		if call.Method == "answerCallbackQuery" && call.CallbackID == id {
			return call.Text
		}
	}
	return ""
}

func (s *smokeSim) command(updateID int64, command string) tgMessage {
	s.t.Helper()
	before := len(s.api.messages())
	s.poll(privateText(updateID, 42, command))
	require.Len(s.t, s.api.messages(), before+1)
	return s.lastMessage()
}

func TestSmokeSim_A03_MenuEtMessageDeTest(t *testing.T) {
	s := newSmokeSim(t)
	p := feedbackPlugin(s.bot)
	p.UnimplementedPlugin.SetHost(s.host)
	s.bot.registerCommands(t.Context())
	require.Contains(t, s.command(1, "/start").Text, "/status")

	res, err := p.HandleWebhook(t.Context(), &pluginsdk.WebhookRequest{WebhookKey: "test", Method: http.MethodPost})
	require.NoError(t, err)
	require.JSONEq(t, "{\"ok\":true,\"sent\":1,\"username\":\"kandev_bot\"}", string(res.Body))
	require.Equal(t, testMessageText, s.lastMessage().Text)
	calls := s.api.recorded()
	require.Equal(t, "setMyCommands", calls[0].Method)
	require.Contains(t, calls[0].Commands, tgBotCommand{Command: "projet", Description: "Voir le point de supervision du projet"})
	require.Contains(t, s.api.methods(), "getMe")
}

func TestSmokeSim_A04_A05_A07_A08_Boutons(t *testing.T) {
	s := newSmokeSim(t)
	ctx := t.Context()
	s.host.setPending(permission("premiere", "task-1", "Action factice"))
	s.bot.flushAlerts(ctx)
	alert := s.lastMessage()
	require.Len(t, alert.ReplyMarkup.InlineKeyboard, 2)
	require.Equal(t, []tgInlineButton{{Text: "Ouvrir la tâche", URL: testBase + "/t/task-1"}}, alert.ReplyMarkup.InlineKeyboard[0])
	require.Equal(t, []tgInlineButton{{Text: "Actualiser", CallbackData: "r:task-1"},
		{Text: "Muter", CallbackData: "m:task-1"}}, alert.ReplyMarkup.InlineKeyboard[1])

	s.host.data().tasks[0].WorkflowStepID = "step-review"
	require.Equal(t, "Fiche actualisée.", s.press(1, &alert, 42, "r:task-1"))
	require.Contains(t, s.lastMessage().Text, "Review")
	require.Equal(t, alert.Chat.ID, s.lastMessage().Chat.ID)
	for _, call := range s.api.recorded() {
		if call.Method == "sendMessage" && strings.Contains(call.Text, "Review") {
			require.Equal(t, alert.MessageID, call.ReplyParameters.MessageID)
		}
	}
	require.Contains(t, s.press(2, &alert, 42, "m:task-1"), "mise en sourdine")

	s.host.setPending(permission("deuxieme", "task-1", "Masquée"))
	s.bot.flushAlerts(ctx)
	require.Len(t, s.api.messages(), 2)
	require.Contains(t, s.command(3, "/unmute").Text, "Fix login")
	require.Contains(t, s.command(4, "/unmute Fix login").Text, "Alertes rétablies")
	s.host.setPending(permission("troisieme", "task-1", "Visible"))
	s.bot.flushAlerts(ctx)
	require.Contains(t, s.lastMessage().Text, "Visible")
	s.bot.cfg.KandevURL = ""
	withoutLink := s.command(5, "/task Fix login")
	require.Equal(t, alert.ReplyMarkup.InlineKeyboard[1:], withoutLink.ReplyMarkup.InlineKeyboard)
}

func TestSmokeSim_A06_Consultation(t *testing.T) {
	s := newSmokeSim(t)
	parent := "task-1"
	s.host.data().tasks[1].ParentID = &parent
	s.bot.cfg.TaskTimezone = time.FixedZone("TEST", 2*60*60)
	s.host.setPending(permission("avis", "task-2", "Permission factice"))
	status := s.command(1, "/status")
	require.Contains(t, status.Text, "Add login cache")
	require.Contains(t, status.Text, "Permission factice")
	card := s.command(2, "/task Add login cache")
	for _, want := range []string{"Add login cache", "Fix login", "11:00", "feuille de route"} {
		require.Contains(t, card.Text, want)
	}
}

func TestSmokeSim_A10_RepliEtTroncature(t *testing.T) {
	s := newSmokeSim(t)
	s.api.queueFault("sendMessage", fakeBotFault{status: http.StatusBadRequest})
	card := s.command(1, "/task Fix login")
	require.Equal(t, [][]tgInlineButton{{{Text: "Actualiser", CallbackData: "r:task-1"},
		{Text: "Muter", CallbackData: "m:task-1"}}}, card.ReplyMarkup.InlineKeyboard)
	calls := s.api.recorded()
	require.Len(t, calls[1].ReplyMarkup.InlineKeyboard, 2)
	require.Len(t, calls[2].ReplyMarkup.InlineKeyboard, 1)
	require.Equal(t, calls[1].ReplyParameters, calls[2].ReplyParameters)

	require.NoError(t, s.client.SendMessage(t.Context(), 42, outMessage{Text: strings.Repeat("😀", 4097)}, 0))
	long := s.lastMessage().Text
	require.Contains(t, long, "[message tronqué, voir Kandev]")
	require.LessOrEqual(t, len(utf16.Encode([]rune(long))), 4096)
}

func TestSmokeSim_A11_A12_A13_Refus(t *testing.T) {
	s := newSmokeSim(t)
	hostState := append([]pluginsdk.Task(nil), s.host.data().tasks...)
	require.Contains(t, s.command(1, "/new").Text, "création", "refus de la commande")
	reply := privateText(2, 42, "/new exemple")
	reply.Message.ReplyToMessage = &tgMessage{MessageID: 8}
	s.poll(reply)
	require.Contains(t, s.lastMessage().Text, "n’est pas disponible")
	msg := s.lastMessage()
	setCallbackButtons(t, &msg, "d:task-1")
	require.Contains(t, s.press(3, &msg, 42, "d:task-1"), "uniquement dans Kandev")
	oversized := "r:" + strings.Repeat("a", 63)
	setCallbackButtons(t, &msg, oversized)
	require.Contains(t, s.press(4, &msg, 42, oversized), "n’est plus valide")
	require.Empty(t, s.press(5, &msg, 99, "m:task-1"))
	require.Empty(t, s.press(6, nil, 42, "m:task-1"))
	group := privateText(8, 42, "/status")
	group.Message.Chat.Type = "group"
	s.poll(privateText(7, 99, "/status"), group)
	require.Len(t, s.api.messages(), 2)
	require.Equal(t, hostState, s.host.data().tasks)
	require.Zero(t, s.host.data().taskGetCalls)
}

func TestSmokeSim_A14_A15_Rejeu(t *testing.T) {
	s := newSmokeSim(t)
	s.host.setPending(permission("avis", "task-1", "Permission factice"))
	s.bot.flushAlerts(t.Context())
	s.command(21, "/status")
	p := feedbackPlugin(s.bot)
	req := notifyRequest(notifyArgsMap("Alerte factice", "stable"))
	require.Equal(t, notifyDelivered, invoke(t, p, req)["status"])
	require.Len(t, s.api.messages(), 3)

	s.restart()
	s.bot.flushAlerts(t.Context())
	s.poll(privateText(21, 42, "/status"), privateText(21, 42, "/status"))
	require.Len(t, s.api.messages(), 3)
	require.Equal(t, int64(22), s.api.recorded()[len(s.api.recorded())-1].Offset)
	require.Equal(t, true, invoke(t, feedbackPlugin(s.bot), req)["duplicate"])
	require.Len(t, s.api.messages(), 3)
	require.Contains(t, s.command(22, "/status").Text, "Add login cache")
}

func TestSmokeSim_B01_B02_B04_B05_AvisConsultatif(t *testing.T) {
	s := newSmokeSim(t)
	p := feedbackPlugin(s.bot)
	args := feedbackRequestArgs("stable")
	request := callFeedback(t, p, requestFeedbackTool, args).StructuredContent
	input := map[string]any{"request_id": request["request_id"]}
	require.Equal(t, "pending", callFeedback(t, p, readFeedbackTool, input).StructuredContent["state"])
	again := callFeedback(t, p, requestFeedbackTool, args).StructuredContent
	require.Equal(t, request["request_id"], again["request_id"])
	require.Equal(t, true, again["duplicate"])
	require.Len(t, s.api.messages(), 1)
	msg := s.lastMessage()
	for _, want := range []string{"Fix login", "consultatif", "Quel choix", request["reply_code"].(string)} {
		require.Contains(t, msg.Text, want)
	}
	require.Len(t, msg.ReplyMarkup.InlineKeyboard, 3)
	require.Equal(t, testBase+"/t/task-1", msg.ReplyMarkup.InlineKeyboard[0][0].URL)
	first, second := msg.ReplyMarkup.InlineKeyboard[1][0], msg.ReplyMarkup.InlineKeyboard[2][0]
	require.Equal(t, "Premier", first.Text)
	require.Equal(t, "Second", second.Text)
	missingMarkup := msg
	missingMarkup.ReplyMarkup.InlineKeyboard = nil
	require.Contains(t, s.press(1, &missingMarkup, 42, first.CallbackData), "n’est plus valide")
	require.Equal(t, "Avis enregistré (consultatif).", s.press(2, &msg, 42, first.CallbackData))
	require.Contains(t, s.press(3, &msg, 42, second.CallbackData), "déjà été enregistrée")
	s.command(4, request["reply_code"].(string)+" Avis concurrent")
	s.restart()
	p = feedbackPlugin(s.bot)
	read := callFeedback(t, p, readFeedbackTool, input).StructuredContent
	require.Equal(t, "answered", read["state"])
	require.Equal(t, "Premier", read["answer"].(map[string]any)["option_label"])
	for _, name := range []string{readFeedbackTool, ackFeedbackTool} {
		for _, otherWorkspace := range []bool{false, true} {
			r := notifyRequest(input)
			r.Name = name
			if otherWorkspace {
				r.Context.WorkspaceID = "autre-espace"
			} else {
				r.Context.TaskID = "autre-tache"
			}
			out, err := p.InvokeAgentTool(t.Context(), r)
			require.NoError(t, err)
			require.Equal(t, "not_found", out.StructuredContent["code"])
		}
	}
	before := len(s.api.messages())
	require.Equal(t, "delivered", callFeedback(t, p, ackFeedbackTool, input).StructuredContent["status"])
	require.Equal(t, true, callFeedback(t, p, ackFeedbackTool, input).StructuredContent["duplicate"])
	require.Len(t, s.api.messages(), before+1)
	require.Equal(t, "acknowledged", callFeedback(t, p, readFeedbackTool, input).StructuredContent["state"])
}

func TestSmokeSim_FeedbackWakeOnce(t *testing.T) {
	s := newSmokeSim(t)
	s.bot.cfg.FeedbackWake = true
	var calls []feedbackWakeCall
	s.host.sendMessage = func(_ context.Context, taskID, sessionID, text string) (*pluginsdk.MessageDispatch, error) {
		calls = append(calls, feedbackWakeCall{taskID, sessionID, text})
		return &pluginsdk.MessageDispatch{SessionID: sessionID, Status: "sent"}, nil
	}
	id, _ := requestWakeFeedback(t, s.bot, true, "sess-1")
	msg := s.lastMessage()
	first, second := msg.ReplyMarkup.InlineKeyboard[1][0], msg.ReplyMarkup.InlineKeyboard[2][0]
	require.Equal(t, "Avis enregistré (consultatif).", s.press(1, &msg, 42, first.CallbackData))
	require.Contains(t, s.press(2, &msg, 42, second.CallbackData), "déjà été enregistrée")
	s.bot.feedbackWakes.Wait()
	require.Equal(t, []feedbackWakeCall{{"task-1", "sess-1", expectedFeedbackWakeMessage(id)}}, calls)
	read := callFeedback(t, feedbackPlugin(s.bot), readFeedbackTool, map[string]any{"request_id": id}).StructuredContent
	require.Equal(t, "answered", read["state"])
	require.Equal(t, "Premier", read["answer"].(map[string]any)["option_label"])
}

func TestSmokeSim_B03_B06_B07_ExpirationEtReponsesLibres(t *testing.T) {
	s := newSmokeSim(t)
	p := feedbackPlugin(s.bot)
	first := callFeedback(t, p, requestFeedbackTool, feedbackRequestArgs("code")).StructuredContent
	s.api.queueFault("sendMessage", fakeBotFault{status: http.StatusBadRequest})
	s.api.queueFault("sendMessage", fakeBotFault{status: http.StatusBadRequest})
	second := callFeedback(t, p, requestFeedbackTool, feedbackRequestArgs("reponse")).StructuredContent
	message := s.lastMessage()
	require.Empty(t, message.ReplyMarkup.InlineKeyboard)
	s.command(1, first["reply_code"].(string)+" Un avis par code")
	reply := privateText(2, 42, "Un avis en réponse")
	reply.Message.ReplyToMessage = &message
	s.poll(reply)
	require.Contains(t, s.lastMessage().Text, "avis consultatif")
	for _, tc := range []struct {
		request map[string]any
		text    string
	}{{first, "Un avis par code"}, {second, "Un avis en réponse"}} {
		read := callFeedback(t, p, readFeedbackTool, map[string]any{"request_id": tc.request["request_id"]}).StructuredContent
		require.Equal(t, "answered", read["state"])
		require.Equal(t, tc.text, read["answer"].(map[string]any)["text"])
	}
	require.Contains(t, s.command(3, "AAAAAA Sans demande").Text, "Réponse non associée")
	unknown := privateText(4, 42, "Réponse inconnue")
	unknown.Message.ReplyToMessage = &tgMessage{MessageID: 999}
	s.poll(unknown)
	require.Contains(t, s.lastMessage().Text, "Réponse non associée")

	args := feedbackRequestArgs("expiration")
	args["expires_in_hours"] = 1.0
	expiring := callFeedback(t, p, requestFeedbackTool, args).StructuredContent
	expiringMsg := s.lastMessage()
	expiringCode := expiring["reply_code"].(string) + " Après expiration"
	before := len(s.api.messages())
	group := privateText(6, 42, expiringCode)
	group.Message.Chat.Type = "group"
	s.poll(privateText(5, 99, expiringCode), group)
	require.Len(t, s.api.messages(), before)
	s.clock.advance(time.Hour + time.Second)
	require.Contains(t, s.press(7, &expiringMsg, 42, expiringMsg.ReplyMarkup.InlineKeyboard[1][0].CallbackData), "a expiré")
	require.Contains(t, s.command(8, expiringCode).Text, "Réponse non associée")
	require.Equal(t, "expired", callFeedback(t, p, readFeedbackTool, map[string]any{"request_id": expiring["request_id"]}).StructuredContent["state"])
}

func TestSmokeSim_C02_C03_C04_C05_C06_ProjetEtAide(t *testing.T) {
	s := newSmokeSim(t)
	parent := "task-1"
	s.host.data().tasks[1].ParentID = &parent
	s.host.setPending(permission("avis", "task-1", "Permission factice"))
	s.host.addTask(pluginsdk.Task{ID: "revision", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-review"})
	s.host.addTask(pluginsdk.Task{ID: "cloturee", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-done"})
	p := feedbackPlugin(s.bot)
	feedback := callFeedback(t, p, requestFeedbackTool, feedbackRequestArgs("en-attente")).StructuredContent
	project := s.command(1, "/projet")
	for _, want := range []string{"Backlog 1 · Review 1 · Done 1", "Fix login (Backlog)", "En attente d’une action humaine : 1",
		feedback["reply_code"].(string)} {
		require.Contains(t, project.Text, want)
	}
	require.Equal(t, testBase, project.ReplyMarkup.InlineKeyboard[0][0].URL)
	require.Equal(t, testBase+"/needs-you-inbox", project.ReplyMarkup.InlineKeyboard[1][0].URL)
	require.Equal(t, testBase+"/t/task-1", project.ReplyMarkup.InlineKeyboard[2][0].URL)

	s.bot.cfg.KandevURL = ""
	without := s.command(2, "/projet")
	require.Contains(t, without.Text, "Lien Kandev non configuré.")
	require.Empty(t, without.ReplyMarkup.InlineKeyboard)
	before := len(s.api.messages())
	group := privateText(4, 42, "/projet")
	group.Message.Chat.Type = "group"
	s.poll(privateText(3, 99, "/projet"), group)
	require.Len(t, s.api.messages(), before)
	require.Contains(t, s.command(5, "/aide").Text, "Réveil")
	require.Contains(t, s.command(6, "/help").Text, "Réveil")
}

func TestSmokeSim_Transport(t *testing.T) {
	s := newSmokeSim(t)
	ctx := t.Context()
	s.api.queueFault("sendMessage", fakeBotFault{status: http.StatusTooManyRequests, retryAfter: 3})
	require.Contains(t, s.command(1, "/aide").Text, "/status")
	require.Equal(t, []time.Duration{3 * time.Second}, s.clock.sleeps())
	require.Equal(t, []string{"getUpdates", "sendMessage", "sendMessage"}, s.api.methods())

	offset := int64(2)
	s.api.queueFault("getUpdates", fakeBotFault{status: http.StatusServiceUnavailable})
	next, err := s.bot.pollOnce(ctx, offset)
	require.Equal(t, offset, next)
	var apiError *telegramAPIError
	require.ErrorAs(t, err, &apiError)
	require.Equal(t, http.StatusServiceUnavailable, apiError.Code)

	s.api.queueFault("getUpdates", fakeBotFault{disconnect: true})
	next, err = s.bot.pollOnce(ctx, offset)
	require.Equal(t, offset, next)
	require.ErrorContains(t, err, "request failed")
	require.NotContains(t, err.Error(), testToken)

	started := make(chan struct{})
	s.client.http.Timeout = time.Second
	s.api.queueFault("getUpdates", fakeBotFault{waitForCancel: started})
	next, err = s.bot.pollOnce(ctx, offset)
	require.Equal(t, offset, next)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	select {
	case <-started:
	default:
		t.Fatal("timeout happened before reaching the fake API")
	}
	s.client.http.Timeout = 0
	require.Contains(t, s.command(2, "/aide").Text, "/status")
}

func TestSmokeSim_A09_Rafale(t *testing.T) {
	s := newSmokeSim(t)
	s.bot.cfg.AlertColumnMoves = true
	p := feedbackPlugin(s.bot)
	for _, state := range []string{"COMPLETED", "FAILED", "REVIEW"} {
		require.NoError(t, p.OnEvent(t.Context(), &pluginsdk.Event{EventType: eventTaskStateChanged,
			Payload: stateChanged("task-1", "IN_PROGRESS", state, "date-factice")}))
	}
	require.NoError(t, p.OnEvent(t.Context(), &pluginsdk.Event{EventType: eventTaskMoved,
		Payload: moved("task-1", "step-backlog", "step-review", "transition-factice")}))
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 1)
	for _, want := range []string{"4 mises à jour Kandev", "Terminée : Fix login", "Échec : Fix login", "En attente de revue", "Backlog vers Review"} {
		require.Contains(t, s.lastMessage().Text, want)
	}
}

func TestSmokeSim_C03_ProjetTronque(t *testing.T) {
	s := newSmokeSim(t)
	for i := range 70 {
		step := fmt.Sprintf("step-%d", i)
		s.host.data().steps["wf-1"] = append(s.host.data().steps["wf-1"], pluginsdk.WorkflowStep{
			ID: step, Name: strings.Repeat("🧪", 80), Position: int32(i + 4),
		})
		s.host.addTask(pluginsdk.Task{ID: fmt.Sprint(i), WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: step})
	}
	text := s.command(1, "/projet").Text
	require.LessOrEqual(t, len(utf16.Encode([]rune(text))), 4096)
	require.Contains(t, text, "message tronqué")
	require.Contains(t, text, testBase)
}

func newHumanSmokeSim(t *testing.T) *smokeSim {
	t.Helper()
	s := newSmokeSim(t)
	cfg, err := loadConfig(nil)
	require.NoError(t, err)
	s.bot.cfg.AlertHumanSteps = cfg.AlertHumanSteps
	s.bot.cfg.AlertColumnMoves = cfg.AlertColumnMoves
	s.bot.cfg.HumanSteps = cfg.HumanSteps
	s.host.data().steps = humanAlertSteps()
	s.humanEvent(eventTaskCreated, taskEvent("task-1", "agent", "TODO", "t1"))
	return s
}

func (s *smokeSim) humanEvent(event string, payload map[string]any) {
	s.t.Helper()
	p := feedbackPlugin(s.bot)
	require.NoError(s.t, p.OnEvent(s.t.Context(), &pluginsdk.Event{EventType: event, Payload: payload}))
}

func TestSmokeSim_HumanStepPositive(t *testing.T) {
	for _, tc := range []struct{ step, name, action string }{
		{"validation", "Validation humaine", "lire le rapport final dans Kandev et décider"},
		{"merge", "Validation de fusion", "vérifier la PR, fusionner ou refuser vous-même sur GitHub"},
		{"blocked", "Bloqué", "lire la cause du blocage dans le plan Kandev"},
		{"product", "Validation produit", "valider ou refuser le produit dans Kandev"},
	} {
		t.Run(tc.step, func(t *testing.T) {
			s := newHumanSmokeSim(t)
			s.humanEvent(eventTaskMoved, moved("task-1", "agent", tc.step, "tr-1"))
			s.humanEvent(eventTaskUpdated, taskEvent("task-1", tc.step, "REVIEW", "t2"))
			s.bot.flushAlerts(t.Context())
			require.Len(t, s.api.messages(), 1)
			msg := s.lastMessage()
			require.Contains(t, msg.Text, "Intervention requise")
			require.Contains(t, msg.Text, "Colonne « "+tc.name+" ». Action : "+tc.action)
			require.Equal(t, []tgInlineButton{{Text: "Ouvrir la tâche", URL: testBase + "/t/task-1"}}, msg.ReplyMarkup.InlineKeyboard[0])
		})
	}
}

func TestSmokeSim_HumanStepNegativeAgentSteps(t *testing.T) {
	s := newHumanSmokeSim(t)
	for _, step := range []string{"ci", "publication", "agent", "done"} {
		s.humanEvent(eventTaskUpdated, taskEvent("task-1", step, "IN_PROGRESS", step))
	}
	s.bot.flushAlerts(t.Context())
	require.Empty(t, s.api.messages())
}

func TestSmokeSim_HumanStepRestart(t *testing.T) {
	s := newHumanSmokeSim(t)
	payload := taskEvent("task-1", "validation", "REVIEW", "t2")
	s.humanEvent(eventTaskUpdated, payload)
	s.restart()
	s.humanEvent(eventTaskUpdated, payload)
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 1)

	s.restart()
	s.humanEvent(eventTaskUpdated, payload)
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 1)
}

func TestSmokeSim_HumanStepRetry(t *testing.T) {
	s := newHumanSmokeSim(t)
	s.api.queueFault("sendMessage", fakeBotFault{status: http.StatusTooManyRequests})
	s.humanEvent(eventTaskUpdated, taskEvent("task-1", "blocked", "REVIEW", "t2"))
	s.bot.flushAlerts(t.Context())
	require.Empty(t, s.api.messages())

	s.clock.advance(reconcileInterval)
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 1)
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 1)
}

func TestSmokeSim_HumanStepReviewDedup(t *testing.T) {
	s := newHumanSmokeSim(t)
	s.bot.cfg.AlertReview = true
	s.bot.cfg.AlertColumnMoves = true
	s.humanEvent(eventTaskStateChanged, stateChanged("task-1", "IN_PROGRESS", "REVIEW", "t2"))
	s.humanEvent(eventTaskUpdated, taskEvent("task-1", "validation", "REVIEW", "t3"))
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 1)
	text := s.lastMessage().Text
	require.Contains(t, text, "Intervention requise")
	require.NotContains(t, text, "En attente de revue")
	require.NotContains(t, text, "Changement de colonne")
}

func TestSmokeSim_HumanStepReviewOutOfOrder(t *testing.T) {
	s := newHumanSmokeSim(t)
	s.bot.cfg.AlertReview = true
	s.humanEvent(eventTaskUpdated, taskEvent("task-1", "validation", "REVIEW", "t2"))
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 1)
	require.Contains(t, s.lastMessage().Text, "Intervention requise")

	s.host.data().tasks[0].WorkflowStepID = "agent"
	s.host.data().tasks[0].State = "REVIEW"
	review := stateChanged("task-1", "IN_PROGRESS", "REVIEW", "t3")
	review["workflow_step_id"], review["workflow_id"] = "agent", "wf-1"
	s.humanEvent(eventTaskStateChanged, review)
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 2, "one review delivered before the column update")
	require.Contains(t, s.lastMessage().Text, "En attente de revue")
	require.Equal(t, testBase+"/t/task-1", s.lastMessage().ReplyMarkup.InlineKeyboard[0][0].URL)

	s.humanEvent(eventTaskUpdated, taskEvent("task-1", "agent", "REVIEW", "t3"))
	s.humanEvent(eventTaskStateChanged, review)
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 2)
}

func TestSmokeSim_HumanStepColumnMovesOff(t *testing.T) {
	s := newHumanSmokeSim(t)
	s.humanEvent(eventTaskMoved, moved("task-1", "agent", "ci", "tr-1"))
	s.humanEvent(eventTaskMoved, moved("task-1", "ci", "blocked", "tr-2"))
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 1)
	require.Contains(t, s.lastMessage().Text, "Intervention requise")
	require.NotContains(t, s.lastMessage().Text, "Changement de colonne")
}

func TestSmokeSim_HumanStepOfficialInteraction(t *testing.T) {
	s := newHumanSmokeSim(t)
	s.host.setPending(permission("permission-factice", "task-1", "Action factice"))
	s.humanEvent(eventPendingActionChanged, nil)
	s.bot.flushAlerts(t.Context())
	require.Len(t, s.api.messages(), 1)
	msg := s.lastMessage()
	require.Contains(t, msg.Text, "Action : répondre dans Kandev.")
	require.Equal(t, [][]tgInlineButton{
		{{Text: "Ouvrir la tâche", URL: testBase + "/t/task-1"}},
		{{Text: "Actualiser", CallbackData: "r:task-1"}, {Text: "Muter", CallbackData: "m:task-1"}},
	}, msg.ReplyMarkup.InlineKeyboard)
}
