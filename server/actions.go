package main

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"

	"github.com/kandev/kandev/pkg/pluginsdk"
)

const (
	// Callback data is "<action>:<task id>"; Telegram allows 64 bytes and a
	// task id is a 36-byte UUID.
	actionMute       = "m"
	actionRefresh    = "r"
	maxCallbackBytes = 64

	stateKeyMuted = "muted_tasks"
	// mutedCap bounds the muted task list kept in Host state.
	mutedCap = 200

	taskSearchPageSize = 100
	taskSearchMaxPages = 5
	maxListedTasks     = 10
)

var callbackTaskID = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

func taskActions(taskID string) []linkButton {
	if len(actionMute)+1+len(taskID) > maxCallbackBytes || !callbackTaskID.MatchString(taskID) {
		log.Print("telegram: omitting task actions for an invalid callback id")
		return nil
	}
	return []linkButton{
		{Text: "Actualiser", Data: actionRefresh + ":" + taskID},
		{Text: "Muter", Data: actionMute + ":" + taskID},
	}
}

// handleCallback runs an action button press from an allowed user and always
// answers it, so the button stops spinning.
func (b *bot) handleCallback(ctx context.Context, q *tgCallbackQuery) {
	if q.Message == nil || !b.authorized(&q.From, &q.Message.Chat) {
		return
	}
	if strings.HasPrefix(q.Data, "f:") {
		notice := b.feedbackCallback(ctx, q)
		_ = b.tg.AnswerCallback(ctx, q.ID, notice)
		return
	}
	notice := b.runAction(ctx, q)
	if err := b.tg.AnswerCallback(ctx, q.ID, notice); err != nil && ctx.Err() == nil {
		log.Printf("telegram: answering a button: %v", err)
	}
}

func (b *bot) runAction(ctx context.Context, q *tgCallbackQuery) string {
	const invalidButton = "Ce bouton n’est plus valide."
	action, taskID, ok := strings.Cut(q.Data, ":")
	if ok && action == "d" {
		return "Le passage en Done se fait uniquement dans Kandev par Florent. Ce bouton n’est plus disponible."
	}
	if len(q.Data) > maxCallbackBytes || !ok || (action != actionMute && action != actionRefresh) ||
		!callbackTaskID.MatchString(taskID) || !q.Message.hasCallback(q.Data) {
		return invalidButton
	}
	task, err := b.host.Tasks().Get(ctx, taskID)
	if err != nil || task == nil || task.ID != taskID || task.IsEphemeral {
		return "Tâche introuvable ou inaccessible."
	}
	if action == actionRefresh {
		if err := b.reply(ctx, q.Message, b.describeTask(ctx, *task)); err != nil {
			return "Impossible d’envoyer la fiche actualisée."
		}
		return "Fiche actualisée."
	}
	// Leave room for the notice around a title containing supplementary characters.
	title := truncateRunes(taskLabel(task), 65)
	added, err := b.mute(ctx, taskID)
	switch {
	case err != nil:
		return "Impossible de mettre cette tâche en sourdine."
	case !added:
		return title + " est déjà en sourdine. Utilisez /unmute pour rétablir les alertes."
	default:
		return "Tâche mise en sourdine : " + title + ". Utilisez /unmute pour rétablir les alertes."
	}
}

func taskLabel(t *pluginsdk.Task) string {
	if t.Title != "" {
		return t.Title
	}
	return untitledTask
}

// mute adds taskID to the muted list; added is false when it was there.
func (b *bot) mute(ctx context.Context, taskID string) (bool, error) {
	b.mutedMu.Lock()
	defer b.mutedMu.Unlock()
	muted, err := b.store.mutedTasks(ctx)
	if err != nil {
		return false, err
	}
	if muted.has(taskID) {
		return false, nil
	}
	muted = append(muted, taskID)
	if len(muted) > mutedCap {
		muted = muted[len(muted)-mutedCap:]
	}
	return true, b.store.setMutedTasks(ctx, muted)
}

func (b *bot) unmute(ctx context.Context, taskIDs []string) error {
	b.mutedMu.Lock()
	defer b.mutedMu.Unlock()
	muted, err := b.store.mutedTasks(ctx)
	if err != nil {
		return err
	}
	drop := map[string]bool{}
	for _, id := range taskIDs {
		drop[id] = true
	}
	kept := muted[:0:0]
	for _, id := range muted {
		if !drop[id] {
			kept = append(kept, id)
		}
	}
	return b.store.setMutedTasks(ctx, kept)
}

type mutedList []string

func (m mutedList) has(taskID string) bool {
	for _, id := range m {
		if id == taskID {
			return true
		}
	}
	return false
}

func (s stateStore) mutedTasks(ctx context.Context) (mutedList, error) {
	value, err := s.get(ctx, stateKeyMuted)
	if err != nil {
		return nil, err
	}
	var muted mutedList
	items, _ := value["ids"].([]any)
	for _, raw := range items {
		if id, ok := raw.(string); ok && id != "" {
			muted = append(muted, id)
		}
	}
	return muted, nil
}

func (s stateStore) setMutedTasks(ctx context.Context, muted mutedList) error {
	items := make([]any, 0, len(muted))
	for _, id := range muted {
		items = append(items, id)
	}
	return s.set(ctx, stateKeyMuted, map[string]any{"ids": items})
}

// findTasks returns live tasks whose title holds every word of query,
// newest first, reading at most taskSearchMaxPages pages.
func (b *bot) findTasks(ctx context.Context, query string) ([]pluginsdk.Task, error) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil, nil
	}
	var found []pluginsdk.Task
	page := pluginsdk.Page{Limit: taskSearchPageSize}
	for i := 0; i < taskSearchMaxPages; i++ {
		tasks, info, err := b.host.Tasks().List(ctx, pluginsdk.TaskFilter{}, page)
		if err != nil {
			return nil, err
		}
		for _, t := range tasks {
			if t.IsEphemeral {
				continue
			}
			title := strings.ToLower(t.Title)
			match := true
			for _, w := range words {
				if !strings.Contains(title, w) {
					match = false
					break
				}
			}
			if match {
				found = append(found, t)
			}
		}
		if info == nil || !info.HasMore || info.NextCursor == "" {
			break
		}
		page.Cursor = info.NextCursor
	}
	return found, nil
}

const (
	taskUsage   = "Utilisation : /task <mots du titre>."
	muteUsage   = "Utilisation : /mute <mots du titre>. Vous pouvez aussi toucher Muter sur une alerte."
	noTaskMatch = "Aucune tâche correspondante. Chaque mot doit figurer dans le titre."
)

// taskCommand answers /task: one match in full, or a short list.
func (b *bot) taskCommand(ctx context.Context, query string) outMessage {
	if strings.TrimSpace(query) == "" {
		return outMessage{Text: taskUsage}
	}
	found, err := b.findTasks(ctx, query)
	if err != nil {
		return outMessage{Text: "Impossible de consulter les tâches."}
	}
	switch len(found) {
	case 0:
		return outMessage{Text: noTaskMatch}
	case 1:
		return b.describeTask(ctx, found[0])
	default:
		return taskList(found, "Plusieurs tâches correspondent. Précisez le titre.", b.cfg.KandevURL)
	}
}

func taskList(tasks []pluginsdk.Task, heading, base string) outMessage {
	lines := []string{heading}
	var buttons []linkButton
	for i, t := range tasks {
		if i == maxListedTasks {
			lines = append(lines, fmt.Sprintf("… et %d de plus", len(tasks)-maxListedTasks))
			break
		}
		line := "- " + truncateRunes(taskLabel(&t), maxTitleRunes)
		if t.State != "" {
			line += " (" + taskStateLabel(t.State) + ")"
		}
		lines = append(lines, line)
		if link := taskURL(base, t.ID); link != "" {
			buttons = append(buttons, linkButton{Text: truncateRunes(taskLabel(&t), maxButtonTextRunes), URL: link})
		}
	}
	return outMessage{Text: capMessage(strings.Join(lines, "\n")), Buttons: buttons}
}

// muteCommand answers /mute <words>: exactly one match is muted.
func (b *bot) muteCommand(ctx context.Context, query string) outMessage {
	if strings.TrimSpace(query) == "" {
		return outMessage{Text: muteUsage}
	}
	found, err := b.findTasks(ctx, query)
	if err != nil {
		return outMessage{Text: "Impossible de consulter les tâches."}
	}
	switch len(found) {
	case 0:
		return outMessage{Text: noTaskMatch}
	case 1:
		title := truncateRunes(taskLabel(&found[0]), maxTitleRunes)
		added, err := b.mute(ctx, found[0].ID)
		switch {
		case err != nil:
			return outMessage{Text: "Impossible de mettre cette tâche en sourdine."}
		case !added:
			return outMessage{Text: title + " est déjà en sourdine."}
		default:
			return outMessage{Text: "Tâche mise en sourdine : " + title + ". Utilisez /unmute pour rétablir les alertes."}
		}
	default:
		return taskList(found, "Plusieurs tâches correspondent. Précisez le titre pour en sélectionner une.", b.cfg.KandevURL)
	}
}

// unmuteCommand answers /unmute: without words it lists the muted tasks;
// with words it unmutes the muted tasks whose titles match; "all" clears it.
func (b *bot) unmuteCommand(ctx context.Context, query string) outMessage {
	muted, err := b.store.mutedTasks(ctx)
	if err != nil {
		return outMessage{Text: "Impossible de consulter les tâches en sourdine."}
	}
	if len(muted) == 0 {
		return outMessage{Text: "Aucune tâche en sourdine."}
	}
	tasks := b.mutedTaskDetails(ctx, muted)
	query = strings.TrimSpace(query)
	if query == "" {
		lines := []string{"Tâches en sourdine. Utilisez /unmute <mots du titre> ou /unmute all."}
		for i, t := range tasks {
			if i == maxListedTasks {
				lines = append(lines, fmt.Sprintf("… et %d de plus", len(tasks)-maxListedTasks))
				break
			}
			lines = append(lines, "- "+truncateRunes(taskLabel(&t), maxTitleRunes))
		}
		return outMessage{Text: capMessage(strings.Join(lines, "\n"))}
	}

	var ids []string
	if strings.EqualFold(query, "all") {
		ids = muted
	} else {
		words := strings.Fields(strings.ToLower(query))
		for _, t := range tasks {
			title := strings.ToLower(t.Title)
			match := true
			for _, w := range words {
				if !strings.Contains(title, w) {
					match = false
					break
				}
			}
			if match {
				ids = append(ids, t.ID)
			}
		}
	}
	if len(ids) == 0 {
		return outMessage{Text: "Aucune tâche en sourdine ne correspond. Utilisez /unmute pour les afficher."}
	}
	if err := b.unmute(ctx, ids); err != nil {
		return outMessage{Text: "Impossible de rétablir les alertes."}
	}
	if len(ids) == 1 {
		for _, t := range tasks {
			if t.ID == ids[0] {
				return outMessage{Text: "Alertes rétablies pour " + truncateRunes(taskLabel(&t), maxTitleRunes) + "."}
			}
		}
	}
	return outMessage{Text: fmt.Sprintf("Alertes rétablies pour %d tâches.", len(ids))}
}

// mutedTaskDetails reads each muted task; one that cannot be read is listed
// by id so it can still be unmuted with "all".
func (b *bot) mutedTaskDetails(ctx context.Context, muted mutedList) []pluginsdk.Task {
	tasks := make([]pluginsdk.Task, 0, len(muted))
	for _, id := range muted {
		if t, err := b.host.Tasks().Get(ctx, id); err == nil && t != nil {
			tasks = append(tasks, *t)
			continue
		}
		tasks = append(tasks, pluginsdk.Task{ID: id, Title: "Tâche inconnue " + id})
	}
	return tasks
}

// botCommands is the command menu Telegram shows when typing "/".
var botCommands = []tgBotCommand{
	{Command: "projet", Description: "Voir le point de supervision du projet"},
	{Command: "status", Description: "Voir les tâches en cours et les demandes en attente"},
	{Command: "task", Description: "Chercher une tâche par son titre"},
	{Command: "mute", Description: "Mettre les alertes d’une tâche en sourdine"},
	{Command: "unmute", Description: "Lister les tâches en sourdine ou rétablir leurs alertes"},
	{Command: "help", Description: "Afficher l’aide"},
	{Command: "aide", Description: "Afficher l’aide"},
}

// registerCommands sets the command menu. It is best effort.
func (b *bot) registerCommands(ctx context.Context) {
	if err := b.tg.SetCommands(ctx, botCommands); err != nil && ctx.Err() == nil {
		log.Printf("telegram: setting the command menu: %v", err)
	}
}
