package main

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/kandev/kandev/pkg/pluginsdk"
)

// bot is the running Telegram side of the plugin: one per plugin process.
type bot struct {
	host        pluginsdk.Host
	tg          telegramClient
	cfg         config
	clock       clock
	store       stateStore
	botUsername string

	statusMu sync.Mutex
	status   botStatus

	wake           chan struct{}
	reconcileEvery time.Duration
	debounce       time.Duration
	// sentMemo is the last sent interaction set written to state, kept in
	// case the write failed. Only the alert loop touches it.
	sentMemo sentSet
	// settledMemo is the users each queued task alert is settled for, kept in
	// case the queue write failed. Only the alert loop touches it.
	settledMemo map[taskAlertKey]map[int64]bool
	// retryAt is when a wake may flush again after a retryable failure.
	// Only the alert loop touches it.
	retryAt time.Time
	// queueMu serialises read-modify-write of the task alert queue in state.
	queueMu sync.Mutex
	// notifyMu serialises notify_user calls so two calls with one key cannot
	// both find no record and both send.
	notifyMu sync.Mutex
	// feedbackMu serialises changes to feedback records, indexes, and reservations.
	feedbackMu sync.Mutex
	// feedbackWakes tracks wake sends started by the poller.
	feedbackWakes sync.WaitGroup
	// stepsMu serialises read-modify-write of the last-seen column log.
	stepsMu sync.Mutex
	// mutedMu serialises read-modify-write of the muted task list.
	mutedMu sync.Mutex
	// workflowNames caches workflow names for the alert filter; only the
	// alert loop touches it.
	workflowNames map[string]string
}

func newBot(host pluginsdk.Host, tg telegramClient, cfg config, clk clock, botUsername string) *bot {
	return &bot{
		host:           host,
		tg:             tg,
		cfg:            cfg,
		clock:          clk,
		store:          stateStore{host: host},
		botUsername:    botUsername,
		status:         botStatus{Connected: true, Username: botUsername},
		wake:           make(chan struct{}, 1),
		reconcileEvery: reconcileInterval,
		debounce:       alertDebounce,
	}
}

// run blocks until both loops and their wake sends have stopped.
func (b *bot) run(ctx context.Context) {
	b.recoverFeedbackWakes(ctx)
	b.writeStatus(ctx)
	b.registerCommands(ctx)
	b.reportInterrupted(ctx)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		b.pollLoop(ctx)
	}()
	go func() {
		defer wg.Done()
		b.alertLoop(ctx)
	}()
	wg.Wait()
	b.feedbackWakes.Wait()
}

// updateStatus applies change and persists the status only when it differs,
// so an idle long-poll loop does not write state every cycle.
func (b *bot) updateStatus(ctx context.Context, change func(*botStatus)) {
	b.statusMu.Lock()
	before := b.status
	change(&b.status)
	changed := b.status != before
	b.statusMu.Unlock()
	if changed {
		b.writeStatus(ctx)
	}
}

func (b *bot) writeStatus(ctx context.Context) {
	b.statusMu.Lock()
	st := b.status
	b.statusMu.Unlock()
	if err := b.store.setBotStatus(ctx, st); err != nil && ctx.Err() == nil {
		log.Printf("telegram: %v", err)
	}
}

func (b *bot) now() string {
	return b.clock.Now().UTC().Format(time.RFC3339)
}

// reply answers msg in its chat. Send errors are logged for the poller. A reply whose link buttons
// Telegram refuses still goes out as plain text.
func (b *bot) reply(ctx context.Context, msg *tgMessage, out outMessage) error {
	degraded, err := b.sendWithFallback(ctx, msg.Chat.ID, out, msg.MessageID)
	if err != nil && ctx.Err() == nil {
		log.Printf("telegram: replying: %v", err)
	}
	if degraded != nil {
		log.Printf("telegram: reply sent without buttons: %v", degraded)
	}
	return err
}
