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
	projectMaxWorkspaces = 5
	projectTaskPageSize  = 100
	projectTaskMaxPages  = 5
	projectMaxDetails    = 5
	projectMaxPilotLinks = 3
	projectUnknownColumn = "colonne inconnue"
)

func (b *bot) projectMessage(ctx context.Context) outMessage {
	now := b.clock.Now()
	base := b.cfg.KandevURL
	lines := []string{"Point projet · " + taskDate(now.Format(time.RFC3339), b.cfg.TaskTimezone)}
	columns := make(map[string]string)
	workspaceLines, tasks := b.projectWorkspaces(ctx, columns)
	lines = append(lines, workspaceLines...)

	var buttons []linkButton
	link := "Lien Kandev non configuré."
	if base != "" {
		link = "Consultez Kandev : " + base
		buttons = []linkButton{
			{Text: "Ouvrir Kandev", URL: base},
			{Text: "Ouvrir les demandes", URL: inboxURL(base)},
		}
	}
	pilotLines, pilotButtons := projectPilots(tasks, columns, base)
	lines = append(lines, pilotLines...)
	buttons = append(buttons, pilotButtons...)

	titles := make(map[string]string, len(tasks))
	for i := range tasks {
		titles[tasks[i].ID] = taskLabel(&tasks[i])
	}
	lines = append(lines, b.projectInteractions(ctx, titles)...)
	lines = append(lines, b.projectFeedback(ctx, now, titles)...)
	return outMessage{
		Text:    capMessageWithFooter(strings.Join(lines, "\n"), "\nRéveil : voir /aide.\n"+link),
		Buttons: buttons,
	}
}

func (b *bot) projectWorkspaces(ctx context.Context, columns map[string]string) ([]string, []pluginsdk.Task) {
	workspaces, info, err := b.host.Workspaces().List(ctx, pluginsdk.Page{Limit: topologyPageSize})
	if err != nil {
		return []string{"\nEspaces de travail : " + unavailable}, nil
	}
	if len(workspaces) == 0 && (info == nil || !info.HasMore) {
		return []string{"\nAucun espace de travail."}, nil
	}

	var lines []string
	var all []pluginsdk.Task
	for _, ws := range workspaces[:min(len(workspaces), projectMaxWorkspaces)] {
		lines = append(lines, "\n"+displayValue(ws.Name))
		tasks, complete, err := b.projectTasks(ctx, ws.ID)
		if err != nil {
			lines = append(lines, "Tâches : "+unavailable)
			continue
		}
		all = append(all, tasks...)
		if !complete {
			lines = append(lines, fmt.Sprintf("décompte partiel (au moins %d tâches)", len(tasks)))
		}
		if len(tasks) == 0 && complete {
			lines = append(lines, "Aucune tâche active.")
		} else if len(tasks) > 0 {
			lines = append(lines, b.projectWorkflowLines(ctx, ws.ID, tasks, columns)...)
		}
	}
	more := max(0, len(workspaces)-projectMaxWorkspaces)
	switch {
	case info != nil && info.HasMore:
		lines = append(lines, fmt.Sprintf("… et au moins %d autres espaces", more+1))
	case more > 0:
		lines = append(lines, fmt.Sprintf("… et %d autres espaces", more))
	}
	return lines, all
}

func (b *bot) projectTasks(ctx context.Context, workspaceID string) ([]pluginsdk.Task, bool, error) {
	filter := pluginsdk.TaskFilter{WorkspaceIDs: []string{workspaceID}}
	page := pluginsdk.Page{Limit: projectTaskPageSize}
	var tasks []pluginsdk.Task
	for range projectTaskMaxPages {
		items, info, err := b.host.Tasks().List(ctx, filter, page)
		if err != nil {
			return nil, false, err
		}
		tasks = append(tasks, items...)
		if info == nil || !info.HasMore {
			return tasks, true, nil
		}
		if info.NextCursor == "" || info.NextCursor == page.Cursor {
			break
		}
		page.Cursor = info.NextCursor
	}
	return tasks, false, nil
}

func (b *bot) projectWorkflowLines(ctx context.Context, workspaceID string, tasks []pluginsdk.Task, columns map[string]string) []string {
	var order []string
	counts := make(map[string]map[string]int)
	for _, task := range tasks {
		if counts[task.WorkflowID] == nil {
			order = append(order, task.WorkflowID)
			counts[task.WorkflowID] = make(map[string]int)
		}
		counts[task.WorkflowID][task.WorkflowStepID]++
	}

	var lines []string
	names := make(map[string]string)
	workflows, info, err := b.host.Workflows().List(ctx, workspaceID, pluginsdk.Page{Limit: topologyPageSize})
	if err != nil {
		lines = append(lines, "Workflows : "+unavailable)
	} else {
		for _, wf := range workflows {
			names[wf.ID] = wf.Name
		}
		if info != nil && info.HasMore {
			lines = append(lines, "Liste des workflows partielle.")
		}
	}
	for _, id := range order {
		name := "Workflow " + unavailable
		if names[id] != "" {
			name = displayValue(names[id])
		}
		countsByColumn, stepsAvailable := b.projectColumnCounts(ctx, id, counts[id], columns)
		lines = append(lines, name+" : "+strings.Join(countsByColumn, " · "))
		if !stepsAvailable {
			lines = append(lines, "Colonnes : "+unavailable)
		}
	}
	return lines
}

func (b *bot) projectColumnCounts(ctx context.Context, workflowID string, counts map[string]int, columns map[string]string) ([]string, bool) {
	var steps []pluginsdk.WorkflowStep
	var err error
	if workflowID != "" {
		steps, err = b.host.Workflows().ListSteps(ctx, workflowID)
	}
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].Position < steps[j].Position })
	var grouped []string
	for _, step := range steps {
		if count := counts[step.ID]; count > 0 && firstLine(step.Name) != "" {
			name := displayValue(step.Name)
			grouped = append(grouped, fmt.Sprintf("%s %d", name, count))
			columns[step.ID] = name
			delete(counts, step.ID)
		}
	}
	unknown := 0
	for _, count := range counts {
		unknown += count
	}
	if unknown > 0 {
		grouped = append(grouped, fmt.Sprintf("%s %d", projectUnknownColumn, unknown))
	}
	return grouped, err == nil
}

func projectPilots(tasks []pluginsdk.Task, columns map[string]string, base string) ([]string, []linkButton) {
	parents := make(map[string]bool)
	for _, task := range tasks {
		if task.ParentID != nil && *task.ParentID != "" {
			parents[*task.ParentID] = true
		}
	}
	lines := []string{"\nTâches pilotes repérées"}
	var buttons []linkButton
	for i := range tasks {
		task := &tasks[i]
		if !parents[task.ID] {
			continue
		}
		if len(lines) > projectMaxDetails {
			break
		}
		title := displayValue(taskLabel(task))
		column := columns[task.WorkflowStepID]
		if column == "" {
			column = projectUnknownColumn
		}
		lines = append(lines, "- "+title+" ("+column+")")
		if link := taskURL(base, task.ID); link != "" && len(buttons) < projectMaxPilotLinks {
			buttons = append(buttons, linkButton{Text: truncateRunes("Ouvrir : "+title, maxButtonTextRunes), URL: link})
		}
	}
	if len(lines) == 1 {
		lines = append(lines, "Aucune parmi les tâches consultées.")
	}
	return lines, buttons
}

func (b *bot) projectInteractions(ctx context.Context, titles map[string]string) []string {
	const heading = "\nEn attente d’une action humaine : "
	accessor, ok := pluginsdk.Interactions(b.host)
	if !ok {
		return []string{heading + unavailable, "À traiter dans Kandev."}
	}
	items, complete, err := listPending(ctx, accessor, pluginsdk.InteractionFilter{})
	if err != nil {
		return []string{heading + unavailable, "À traiter dans Kandev."}
	}
	var details []string
	total := 0
	for _, item := range items {
		if item.Status != "" && item.Status != pluginsdk.InteractionStatusPending {
			continue
		}
		total++
		if len(details) < projectMaxDetails {
			a := interactionAlert(item, b.projectTaskTitle(ctx, item.TaskID, titles))
			details = append(details, "- "+alertLabels[a.Kind]+" : "+a.TaskTitle)
		}
	}
	count := fmt.Sprint(total)
	if !complete {
		count = "au moins " + count + " (décompte partiel)"
	}
	return append([]string{heading + count, "À traiter dans Kandev."}, details...)
}

func (b *bot) projectFeedback(ctx context.Context, now time.Time, titles map[string]string) []string {
	const heading = "\nAvis consultatifs en attente : "
	idx, err := b.loadFeedbackIndex(ctx)
	if err != nil {
		return []string{heading + unavailable}
	}
	total := 0
	var details []string
	for _, entry := range idx {
		if entry.stateAt(now) != "pending" {
			continue
		}
		// The index can lag behind an answer saved in the authoritative record.
		rec, err := b.feedbackRecord(ctx, entry.ID)
		if err != nil || rec == nil {
			return []string{heading + unavailable}
		}
		if rec.stateAt(now) != "pending" || rec.Answer != nil {
			continue
		}
		total++
		if len(details) < projectMaxDetails {
			deadline := taskDate(rec.ExpiresAt.Format(time.RFC3339), b.cfg.TaskTimezone)
			details = append(details, fmt.Sprintf("- %s · %s · échéance %s",
				b.projectTaskTitle(ctx, rec.TaskID, titles), displayValue(rec.Code), deadline))
		}
	}
	return append([]string{heading + fmt.Sprint(total), "Avis consultatif, aucune décision."}, details...)
}

func (b *bot) projectTaskTitle(ctx context.Context, id string, titles map[string]string) string {
	if id == "" {
		return untitledTask
	}
	return displayValue(b.taskTitle(ctx, id, titles))
}
