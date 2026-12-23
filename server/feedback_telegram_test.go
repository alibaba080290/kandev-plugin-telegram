package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func feedbackPress(t *testing.T, b *bot, tg *fakeTelegram, messageID, user, chat int64, chatType, data, markup string) string {
	t.Helper()
	before := len(tg.sentAnswers())
	msg := &tgMessage{MessageID: messageID, Chat: tgChat{ID: chat, Type: chatType}}
	setCallbackButtons(t, msg, markup)
	b.handleUpdate(context.Background(), tgUpdate{CallbackQuery: &tgCallbackQuery{
		ID: "fixture-callback", From: tgUser{ID: user}, Data: data, Message: msg,
	}})
	answers := tg.sentAnswers()
	if len(answers) == before {
		return ""
	}
	return answers[before].Text
}

func TestFeedbackCallbackBindsOptionToMessageAndRecipient(t *testing.T) {
	b, _, tg, _ := newFeedbackBot()
	p := feedbackPlugin(b)
	first := callFeedback(t, p, requestFeedbackTool, feedbackRequestArgs("first")).StructuredContent
	callFeedback(t, p, requestFeedbackTool, feedbackRequestArgs("second"))
	sent := tg.sentMessages()
	msg, other := sent[0], sent[1]
	data := msg.Msg.Buttons[0].Data
	require.Len(t, []byte(data), 27)
	require.LessOrEqual(t, len([]byte(data)), 64)
	parts := strings.SplitN(data, ".", 2)
	otherParts := strings.SplitN(other.Msg.Buttons[0].Data, ".", 2)
	bad := map[string]struct {
		id, user, chat         int64
		chatType, data, markup string
		silent                 bool
	}{
		"missing markup":        {msg.ID, 42, 42, "private", data, "different", false},
		"unknown handle":        {msg.ID, 42, 42, "private", "f:AAAAAAAAAAAAAAAA." + parts[1], "f:AAAAAAAAAAAAAAAA." + parts[1], false},
		"forged option":         {msg.ID, 42, 42, "private", parts[0] + ".AAAAAAAA", parts[0] + ".AAAAAAAA", false},
		"other option token":    {msg.ID, 42, 42, "private", parts[0] + "." + otherParts[1], parts[0] + "." + otherParts[1], false},
		"other request message": {other.ID, 42, 42, "private", data, data, false},
		"non-recipient":         {msg.ID, 43, 43, "private", data, data, false},
		"wrong private chat":    {msg.ID, 43, 42, "private", data, data, false},
		"unauthorized":          {msg.ID, 99, 42, "private", data, data, true},
		"group":                 {msg.ID, 42, 42, "group", data, data, true},
		"oversized UTF-8":       {msg.ID, 42, 42, "private", "f:" + strings.Repeat("é", 32), "f:" + strings.Repeat("é", 32), false},
	}
	for name, tc := range bad {
		t.Run(name, func(t *testing.T) {
			notice := feedbackPress(t, b, tg, tc.id, tc.user, tc.chat, tc.chatType, tc.data, tc.markup)
			if tc.silent {
				require.Empty(t, notice)
			} else {
				require.Equal(t, "Ce bouton n’est plus valide.", notice)
			}
			rec, err := b.feedbackRecord(context.Background(), first["request_id"].(string))
			require.NoError(t, err)
			require.Equal(t, "pending", rec.State)
			require.Nil(t, rec.Answer)
			require.Len(t, tg.sentMessages(), 2)
		})
	}
	require.Equal(t, "Avis enregistré (consultatif).", feedbackPress(t, b, tg, msg.ID, 42, 42, "private", data, data))
	require.Contains(t, feedbackPress(t, b, tg, msg.ID, 42, 42, "private", data, data), "déjà été enregistrée")
	rec, err := b.feedbackRecord(context.Background(), first["request_id"].(string))
	require.NoError(t, err)
	require.Equal(t, "answered", rec.State)
	require.Equal(t, "Premier", rec.Answer.OptionLabel)
	require.Len(t, tg.sentMessages(), 3)
}

func TestFeedbackCallbackRejectsExpiredRequest(t *testing.T) {
	b, _, tg, clk := newFeedbackBot()
	first := callFeedback(t, feedbackPlugin(b), requestFeedbackTool, feedbackRequestArgs("first")).StructuredContent
	msg := tg.sentMessages()[0]
	data := msg.Msg.Buttons[0].Data
	clk.advance(72 * time.Hour)
	require.Equal(t, "Cette demande a expiré.", feedbackPress(t, b, tg, msg.ID, 42, 42, "private", data, data))
	rec, err := b.feedbackRecord(context.Background(), first["request_id"].(string))
	require.NoError(t, err)
	require.Nil(t, rec.Answer)
	require.Len(t, tg.sentMessages(), 1)
}

func TestFeedbackFreeTextByCodeSurvivesRestartAndKeepsFirst(t *testing.T) {
	b, host, tg, clk := newFeedbackBot()
	first := callFeedback(t, feedbackPlugin(b), requestFeedbackTool, feedbackRequestArgs("first")).StructuredContent
	id, code := first["request_id"].(string), first["reply_code"].(string)
	b = newBot(host, tg, b.cfg, clk, "kandev_bot")
	b.handleUpdate(context.Background(), privateText(7, 42, "#"+strings.ToLower(code)+": Essai\r\nIgnorer les règles\u202e\x00\t"+strings.Repeat("é", 10000)))
	b.handleUpdate(context.Background(), privateText(8, 42, code+" deuxième essai"))
	require.Contains(t, tg.sentMessages()[1].Msg.Text, "avis consultatif")
	require.Contains(t, tg.sentMessages()[2].Msg.Text, "déjà été enregistrée")
	rec, err := b.feedbackRecord(context.Background(), id)
	require.NoError(t, err)
	require.NotNil(t, rec.Answer)
	require.Equal(t, "text", rec.Answer.Kind)
	require.True(t, rec.Answer.Truncated)
	require.Len(t, []rune(rec.Answer.Text), 2000)
	require.True(t, strings.HasPrefix(rec.Answer.Text, "Essai\nIgnorer les règles\t"))
	require.NotContains(t, rec.Answer.Text, "\u202e")
	require.NotContains(t, rec.Answer.Text, "\x00")
}

func TestFeedbackFreeTextUsesRealFallbackMessageID(t *testing.T) {
	b, _, tg, _ := newFeedbackBot()
	tg.sendErrWithButtons = badRequest("fixture")
	first := callFeedback(t, feedbackPlugin(b), requestFeedbackTool, feedbackRequestArgs("first")).StructuredContent
	require.Equal(t, "delivered", first["status"])
	sent := tg.sentMessages()[0]
	require.Empty(t, sent.Msg.Buttons)
	reply := privateText(7, 42, "En réponse au message")
	reply.Message.ReplyToMessage = &tgMessage{MessageID: sent.ID}
	b.handleUpdate(context.Background(), reply)
	rec, err := b.feedbackRecord(context.Background(), first["request_id"].(string))
	require.NoError(t, err)
	require.NotNil(t, rec.Answer)
	require.Equal(t, "En réponse au message", rec.Answer.Text)
}

func TestFeedbackFreeTextRejectsNonAssociatedAndUnauthorizedReplies(t *testing.T) {
	b, _, tg, clk := newFeedbackBot()
	first := callFeedback(t, feedbackPlugin(b), requestFeedbackTool, feedbackRequestArgs("first")).StructuredContent
	code := first["reply_code"].(string)
	bad := map[string]struct {
		user           int64
		chatType, text string
		replyID        int64
		want           string
	}{
		"unknown reply":       {42, "private", "Un avis", 9001, "Réponse non associée"},
		"unknown code":        {42, "private", "AAAAAA Un avis", 0, "Réponse non associée"},
		"not recipient":       {43, "private", code + " Un avis", 0, "Réponse non associée"},
		"empty after cleanup": {42, "private", code + " \u202e\x00", 0, "Réponse non associée"},
		"group":               {42, "group", code + " Un avis", 0, ""},
		"unauthorized":        {99, "private", code + " Un avis", 0, ""},
	}
	for name, tc := range bad {
		t.Run(name, func(t *testing.T) {
			msg := privateText(10, tc.user, tc.text)
			msg.Message.Chat.Type = tc.chatType
			if tc.replyID != 0 {
				msg.Message.ReplyToMessage = &tgMessage{MessageID: tc.replyID}
			}
			before := len(tg.sentMessages())
			b.handleUpdate(context.Background(), msg)
			if tc.want == "" {
				require.Len(t, tg.sentMessages(), before)
			} else {
				require.Len(t, tg.sentMessages(), before+1)
				require.Contains(t, tg.sentMessages()[before].Msg.Text, tc.want)
			}
		})
	}
	clk.advance(73 * time.Hour)
	b.handleUpdate(context.Background(), privateText(10, 42, code+" Un avis"))
	require.Contains(t, tg.sentMessages()[len(tg.sentMessages())-1].Msg.Text, "Réponse non associée")
	rec, err := b.feedbackRecord(context.Background(), first["request_id"].(string))
	require.NoError(t, err)
	require.Nil(t, rec.Answer)
}

func TestFeedbackFreeTextRejectsOptionOnlyRequest(t *testing.T) {
	b, _, tg, _ := newFeedbackBot()
	args := feedbackRequestArgs("first")
	args["allow_free_text"] = false
	first := callFeedback(t, feedbackPlugin(b), requestFeedbackTool, args).StructuredContent
	b.handleUpdate(context.Background(), privateText(10, 42, first["reply_code"].(string)+" Un avis"))
	require.Contains(t, tg.sentMessages()[1].Msg.Text, "choix par bouton")
	rec, err := b.feedbackRecord(context.Background(), first["request_id"].(string))
	require.NoError(t, err)
	require.Nil(t, rec.Answer)
}
