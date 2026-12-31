package main

import (
	"context"
	"log"
	"strconv"
)

const (
	eventTaskCreated = "task.created"
	eventTaskUpdated = "task.updated"

	stateKeyTaskSteps      = "task_steps"
	humanAlertMarkerPrefix = "human:"
	// taskStepsCap bounds the last-seen column log kept in Host state.
	taskStepsCap = 500
)

// stepChange is one report of where a task stands, from any task event.
type stepChange struct {
	TaskID     string
	StepID     string
	WorkflowID string
	// FromStepID and FromWorkflowID are only known for task.moved.
	FromStepID     string
	FromWorkflowID string
	// Title, State and Ephemeral are known for task.created/updated; for
	// task.moved they are read from the task.
	Title      string
	State      string
	Ephemeral  bool
	knownTask  bool
	Transition string
	// The SDK transports the host's numeric transition id as a protobuf number.
	TransitionID int64
	UpdatedAt    string
}

// stepChangeFromEvent reads a task event payload. ok is false for events that
// say nothing about a column.
func stepChangeFromEvent(eventType string, payload map[string]any) (stepChange, bool) {
	str := func(key string) string { v, _ := payload[key].(string); return v }
	c := stepChange{TaskID: str("task_id"), Transition: str("step_transition_id"), UpdatedAt: str("updated_at")}
	if id, ok := payload["step_transition_id"].(float64); ok {
		c.TransitionID = int64(id)
	}
	switch eventType {
	case eventTaskMoved:
		c.StepID, c.WorkflowID = str("to_step_id"), str("to_workflow_id")
		c.FromStepID, c.FromWorkflowID = str("from_step_id"), str("from_workflow_id")
		if c.Transition == "" {
			c.Transition = str("move_id")
		}
	case eventTaskCreated, eventTaskUpdated:
		c.StepID, c.WorkflowID = str("workflow_step_id"), str("workflow_id")
		c.Title, c.State = str("title"), str("state")
		c.Ephemeral, _ = payload["is_ephemeral"].(bool)
		c.knownTask = true
	default:
		return stepChange{}, false
	}
	return c, c.TaskID != "" && c.StepID != ""
}

// columnAlertFromEvent tracks columns for move and intervention alerts. kandev
// publishes task.moved for board and API moves but only task.updated for
// the moves its workflows make, for example to Review after an agent turn.
// So the plugin keeps each task's last seen column and alerts when a later
// event reports a different one, whichever event arrives first; the other
// then finds the column already recorded. A task first seen through
// task.updated is only recorded: its earlier column is unknown.
func (b *bot) columnAlertFromEvent(ctx context.Context, eventType string, payload map[string]any) (alert, bool, error) {
	if !b.cfg.AlertColumnMoves && !b.cfg.AlertHumanSteps {
		return alert{}, false, nil
	}
	c, ok := stepChangeFromEvent(eventType, payload)
	if !ok || c.Ephemeral {
		return alert{}, false, nil
	}

	b.stepsMu.Lock()
	defer b.stepsMu.Unlock()
	steps, err := b.store.taskSteps(ctx)
	if err != nil {
		return alert{}, false, err
	}
	entry := steps.entry(c.TaskID)
	if b.cfg.AlertHumanSteps && c.TransitionID > 0 && c.TransitionID < entry.TransitionID {
		return alert{}, false, nil
	}
	previous := entry.StepID
	if previous == "" {
		previous = c.FromStepID
	}
	if previous == c.StepID {
		return alert{}, false, nil
	}

	var a alert
	var marker string
	if previous != "" && eventType != eventTaskCreated {
		a, marker, err = b.columnAlert(ctx, c, previous)
		if err != nil {
			return alert{}, false, err
		}
	}
	// Queue before recording the column: if the record write fails, the
	// redelivered event is deduped by the alert marker instead of lost.
	var queued bool
	if marker != "" {
		if _, queued, err = b.queueTaskAlert(ctx, a, marker); err != nil {
			return alert{}, false, err
		}
	}
	steps = steps.set(c.TaskID, c.StepID)
	steps[len(steps)-1].WorkflowID = c.WorkflowID
	steps[len(steps)-1].TransitionID = c.TransitionID
	if err := b.store.setTaskSteps(ctx, steps); err != nil {
		return alert{}, false, err
	}
	return a, queued, nil
}

// reviewInHumanStep is called with stepsMu held so reading the column and
// queuing a review cannot race with an intervention event.
func (b *bot) reviewInHumanStep(ctx context.Context, taskID, workflowID string, payload map[string]any) bool {
	steps, err := b.store.taskSteps(ctx)
	if err != nil {
		return false
	}
	entry := steps.entry(taskID)
	stepID, _ := payload["workflow_step_id"].(string)
	disagrees := stepID != "" && entry.StepID != "" && stepID != entry.StepID
	if stepID == "" {
		stepID = entry.StepID
		if entry.WorkflowID != "" {
			workflowID = entry.WorkflowID
		}
	}
	if disagrees || stepID == "" || workflowID == "" {
		// The journal and the event can each lag a column change. When
		// they disagree, prefer the host's current column and workflow.
		task, err := b.host.Tasks().Get(ctx, taskID)
		if err == nil && task != nil {
			if disagrees && task.WorkflowStepID != "" {
				stepID, workflowID = task.WorkflowStepID, task.WorkflowID
			} else {
				if stepID == "" {
					stepID = task.WorkflowStepID
				}
				if workflowID == "" {
					workflowID = task.WorkflowID
				}
			}
		}
	}
	if stepID == "" || workflowID == "" {
		return false
	}
	names, err := b.stepNames(ctx, workflowID, "", true)
	return err == nil && b.cfg.isHumanStep(names[stepID])
}

// columnAlert builds the applicable alert and marker, if any.
func (b *bot) columnAlert(ctx context.Context, c stepChange, previous string) (alert, string, error) {
	moveMarker := columnMarker(previous, c)
	if !c.knownTask {
		task, err := b.host.Tasks().Get(ctx, c.TaskID)
		if err != nil {
			return alert{}, "", err
		}
		if task == nil {
			return alert{}, "", nil
		}
		c.Title, c.State, c.Ephemeral = task.Title, task.State, task.IsEphemeral
		if c.UpdatedAt == "" {
			c.UpdatedAt = task.UpdatedAt
		}
		if c.WorkflowID == "" {
			c.WorkflowID = task.WorkflowID
		}
	}
	if c.Ephemeral || (c.State == "COMPLETED" && b.cfg.AlertCompleted) {
		return alert{}, "", nil
	}
	title := c.Title
	if title == "" {
		title = untitledTask
	}
	names, err := b.stepNames(ctx, c.WorkflowID, c.FromWorkflowID, b.cfg.AlertHumanSteps)
	if err != nil {
		return alert{}, "", err
	}
	a := alert{TaskID: c.TaskID, TaskTitle: title, WorkflowID: c.WorkflowID}
	if name := names[c.StepID]; b.cfg.AlertHumanSteps && b.cfg.isHumanStep(name) {
		a.Kind, a.Detail = alertHuman, humanStepDetail(name)
		at := c.markerTime()
		if c.TransitionID > 0 {
			at = strconv.FormatInt(c.TransitionID, 10)
		}
		return a, humanAlertMarkerPrefix + c.StepID + "@" + at, nil
	}
	if b.cfg.AlertColumnMoves {
		a.Kind = alertMoved
		a.Detail = columnName(names, previous) + " vers " + columnName(names, c.StepID)
		return a, moveMarker, nil
	}
	return alert{}, "", nil
}

// columnMarker dedupes redelivery of one move. kandev may send no transition
// id, so the task's update time stands in; a later identical move then still
// alerts.
func columnMarker(previous string, c stepChange) string {
	return "moved:" + previous + ">" + c.StepID + "@" + c.markerTime()
}

func (c stepChange) markerTime() string {
	if c.Transition != "" {
		return c.Transition
	}
	return c.UpdatedAt
}

// stepNames tolerates missing names for ordinary move alerts. Intervention
// classification requires a successful read of the destination workflow.
func (b *bot) stepNames(ctx context.Context, destination, origin string, requireDestination bool) (map[string]string, error) {
	names := map[string]string{}
	if origin == destination || !b.cfg.AlertColumnMoves {
		origin = ""
	}
	for _, id := range []string{destination, origin} {
		if id == "" {
			continue
		}
		steps, err := b.host.Workflows().ListSteps(ctx, id)
		if err != nil {
			if requireDestination && id == destination {
				return nil, err
			}
			log.Printf("telegram: reading columns of a workflow: %v", err)
			continue
		}
		for _, s := range steps {
			names[s.ID] = s.Name
		}
	}
	return names, nil
}

func columnName(names map[string]string, stepID string) string {
	if name := names[stepID]; name != "" {
		return name
	}
	return "une autre colonne"
}

// taskStepLog is each task's last seen column, oldest first, capped.
type taskStepLog []taskStepEntry

type taskStepEntry struct {
	TaskID       string
	StepID       string
	WorkflowID   string
	TransitionID int64
}

func (l taskStepLog) get(taskID string) string {
	return l.entry(taskID).StepID
}

func (l taskStepLog) entry(taskID string) taskStepEntry {
	for _, e := range l {
		if e.TaskID == taskID {
			return e
		}
	}
	return taskStepEntry{}
}

// set records a column, moving the task to the newest end and dropping the
// oldest entries past the cap.
func (l taskStepLog) set(taskID, stepID string) taskStepLog {
	out := make(taskStepLog, 0, len(l)+1)
	for _, e := range l {
		if e.TaskID != taskID {
			out = append(out, e)
		}
	}
	out = append(out, taskStepEntry{TaskID: taskID, StepID: stepID})
	if len(out) > taskStepsCap {
		out = out[len(out)-taskStepsCap:]
	}
	return out
}

func (s stateStore) taskSteps(ctx context.Context) (taskStepLog, error) {
	value, err := s.get(ctx, stateKeyTaskSteps)
	if err != nil {
		return nil, err
	}
	var steps taskStepLog
	items, _ := value["entries"].([]any)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		taskID, _ := item["task_id"].(string)
		stepID, _ := item["step_id"].(string)
		workflowID, _ := item["workflow_id"].(string)
		transitionID, _ := item["transition_id"].(float64)
		if taskID != "" && stepID != "" {
			steps = append(steps, taskStepEntry{TaskID: taskID, StepID: stepID, WorkflowID: workflowID, TransitionID: int64(transitionID)})
		}
	}
	return steps, nil
}

func (s stateStore) setTaskSteps(ctx context.Context, steps taskStepLog) error {
	items := make([]any, 0, len(steps))
	for _, e := range steps {
		items = append(items, map[string]any{
			"task_id": e.TaskID, "step_id": e.StepID, "workflow_id": e.WorkflowID, "transition_id": e.TransitionID,
		})
	}
	return s.set(ctx, stateKeyTaskSteps, map[string]any{"entries": items})
}
