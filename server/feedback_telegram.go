package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

const feedbackAdvisoryNotice = "Cet avis est uniquement consultatif. Il ne vaut ni décision, ni approbation, ni autorisation. Les décisions officielles se prennent dans Kandev."

func (b *bot) feedbackTaskTitle(ctx context.Context, taskID string) string {
	if task, err := b.host.Tasks().Get(ctx, taskID); err == nil && task != nil && task.Title != "" {
		return truncateRunes(firstLine(task.Title), maxTitleRunes)
	}
	return untitledTask
}

func (b *bot) feedbackPrompt(ctx context.Context, rec *feedbackRecord) outMessage {
	title := b.feedbackTaskTitle(ctx, rec.TaskID)
	var text strings.Builder
	fmt.Fprintf(&text, "Avis consultatif demandé par un agent\nTâche : %s\n\n%s", title, rec.Question)
	buttons := openTaskButtons(taskURL(b.cfg.KandevURL, rec.TaskID))
	if len(rec.Options) > 0 {
		text.WriteString("\n\nOptions :")
		for i, option := range rec.Options {
			fmt.Fprintf(&text, "\n%d. %s", i+1, option.Label)
			buttons = append(buttons, linkButton{Text: option.Label, Data: "f:" + rec.Handle + "." + option.Token})
		}
	}
	if rec.AllowFreeText {
		fmt.Fprintf(&text, "\n\nRéponse libre : répondez à ce message ou envoyez « %s votre avis ».", rec.Code)
	}
	zone := b.cfg.TaskTimezone
	if zone == nil {
		zone = time.UTC
	}
	footer := fmt.Sprintf("\n\nCode de la demande : %s · Expire le %s\n\n%s",
		rec.Code, rec.ExpiresAt.In(zone).Format("02/01/2006 à 15:04 MST"), feedbackAdvisoryNotice)
	return outMessage{Text: capMessageWithFooter(text.String(), footer), Buttons: buttons, SeparateActionRows: true}
}

func (b *bot) deliverFeedback(ctx context.Context, rec *feedbackRecord) map[string]any {
	msg := b.feedbackPrompt(ctx, rec)
	var delivered, failed, uncertain []any
	for _, user := range rec.Recipients {
		id, _, err := b.sendWithFallbackID(ctx, user, msg, 0)
		var apiErr *telegramAPIError
		switch {
		case err == nil:
			rec.Messages = append(rec.Messages, feedbackMessage{UserID: user, MessageID: id})
			delivered = append(delivered, user)
		case errors.As(err, &apiErr):
			failed = append(failed, user)
		default:
			uncertain = append(uncertain, user)
		}
	}
	status, code, detail := notifyDelivered, "ok", "Consultative request sent."
	switch {
	case len(uncertain) > 0:
		status, code, detail = notifyUncertain, "unconfirmed", "Telegram did not confirm every message. Check Telegram before using a new key."
	case len(delivered) > 0 && len(failed) > 0:
		status, code, detail = notifyPartial, "some_failed", "Telegram refused the request for some recipients."
	case len(failed) > 0:
		status, code, detail = notifyFailed, "telegram_refused", "Telegram refused the request for every recipient."
		rec.State, rec.TerminalAt = "failed", b.clock.Now().UTC()
	}
	rec.Delivery = status
	return map[string]any{
		"status": status, "code": code, "detail": detail, "duplicate": false,
		"delivered_to": orEmpty(delivered), "failed_for": orEmpty(failed), "uncertain_for": orEmpty(uncertain),
	}
}

const (
	invalidFeedbackButton = "Ce bouton n’est plus valide."
	feedbackSaved         = "Merci, votre avis consultatif a été transmis à l’agent. Il ne vaut pas décision."
	feedbackUnavailable   = "Impossible d’enregistrer votre avis pour le moment. Réessayez plus tard."
)

var feedbackCallbackPattern = regexp.MustCompile(`^f:([A-Za-z0-9_-]{16})\.([A-Za-z0-9_-]{8})$`)

func (e feedbackEntry) hasMessage(user, id int64) bool {
	return id > 0 && slices.Contains(e.Messages, feedbackMessage{UserID: user, MessageID: id})
}

func (b *bot) feedbackCallback(ctx context.Context, q *tgCallbackQuery) string {
	msg := q.Message
	if len(q.Data) > maxCallbackBytes || msg.Chat.ID != q.From.ID || !msg.hasCallback(q.Data) {
		return invalidFeedbackButton
	}
	parts := feedbackCallbackPattern.FindStringSubmatch(q.Data)
	if parts == nil {
		return invalidFeedbackButton
	}
	notice, saved := b.recordFeedbackButton(ctx, msg, parts[1], parts[2])
	if saved {
		b.sendFeedbackReply(ctx, msg, feedbackSaved)
	}
	return notice
}

func (b *bot) recordFeedbackButton(ctx context.Context, msg *tgMessage, handle, token string) (string, bool) {
	b.feedbackMu.Lock()
	defer b.feedbackMu.Unlock()
	idx, err := b.loadFeedbackIndex(ctx)
	if err != nil {
		return feedbackUnavailable, false
	}
	i := slices.IndexFunc(idx, func(e feedbackEntry) bool { return !e.Retiring && e.Handle == handle })
	if i < 0 {
		return invalidFeedbackButton, false
	}
	rec, err := b.feedbackRecord(ctx, idx[i].ID)
	if err != nil {
		return feedbackUnavailable, false
	}
	if rec == nil || !rec.hasMessage(msg.Chat.ID, msg.MessageID) || !containsID(rec.Recipients, msg.Chat.ID) {
		return invalidFeedbackButton, false
	}
	option := slices.IndexFunc(rec.Options, func(o feedbackOption) bool { return o.Token == token })
	if option < 0 {
		return invalidFeedbackButton, false
	}
	if notice := feedbackResponseRejection(rec, b.clock.Now()); notice != "" {
		return notice, false
	}
	answer := feedbackAnswer{Kind: "option", OptionIndex: option + 1, OptionLabel: rec.Options[option].Label, AnsweredBy: msg.Chat.ID}
	if !b.saveFeedbackAnswer(ctx, idx, rec, answer) {
		return feedbackUnavailable, false
	}
	return "Avis enregistré (consultatif).", true
}

func feedbackResponseRejection(rec *feedbackRecord, now time.Time) string {
	switch rec.stateAt(now) {
	case "pending":
		return ""
	case "expired":
		return "Cette demande a expiré."
	case "answered", "acknowledged":
		return "Une réponse a déjà été enregistrée pour cette demande. Rien n’a été modifié."
	default:
		return "Cette demande n’est plus ouverte."
	}
}

func (b *bot) saveFeedbackAnswer(ctx context.Context, idx feedbackIndex, rec *feedbackRecord, answer feedbackAnswer) bool {
	answer.ReceivedAt, answer.Untrusted = b.clock.Now().UTC(), true
	rec.Answer, rec.State, rec.TerminalAt = &answer, "answered", answer.ReceivedAt
	reserved := b.reserveFeedbackWake(rec)
	if err := b.updateFeedback(ctx, idx, rec); err != nil {
		return false
	}
	if reserved {
		b.wakeFeedbackAsync(ctx, rec)
	} else if rec.Wake == "skipped" {
		logFeedbackWake(rec.ID, rec.Wake, rec.WakeCode)
	}
	_, _ = b.prepareFeedbackIndex(ctx, false)
	return true
}

func (b *bot) sendFeedbackReply(ctx context.Context, msg *tgMessage, text string) {
	// Feedback confirmations never include reply text or upstream error details.
	_ = b.tg.SendMessage(ctx, msg.Chat.ID, outMessage{Text: text}, msg.MessageID)
}

const feedbackNoAssociation = "Réponse non associée. Citez le message de la demande ou commencez par son code. Rien n’a été enregistré."

var feedbackFreeCode = regexp.MustCompile(`^#?([A-Za-z2-9]{6})[ :\r\n]`)

func (b *bot) handleFeedbackText(ctx context.Context, msg *tgMessage) bool {
	if msg.Text == "" || msg.From.ID != msg.Chat.ID {
		return false
	}
	text := strings.TrimSpace(msg.Text)
	codeMatch := feedbackFreeCode.FindStringSubmatchIndex(text)
	if msg.ReplyToMessage == nil && codeMatch == nil {
		return false
	}
	notice := b.recordFeedbackText(ctx, msg, text, codeMatch)
	b.sendFeedbackReply(ctx, msg, notice)
	return true
}

func (b *bot) recordFeedbackText(ctx context.Context, msg *tgMessage, text string, codeMatch []int) string {
	b.feedbackMu.Lock()
	defer b.feedbackMu.Unlock()
	idx, err := b.loadFeedbackIndex(ctx)
	if err != nil {
		return feedbackUnavailable
	}
	var rec *feedbackRecord
	if msg.ReplyToMessage != nil {
		rec, err = b.feedbackByReply(ctx, idx, msg.Chat.ID, msg.ReplyToMessage.MessageID)
		if err != nil {
			return feedbackUnavailable
		}
	}
	if rec == nil && codeMatch != nil {
		code := strings.ToUpper(text[codeMatch[2]:codeMatch[3]])
		i := slices.IndexFunc(idx, func(e feedbackEntry) bool { return !e.Retiring && e.Code == code })
		if i >= 0 {
			rec, err = b.feedbackRecord(ctx, idx[i].ID)
			if err != nil {
				return feedbackUnavailable
			}
			if rec != nil && rec.stateAt(b.clock.Now()) == "expired" {
				return feedbackNoAssociation
			}
		}
		text = text[codeMatch[1]:]
	}
	if rec == nil || !containsID(rec.Recipients, msg.Chat.ID) {
		return feedbackNoAssociation
	}
	if notice := feedbackResponseRejection(rec, b.clock.Now()); notice != "" {
		return notice
	}
	if !rec.AllowFreeText {
		return "Cette demande attend un choix par bouton."
	}

	text, truncated := cleanFeedbackText(text)
	if text == "" {
		return feedbackNoAssociation
	}
	answer := feedbackAnswer{Kind: "text", Text: text, Truncated: truncated, AnsweredBy: msg.Chat.ID}
	if !b.saveFeedbackAnswer(ctx, idx, rec, answer) {
		return feedbackUnavailable
	}
	return feedbackSaved
}

func (b *bot) feedbackByReply(ctx context.Context, idx feedbackIndex, user, messageID int64) (*feedbackRecord, error) {
	if messageID <= 0 {
		return nil, nil
	}
	for _, entry := range idx {
		// If projection was interrupted after a confirmed send, the original
		// reservation has no messages. Read the authoritative record in that case.
		if entry.Retiring || (!entry.hasMessage(user, messageID) && len(entry.Messages) != 0) {
			continue
		}
		rec, err := b.feedbackRecord(ctx, entry.ID)
		if err != nil {
			return nil, err
		}
		if rec != nil && rec.hasMessage(user, messageID) {
			return rec, nil
		}
	}
	return nil, nil
}

func cleanFeedbackText(text string) (string, bool) {
	const maxRunes = 2000
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || (unicode.IsControl(r) && r != '\n' && r != '\t') {
			return -1
		}
		return r
	}, text))
	count := 0
	for i := range text {
		if count == maxRunes {
			return text[:i], true
		}
		count++
	}
	return text, false
}

func (b *bot) sendFeedbackAck(ctx context.Context, rec *feedbackRecord) (status, code, detail string) {
	user := rec.Answer.AnsweredBy
	if !b.cfg.isAllowed(user) {
		return notifyFailed, "recipient_not_allowed", "The respondent is no longer an allowed Telegram user."
	}
	title := b.feedbackTaskTitle(ctx, rec.TaskID)
	msg := outMessage{Text: fmt.Sprintf("L’agent a pris connaissance de votre avis consultatif (demande %s) sur la tâche « %s ».", rec.Code, title)}
	err := b.tg.SendMessage(ctx, user, msg, 0)
	if err == nil {
		return notifyDelivered, "ok", "Consultative feedback acknowledged."
	}
	var apiErr *telegramAPIError
	if errors.As(err, &apiErr) {
		return notifyFailed, "telegram_refused", "Telegram refused the acknowledgement."
	}
	return notifyUncertain, "unconfirmed", "Telegram did not confirm the acknowledgement."
}
