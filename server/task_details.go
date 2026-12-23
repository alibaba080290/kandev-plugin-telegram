package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/kandev/kandev/pkg/pluginsdk"
)

const unavailable = "non disponible"

var taskStates = map[string]string{
	"TODO": "À faire", "CREATED": "Créée", "SCHEDULING": "En cours de planification",
	"IN_PROGRESS": "En cours", "REVIEW": "En revue", "BLOCKED": "Bloquée",
	"WAITING_FOR_INPUT": "En attente d’une réponse", "COMPLETED": "Terminée",
	"FAILED": "En échec", "CANCELLED": "Annulée",
}

func taskStateLabel(state string) string {
	if name := taskStates[state]; name != "" {
		return name
	}
	return displayValue(state)
}

func displayValue(s string) string {
	if line := firstLine(s); line != "" {
		return truncateRunes(line, maxTitleRunes)
	}
	return unavailable
}

func (b *bot) describeTask(ctx context.Context, task pluginsdk.Task) outMessage {
	workspace, workflow, column := newTaskNames(b.host).place(ctx, task)
	lines := []string{
		truncateRunes(taskLabel(&task), maxTitleRunes),
		"Espace de travail : " + displayValue(workspace),
		"Workflow : " + displayValue(workflow),
		"Colonne : " + displayValue(column),
		"État : " + taskStateLabel(task.State),
		"Création : " + taskDate(task.CreatedAt, b.cfg.TaskTimezone),
		"Mise à jour : " + taskDate(task.UpdatedAt, b.cfg.TaskTimezone),
	}
	if task.StartedAt != nil {
		lines = append(lines, "Démarrage : "+taskDate(*task.StartedAt, b.cfg.TaskTimezone))
	}
	if task.CompletedAt != nil {
		lines = append(lines, "Fin : "+taskDate(*task.CompletedAt, b.cfg.TaskTimezone))
	}
	lines = append(lines,
		"Tâche parente : "+b.parentLabel(ctx, task.ParentID),
		"Besoin humain : "+b.humanNeeds(ctx, task.ID),
		"Plan et feuille de route : non disponibles dans Telegram. Consultez Kandev.",
	)

	link := taskURL(b.cfg.KandevURL, task.ID)
	return outMessage{
		Text:    capMessageWithFooter(strings.Join(lines, "\n"), kandevFooter(link)),
		Buttons: taskMessageButtons(task.ID, link),
	}
}

func taskDate(value string, loc *time.Location) string {
	date := parseTime(value)
	if date.IsZero() {
		return unavailable
	}
	if loc == nil {
		loc = time.UTC
	}
	return date.In(loc).Format("2006-01-02 15:04 MST")
}

func (b *bot) parentLabel(ctx context.Context, id *string) string {
	if id == nil || *id == "" {
		return unavailable
	}
	parent, err := b.host.Tasks().Get(ctx, *id)
	if err != nil || parent == nil || parent.ID != *id {
		return "inaccessible"
	}
	return displayValue(taskLabel(parent))
}

func (b *bot) humanNeeds(ctx context.Context, taskID string) string {
	accessor, ok := pluginsdk.Interactions(b.host)
	if !ok || taskID == "" {
		return unavailable
	}
	items, complete, err := listPending(ctx, accessor, pluginsdk.InteractionFilter{TaskIDs: []string{taskID}})
	if err != nil {
		return unavailable
	}
	total := 0
	var permission, question int
	for _, item := range items {
		if item.TaskID != taskID || (item.Status != "" && item.Status != pluginsdk.InteractionStatusPending) {
			continue
		}
		total++
		switch item.Kind {
		case pluginsdk.InteractionKindPermission:
			permission++
		case pluginsdk.InteractionKindClarification:
			question++
		}
	}
	label := fmt.Sprint(total)
	if !complete {
		label = "au moins " + label
	}
	var kinds []string
	if permission > 0 {
		kinds = append(kinds, fmt.Sprintf("autorisations : %d", permission))
	}
	if question > 0 {
		kinds = append(kinds, fmt.Sprintf("questions : %d", question))
	}
	if len(kinds) > 0 {
		label += " (" + strings.Join(kinds, ", ") + ")"
	}
	return label
}

// One set of lookups per command. Aliases from another workspace cannot
// replace the workflow name, and a failed lookup is cached for this reply.
type taskNames struct {
	host       pluginsdk.Host
	workspaces map[string]string
	workflows  map[string]map[string]string
	steps      map[string]map[string]string
}

func newTaskNames(host pluginsdk.Host) *taskNames {
	return &taskNames{host: host, workflows: map[string]map[string]string{}, steps: map[string]map[string]string{}}
}

func (n *taskNames) place(ctx context.Context, task pluginsdk.Task) (workspace, workflow, column string) {
	if task.WorkspaceID != "" {
		if n.workspaces == nil {
			n.workspaces = map[string]string{}
			if items, _, err := n.host.Workspaces().List(ctx, pluginsdk.Page{Limit: topologyPageSize}); err == nil {
				for _, item := range items {
					n.workspaces[item.ID] = item.Name
				}
			}
		}
		workspace = n.workspaces[task.WorkspaceID]
		if workspace == "" {
			workspace = task.WorkspaceID
		}
	}
	if task.WorkflowID == "" {
		return
	}
	if task.WorkspaceID != "" {
		if _, ok := n.workflows[task.WorkspaceID]; !ok {
			names := map[string]string{}
			if items, _, err := n.host.Workflows().List(ctx, task.WorkspaceID, pluginsdk.Page{Limit: topologyPageSize}); err == nil {
				for _, item := range items {
					names[item.ID] = item.Name
				}
			}
			n.workflows[task.WorkspaceID] = names
		}
		workflow = n.workflows[task.WorkspaceID][task.WorkflowID]
	}
	if task.WorkflowStepID != "" {
		if _, ok := n.steps[task.WorkflowID]; !ok {
			names := map[string]string{}
			if items, err := n.host.Workflows().ListSteps(ctx, task.WorkflowID); err == nil {
				for _, item := range items {
					names[item.ID] = item.Name
				}
			}
			n.steps[task.WorkflowID] = names
		}
		column = n.steps[task.WorkflowID][task.WorkflowStepID]
	}
	return
}
