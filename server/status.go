package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/pkg/pluginsdk"
)

const (
	maxStatusLines  = 10
	statusTaskLimit = 50
)

// statusEntry is one /status line; At orders the list newest first.
type statusEntry struct {
	alert
	At    string
	Place string
}

// statusMessage lists running tasks and pending interactions. A source that
// fails is reported in the message instead of failing the whole reply.
func (b *bot) statusMessage(ctx context.Context) outMessage {
	var entries []statusEntry
	var notes []string
	waiting, running := 0, 0

	tasks, _, err := b.host.Tasks().List(ctx, pluginsdk.TaskFilter{States: []string{"IN_PROGRESS"}}, pluginsdk.Page{Limit: statusTaskLimit})
	if err != nil {
		notes = append(notes, "Impossible de consulter les tâches en cours.")
	}
	tasksByID := make(map[string]*pluginsdk.Task)
	for _, t := range tasks {
		tasksByID[t.ID] = &t
		title := t.Title
		if title == "" {
			title = untitledTask
		}
		entries = append(entries, statusEntry{alert: alert{Kind: alertRunning, TaskID: t.ID, TaskTitle: title}, At: t.UpdatedAt})
		running++
	}

	pending, err := b.pendingInteractions(ctx)
	if err != nil {
		notes = append(notes, "Impossible de consulter les demandes en attente.")
	}
	for _, in := range pending {
		entries = append(entries, statusEntry{alert: interactionAlert(in, untitledTask), At: in.CreatedAt})
		waiting++
	}

	entries = sortedStatus(entries)
	names := newTaskNames(b.host)
	for i := range entries[:min(len(entries), maxStatusLines)] {
		e := &entries[i]
		task, found := tasksByID[e.TaskID]
		if !found && e.TaskID != "" {
			task, _ = b.host.Tasks().Get(ctx, e.TaskID)
			tasksByID[e.TaskID] = task
		}
		if task == nil {
			continue
		}
		e.TaskTitle = taskLabel(task)
		workspace, workflow, column := names.place(ctx, *task)
		var place []string
		for _, name := range []string{workspace, workflow, column} {
			if name != "" {
				place = append(place, truncateRunes(firstLine(name), 50))
			}
		}
		e.Place = strings.Join(place, " · ")
	}

	extra := b.statusExtras(ctx)
	if len(entries) > 0 {
		return renderStatus(entries, waiting, running, b.cfg.KandevURL, append(notes, extra...)...)
	}
	msg := renderStatus(entries, waiting, running, b.cfg.KandevURL, notes...)
	if len(extra) > 0 {
		msg.Text = capMessage(msg.Text + "\n" + strings.Join(extra, "\n"))
	}
	return msg
}

// statusExtras notes what keeps alerts back: muted tasks and quiet hours.
func (b *bot) statusExtras(ctx context.Context) []string {
	var extra []string
	if muted, err := b.store.mutedTasks(ctx); err == nil && len(muted) > 0 {
		extra = append(extra, fmt.Sprintf("Tâches en sourdine : %d. Utilisez /unmute pour les afficher.", len(muted)))
	}
	if q := b.cfg.QuietHours; q.active(b.clock.Now()) {
		extra = append(extra, fmt.Sprintf("Les alertes sont différées jusqu’à %02d:%02d (heures calmes).", q.end/60, q.end%60))
	}
	return extra
}

func (b *bot) pendingInteractions(ctx context.Context) ([]pluginsdk.Interaction, error) {
	accessor, ok := pluginsdk.Interactions(b.host)
	if !ok {
		return nil, fmt.Errorf("host has no interactions API")
	}
	items, _, err := listPending(ctx, accessor, pluginsdk.InteractionFilter{})
	return items, err
}

func renderStatus(entries []statusEntry, waiting, running int, base string, notes ...string) outMessage {
	var inbox []linkButton
	var footer string
	if base != "" {
		link := inboxURL(base)
		inbox = []linkButton{{Text: "Ouvrir les demandes dans Kandev", URL: link}}
		footer = "Demandes dans Kandev : " + link
	}
	if len(entries) == 0 {
		text := "Aucune tâche en cours ni demande en attente."
		if len(notes) > 0 {
			text = strings.Join(notes, "\n")
		}
		return outMessage{Text: text, Buttons: inbox}
	}

	lines := []string{fmt.Sprintf("Demandes en attente : %d. Tâches en cours : %d.", waiting, running)}
	alerts := make([]alert, 0, len(entries))
	for i, e := range entries {
		if i == maxStatusLines {
			lines = append(lines, fmt.Sprintf("… et %d de plus", len(entries)-maxStatusLines))
			break
		}
		line := "- " + alertLabels[e.Kind] + " : " + truncateRunes(e.TaskTitle, maxTitleRunes)
		if e.Detail != "" {
			line += ". " + truncateRunes(e.Detail, maxDetailRunes)
		}
		if e.Place != "" {
			line += " (" + e.Place + ")"
		}
		lines = append(lines, line)
		alerts = append(alerts, e.alert)
	}
	lines = append(lines, notes...)

	buttons := taskButtons(alerts, base)
	if len(buttons) > maxButtons-1 {
		buttons = buttons[:maxButtons-1]
	}
	return outMessage{Text: capMessageWithFooter(strings.Join(lines, "\n"), footer), Buttons: append(buttons, inbox...)}
}

func sortedStatus(entries []statusEntry) []statusEntry {
	sorted := append([]statusEntry(nil), entries...)
	sort.SliceStable(sorted, func(i, j int) bool { return parseTime(sorted[i].At).After(parseTime(sorted[j].At)) })
	return sorted
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
