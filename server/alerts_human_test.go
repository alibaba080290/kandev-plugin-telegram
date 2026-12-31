package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/pkg/pluginsdk"
	"github.com/stretchr/testify/require"
)

func newHumanAlertBot(t *testing.T, users ...int64) (*bot, *fakeHost, *fakeTelegram) {
	t.Helper()
	b, host, tg := newAlertBot(t, users...)
	cfg, err := loadConfig(nil)
	require.NoError(t, err)
	b.cfg.AlertHumanSteps = cfg.AlertHumanSteps
	b.cfg.HumanSteps = cfg.HumanSteps
	host.data().steps = humanAlertSteps()
	return b, host, tg
}

func humanAlertSteps() map[string][]pluginsdk.WorkflowStep {
	return map[string][]pluginsdk.WorkflowStep{
		"wf-1": {
			{ID: "agent", Name: "Test & Review"},
			{ID: "ci", Name: "Contrôles CI GitHub"},
			{ID: "publication", Name: "Publication PR"},
			{ID: "done", Name: "Done"},
			{ID: "validation", Name: "Validation humaine"},
			{ID: "merge", Name: "Validation de fusion"},
			{ID: "product", Name: "Validation produit"},
			{ID: "blocked", Name: "Bloqué"},
		},
	}
}

func TestHumanStepAlert_EntersEachDefaultStep(t *testing.T) {
	for _, step := range []string{"validation", "merge", "product", "blocked"} {
		for _, event := range []string{eventTaskMoved, eventTaskUpdated} {
			t.Run(step+"/"+event, func(t *testing.T) {
				b, _, _ := newHumanAlertBot(t)
				columnEvent(t, b, eventTaskCreated, taskEvent("task-1", "agent", "IN_PROGRESS", "t1"))
				payload := taskEvent("task-1", step, "REVIEW", "t2")
				if event == eventTaskMoved {
					payload = moved("task-1", "agent", step, "tr-1")
				}
				a, ok := columnEvent(t, b, event, payload)
				require.True(t, ok)
				require.Equal(t, "human", string(a.Kind))
				_, ok = columnEvent(t, b, eventTaskUpdated, taskEvent("task-1", step, "REVIEW", "t3"))
				require.False(t, ok)
				_, ok = columnEvent(t, b, eventTaskMoved, moved("task-1", "agent", step, "tr-1"))
				require.False(t, ok)
			})
		}
	}
}

func TestHumanStepAlert_ExcludedEvents(t *testing.T) {
	for _, tc := range []struct {
		name, destination          string
		first, ephemeral, disabled bool
	}{
		{name: "agent", destination: "agent"},
		{name: "CI", destination: "ci"},
		{name: "publication", destination: "publication"},
		{name: "Done", destination: "done"},
		{name: "first observation", destination: "validation", first: true},
		{name: "ephemeral", destination: "validation", ephemeral: true},
		{name: "disabled", destination: "validation", disabled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newHumanAlertBot(t)
			b.cfg.AlertHumanSteps = !tc.disabled
			if !tc.first {
				columnEvent(t, b, eventTaskCreated, taskEvent("task-1", "backlog", "TODO", "t1"))
			}
			payload := taskEvent("task-1", tc.destination, "REVIEW", "t2")
			payload["is_ephemeral"] = tc.ephemeral
			_, ok := columnEvent(t, b, eventTaskUpdated, payload)
			require.False(t, ok)
			queue, err := b.store.taskAlertQueue(context.Background())
			require.NoError(t, err)
			require.Empty(t, queue)
		})
	}
}

func TestHumanStepAlert_RedeliveredAfterWorkflowReadFailure(t *testing.T) {
	ctx := context.Background()
	b, host, _ := newHumanAlertBot(t)
	columnEvent(t, b, eventTaskCreated, taskEvent("task-1", "agent", "TODO", "t1"))
	host.data().listStepsErr = errors.New("workflow unavailable")
	payload := taskEvent("task-1", "validation", "REVIEW", "t2")
	_, _, err := b.columnAlertFromEvent(ctx, eventTaskUpdated, payload)
	require.ErrorIs(t, err, host.data().listStepsErr)
	steps, err := b.store.taskSteps(ctx)
	require.NoError(t, err)
	require.Equal(t, "agent", steps.get("task-1"))
	host.data().listStepsErr = nil
	_, ok := columnEvent(t, b, eventTaskUpdated, payload)
	require.True(t, ok)
	_, ok = columnEvent(t, b, eventTaskUpdated, payload)
	require.False(t, ok)
}

func TestHumanStepAlert_PrefersHumanAlertOverColumnMove(t *testing.T) {
	b, _, _ := newHumanAlertBot(t)
	b.cfg.AlertColumnMoves = true
	a, ok := columnEvent(t, b, eventTaskMoved, moved("task-1", "agent", "validation", "tr-1"))
	require.True(t, ok)
	require.Equal(t, "human", string(a.Kind))
	a, ok = columnEvent(t, b, eventTaskMoved, moved("task-1", "validation", "agent", "tr-2"))
	require.True(t, ok)
	require.Equal(t, alertMoved, a.Kind)
}

func TestHumanStepAlert_ReviewDedup(t *testing.T) {
	for _, order := range []string{"review first", "column first", "review delivered"} {
		t.Run(order, func(t *testing.T) {
			ctx := context.Background()
			b, _, tg := newHumanAlertBot(t)
			columnEvent(t, b, eventTaskCreated, taskEvent("task-1", "agent", "TODO", "t1"))
			review := func() {
				_, _, err := b.taskAlertFromEvent(ctx, stateChanged("task-1", "IN_PROGRESS", "REVIEW", "t2"))
				require.NoError(t, err)
			}
			if order != "column first" {
				review()
			}
			if order == "review delivered" {
				b.flushAlerts(ctx)
				require.Len(t, tg.sentMessages(), 1)
			}
			columnEvent(t, b, eventTaskUpdated, taskEvent("task-1", "validation", "REVIEW", "t3"))
			if order == "column first" {
				review()
			}
			queue := queuedAlerts(t, b)
			require.Len(t, queue, 1)
			require.Equal(t, "human", string(queue[0].Kind))
			b.flushAlerts(ctx)
			if order == "review delivered" {
				require.Len(t, tg.sentMessages(), 2)
			} else {
				require.Len(t, tg.sentMessages(), 1)
			}
		})
	}
}

func TestHumanStepAlert_ReviewWithMissingColumnObservation(t *testing.T) {
	for _, tc := range []struct {
		name, step                          string
		fromPayload, readFailed, wantReview bool
	}{
		{name: "payload", step: "validation", fromPayload: true},
		{name: "task lookup", step: "validation"},
		{name: "agent column", step: "agent", wantReview: true},
		{name: "workflow unavailable", step: "validation", readFailed: true, wantReview: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, host, _ := newHumanAlertBot(t)
			review := stateChanged("task-fallback", "IN_PROGRESS", "REVIEW", "t2")
			if tc.fromPayload {
				review["workflow_step_id"], review["workflow_id"] = tc.step, "wf-1"
			} else {
				host.addTask(pluginsdk.Task{ID: "task-fallback", WorkflowID: "wf-1", WorkflowStepID: tc.step})
			}
			if tc.readFailed {
				host.data().listStepsErr = errors.New("workflow unavailable")
			}
			_, ok, err := b.taskAlertFromEvent(context.Background(), review)
			require.NoError(t, err)
			require.Equal(t, tc.wantReview, ok)
		})
	}
}

func TestHumanStepAlert_ReviewAfterLeavingHumanStep(t *testing.T) {
	for _, hostKnowsTask := range []bool{true, false} {
		name := "task not found"
		if hostKnowsTask {
			name = "host confirms agent column"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			b, host, tg := newHumanAlertBot(t)
			const taskID = "task-out-of-order"
			columnEvent(t, b, eventTaskCreated, taskEvent(taskID, "agent", "TODO", "t1"))
			columnEvent(t, b, eventTaskUpdated, taskEvent(taskID, "validation", "REVIEW", "t2"))
			b.flushAlerts(ctx)
			require.Len(t, tg.sentMessages(), 1)

			if hostKnowsTask {
				host.addTask(pluginsdk.Task{ID: taskID, WorkflowID: "wf-1", WorkflowStepID: "agent"})
			}
			review := stateChanged(taskID, "IN_PROGRESS", "REVIEW", "t3")
			review["workflow_step_id"], review["workflow_id"] = "agent", "wf-1"
			_, ok, err := b.taskAlertFromEvent(ctx, review)
			require.NoError(t, err)
			require.True(t, ok, "REVIEW must be queued after leaving the human column")
			queue := queuedAlerts(t, b)
			require.Len(t, queue, 1)
			require.Equal(t, alertReview, queue[0].Kind)
		})
	}
}

func TestHumanStepAlert_ReviewPayloadInHumanStep(t *testing.T) {
	for _, journalStep := range []string{"agent", "no journal"} {
		t.Run(journalStep, func(t *testing.T) {
			b, host, _ := newHumanAlertBot(t)
			const taskID = "task-entering-human"
			if journalStep == "agent" {
				columnEvent(t, b, eventTaskCreated, taskEvent(taskID, journalStep, "TODO", "t1"))
			}
			host.addTask(pluginsdk.Task{ID: taskID, WorkflowID: "wf-1", WorkflowStepID: "validation"})
			review := stateChanged(taskID, "IN_PROGRESS", "REVIEW", "t2")
			review["workflow_step_id"], review["workflow_id"] = "validation", "wf-1"
			_, ok, err := b.taskAlertFromEvent(t.Context(), review)
			require.NoError(t, err)
			require.False(t, ok)
			require.Empty(t, queuedAlerts(t, b))
		})
	}
}

func TestHumanStepAlert_StaleReviewPayloadAfterHumanStepEntry(t *testing.T) {
	b, host, tg := newHumanAlertBot(t)
	const taskID = "task-entered-human"
	columnEvent(t, b, eventTaskCreated, taskEvent(taskID, "agent", "TODO", "t1"))
	columnEvent(t, b, eventTaskUpdated, taskEvent(taskID, "validation", "REVIEW", "t3"))
	host.addTask(pluginsdk.Task{ID: taskID, WorkflowID: "wf-1", WorkflowStepID: "validation"})

	review := stateChanged(taskID, "IN_PROGRESS", "REVIEW", "t2")
	review["workflow_step_id"], review["workflow_id"] = "agent", "wf-1"
	_, ok, err := b.taskAlertFromEvent(t.Context(), review)
	require.NoError(t, err)
	require.False(t, ok)
	queue := queuedAlerts(t, b)
	require.Len(t, queue, 1)
	require.Equal(t, alertHuman, queue[0].Kind)
	b.flushAlerts(t.Context())
	require.Len(t, tg.sentMessages(), 1)
}

func TestHumanStepAlert_ReviewPayloadWithoutWorkflow(t *testing.T) {
	for _, tc := range []struct {
		name        string
		journalName string
		taskExists  bool
		wantReview  bool
	}{
		{name: "use host workflow", journalName: "Test & Review", taskExists: true},
		{name: "task not found", journalName: "Validation humaine", wantReview: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, host, _ := newHumanAlertBot(t)
			const taskID = "task-without-workflow"
			host.data().steps["wf-old"] = []pluginsdk.WorkflowStep{{ID: "validation", Name: tc.journalName}}
			created := taskEvent(taskID, "validation", "TODO", "t1")
			created["workflow_id"] = "wf-old"
			columnEvent(t, b, eventTaskCreated, created)
			if tc.taskExists {
				host.addTask(pluginsdk.Task{ID: taskID, WorkflowID: "wf-1", WorkflowStepID: "validation"})
			}

			review := stateChanged(taskID, "IN_PROGRESS", "REVIEW", "t2")
			review["workflow_step_id"] = "validation"
			_, ok, err := b.taskAlertFromEvent(t.Context(), review)
			require.NoError(t, err)
			require.Equal(t, tc.wantReview, ok)
		})
	}
}

func TestHumanStepAlert_PreservesPartiallySettledReview(t *testing.T) {
	for _, persisted := range []bool{false, true} {
		b, _, _ := newHumanAlertBot(t, 42, 43)
		ctx := context.Background()
		review := queuedTaskAlert{alert: alert{Kind: alertReview, TaskID: "task-1"}, Marker: "REVIEW@t1"}
		if persisted {
			review.SettledFor = []int64{42}
		} else {
			b.markSettled(review.key(), 42)
		}
		require.NoError(t, b.enqueue(ctx, review))
		columnEvent(t, b, eventTaskUpdated, taskEvent("task-1", "agent", "TODO", "t1"))
		columnEvent(t, b, eventTaskUpdated, taskEvent("task-1", "validation", "REVIEW", "t2"))
		require.Len(t, queuedAlerts(t, b), 2)
	}
}

func TestHumanStepAlert_StaleTransitionDoesNotRepeatOrHideReentry(t *testing.T) {
	b, _, _ := newHumanAlertBot(t)
	columnEvent(t, b, eventTaskCreated, taskEvent("task-1", "agent", "TODO", "t1"))
	first := taskEvent("task-1", "validation", "REVIEW", "t2")
	first["step_transition_id"] = float64(10)
	exit := taskEvent("task-1", "agent", "TODO", "t3")
	exit["step_transition_id"] = float64(11)
	again := moved("task-1", "agent", "validation", "")
	again["step_transition_id"] = float64(12)

	_, ok := columnEvent(t, b, eventTaskUpdated, first)
	require.True(t, ok)
	columnEvent(t, b, eventTaskUpdated, exit)
	_, ok = columnEvent(t, b, eventTaskUpdated, first)
	require.False(t, ok)
	_, ok = columnEvent(t, b, eventTaskMoved, again)
	require.True(t, ok)

	queue, err := b.store.taskAlertQueue(context.Background())
	require.NoError(t, err)
	require.Len(t, queue, 2)
	require.Equal(t, "human:validation@10", queue[0].Marker)
	require.Equal(t, "human:validation@12", queue[1].Marker)
}

func TestHumanStepAlert_RespectsMuteAndWorkflowFilter(t *testing.T) {
	for _, filter := range []string{"mute", "workflow"} {
		t.Run(filter, func(t *testing.T) {
			ctx := t.Context()
			b, host, tg := newHumanAlertBot(t)
			if filter == "mute" {
				_, err := b.mute(ctx, "task-1")
				require.NoError(t, err)
			} else {
				host.data().workspaces = []pluginsdk.Workspace{{ID: "ws-1", Name: "Fictif"}}
				host.data().workflows = []pluginsdk.Workflow{{ID: "wf-1", WorkspaceID: "ws-1", Name: "Développement"}}
				b.cfg.AlertWorkflows = []string{"validation"}
			}
			_, ok := columnEvent(t, b, eventTaskMoved, moved("task-1", "agent", "validation", "tr-1"))
			require.True(t, ok)
			b.flushAlerts(ctx)
			require.Empty(t, tg.sentMessages())
			require.Empty(t, queuedAlerts(t, b))
		})
	}
}

func TestHumanStepAlert_QuietHoursAndRetryPerRecipient(t *testing.T) {
	ctx := t.Context()
	b, host, tg := newHumanAlertBot(t, 42, 43, 44)
	quiet, err := parseQuietHours("09:00-11:00", "UTC")
	require.NoError(t, err)
	b.cfg.QuietHours = quiet
	tg.setSendErrTo(map[int64]error{
		43: &telegramAPIError{Method: "sendMessage", Code: 503},
		44: &telegramAPIError{Method: "sendMessage", Code: 403},
	})
	columnEvent(t, b, eventTaskMoved, moved("task-1", "agent", "blocked", "tr-1"))
	b.flushAlerts(ctx)
	require.Empty(t, tg.sentMessages())
	require.Len(t, queuedAlerts(t, b), 1)

	b.clock.(*fakeClock).advance(time.Hour)
	b.flushAlerts(ctx)
	require.Len(t, tg.sentTo(42), 1)
	require.Empty(t, tg.sentTo(43))
	require.Empty(t, tg.sentTo(44))
	require.Len(t, queuedAlerts(t, b), 1)

	restarted := newBot(host, tg, b.cfg, b.clock, "kandev_bot")
	tg.setSendErrTo(nil)
	restarted.flushAlerts(ctx)
	require.Len(t, tg.sentTo(42), 1)
	require.Len(t, tg.sentTo(43), 1)
	require.Equal(t, 1, tg.sendAttemptsTo(44))
	require.Empty(t, queuedAlerts(t, restarted))
}

func TestHumanStepAlert_RecoversStepWriteAfterAnotherAlert(t *testing.T) {
	ctx := t.Context()
	b, host, tg := newHumanAlertBot(t)
	columnEvent(t, b, eventTaskCreated, taskEvent("task-1", "agent", "TODO", "t1"))
	event := taskEvent("task-1", "validation", "REVIEW", "t2")

	host.setStateErr = map[string]error{stateKeyTaskSteps: errors.New("state unavailable")}
	_, _, err := b.columnAlertFromEvent(ctx, eventTaskUpdated, event)
	require.Error(t, err)
	b.flushAlerts(ctx)
	require.Len(t, tg.sentMessages(), 1)

	_, ok, err := b.taskAlertFromEvent(ctx, stateChanged("task-1", "SCHEDULING", "FAILED", "t3"))
	require.NoError(t, err)
	require.True(t, ok)
	host.setStateErr = nil

	restarted := newBot(host, tg, b.cfg, b.clock, "kandev_bot")
	_, ok = columnEvent(t, restarted, eventTaskUpdated, event)
	require.False(t, ok)
	queue := queuedAlerts(t, restarted)
	require.Len(t, queue, 1)
	require.Equal(t, alertFailed, queue[0].Kind)
	steps, err := restarted.store.taskSteps(ctx)
	require.NoError(t, err)
	require.Equal(t, "validation", steps.get("task-1"))
}
