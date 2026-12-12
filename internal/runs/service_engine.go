// Package runs carries out agent Runs in the background, each as the User it belongs to,
// records each Run and its Trace, and serves a Run's page. Features start their kinds of
// Run through the Engine.
package runs

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/telemetry"
)

// Config is how Runs use the model.
type Config struct {
	// LLM answers every Run; without one, every Run fails for agent.NoModel.
	LLM   agent.LLM
	Model string
	// Retries is how many times a failed request to the model is retried when the failure
	// is worth retrying; Backoff is the first wait.
	Retries int
	Backoff time.Duration
	// MaxTurns bounds the requests to the model in one Run.
	MaxTurns int
}

// Kind is a kind of Run, such as reading a pasted recipe: what it is started as, and
// stored with.
type Kind string

// Status is where a Run is: going until it succeeds, fails or is cancelled.
type Status string

// The statuses a Run has, as the database checks them.
const (
	Going     Status = "going"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
)

// Run is one of the User's Runs with its Trace.
type Run struct {
	ID     int64
	Kind   Kind
	Status Status
	// AskedText is what the Run was asked, such as the pasted recipe: on the Runs page,
	// its first line only.
	AskedText string
	StartedAt time.Time
	Trace     []StoredTraceEvent
	// CancelledBy is what cancelled it when the User didn't, a document its kind's page
	// tells, or nil.
	CancelledBy json.RawMessage
}

// StoredTraceEvent is a Trace Event as the Run kept it, with when it happened.
type StoredTraceEvent struct {
	// Seq is its place in the Trace, from 1.
	Seq int
	At  time.Time
	agent.TraceEvent
}

// Engine runs the Runs going in this process.
type Engine struct {
	pool   *pgxpool.Pool
	clock  clock.Clock
	cfg    Config
	tracer oteltrace.Tracer
	log    *slog.Logger

	mu     sync.Mutex
	ctx    context.Context // parent of every Run's context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	live   map[int64]*liveRun // the Runs going in this process, by id
}

// DefaultModel is the model every Run uses unless Config names another.
const DefaultModel = "claude-opus-5-5"

// New creates an Engine with no Runs going, filling in what `cfg` leaves unset. Each Run,
// and each of its calls to the model, is a span made by `tp`.
func New(pool *pgxpool.Pool, c clock.Clock, cfg Config, tp oteltrace.TracerProvider, log *slog.Logger) *Engine {
	cfg.Model = cmp.Or(cfg.Model, DefaultModel)
	cfg.Retries = cmp.Or(cfg.Retries, 3)
	cfg.Backoff = cmp.Or(cfg.Backoff, 2*time.Second)
	cfg.MaxTurns = cmp.Or(cfg.MaxTurns, 50)
	ctx, cancel := context.WithCancel(context.Background())
	tracer := tp.Tracer("github.com/simopzz/dandori/internal/runs")
	return &Engine{pool: pool, clock: c, cfg: cfg, tracer: tracer, log: log, ctx: ctx, cancel: cancel, live: map[int64]*liveRun{}}
}

// Stop cancels every Run and waits for them to record how they ended.
func (e *Engine) Stop() {
	e.mu.Lock()
	e.cancel()
	e.mu.Unlock()
	e.wg.Wait()
}

// FailLeftGoing fails every Run, of every User, still stored as going, as a crash leaves
// one: Dandori runs as one process, so at its start no Run is. Each Run's Trace ends as a
// graceful stop's does.
func (e *Engine) FailLeftGoing(ctx context.Context) error {
	failed, err := json.Marshal(agent.TraceEvent{FailureReason: agent.Interrupted})
	if err != nil {
		return err
	}
	ended, err := json.Marshal(agent.TraceEvent{RunStatus: string(Failed)})
	if err != nil {
		return err
	}
	// As the admin role, past row-level security: this is every User's.
	return failGoing(ctx, e.pool, e.clock.Now(), failed, ended)
}

// Wait waits for every Run going to end, for a test that reads what it left.
func (e *Engine) Wait() { e.wg.Wait() }

// Start records a new Run of `kind` for the signed-in User, asked `askedText`, and
// carries out `b` in the background as that User. The tools of `b` find the Run's id with
// IDFrom. The Run is a span under `ctx`'s, though it outlives it. `link`, if set, runs in
// the transaction recording the Run, given its id, so what it records commits with the
// Run: an error from it records and starts nothing.
func (e *Engine) Start(ctx context.Context, kind Kind, askedText string, b agent.Brief, link func(tx pgx.Tx, id int64) error) (int64, error) {
	userID, ok := db.UserID(ctx)
	if !ok {
		return 0, errors.New("runs.Start: no signed-in User")
	}
	var id int64
	err := db.AsUser(ctx, e.pool, func(tx pgx.Tx) (err error) {
		if id, err = insertRun(ctx, tx, kind, askedText, e.clock.Now()); err != nil || link == nil {
			return err
		}
		return link(tx, id)
	})
	if err != nil {
		return 0, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ctx.Err() != nil {
		return 0, errors.New("Dandori is shutting down") //nolint:staticcheck // the product's name
	}
	_, span := e.tracer.Start(ctx, "run "+string(kind), oteltrace.WithAttributes(
		telemetry.RunID.Int64(id), telemetry.RunKind.String(string(kind)), telemetry.UserID.String(userID)))
	runCtx := oteltrace.ContextWithSpan(context.WithValue(db.WithUser(e.ctx, userID), idKey{}, id), span)
	runCtx, cancelRun := context.WithCancel(runCtx)
	tr := &liveRun{e: e, userID: userID, runID: id, cancel: cancelRun, spanCtx: runCtx, subs: map[chan StoredTraceEvent]struct{}{}, done: make(chan struct{})}
	e.live[id] = tr
	e.wg.Add(1)
	go e.execute(runCtx, tr, b)
	return id, nil
}

func (e *Engine) execute(ctx context.Context, tr *liveRun, b agent.Brief) {
	defer e.wg.Done()
	defer tr.cancel()
	tr.Emit(agent.TraceEvent{Kind: agent.RunStarted, Model: e.cfg.Model})
	err := e.carryOut(ctx, tr, b)

	status := Succeeded
	var reason agent.FailureReason // why it failed
	switch {
	case ctx.Err() != nil && e.ctx.Err() == nil: // the User cancelled it
		status = Cancelled
	case err != nil:
		status = Failed
		failure, ok := errors.AsType[*agent.Failure](err)
		switch {
		case e.ctx.Err() != nil:
			failure = &agent.Failure{Reason: agent.Interrupted}
		case !ok:
			failure = &agent.Failure{Reason: agent.Crashed, Detail: err.Error()}
		}
		tr.Emit(agent.TraceEvent{Kind: agent.RunFailed, FailureReason: failure.Reason, Text: failure.Detail})
		reason = failure.Reason
	}

	storeCtx, cancel := tr.storeContext()
	defer cancel()
	var stored bool
	err = db.AsUser(storeCtx, e.pool, func(tx pgx.Tx) (err error) {
		if stored, err = setStatus(storeCtx, tx, tr.runID, status, e.clock.Now()); err != nil || !stored || status != Succeeded || tr.leaveOnSuccess == nil {
			return err
		}
		return tr.leaveOnSuccess(storeCtx, tx)
	})
	if err != nil && status == Succeeded && tr.leaveOnSuccess != nil { // what it left can't be stored: it fails
		status, reason = Failed, agent.Crashed
		tr.Emit(agent.TraceEvent{Kind: agent.RunFailed, FailureReason: reason, Text: err.Error()})
		err = db.AsUser(storeCtx, e.pool, func(tx pgx.Tx) (err error) {
			stored, err = setStatus(storeCtx, tx, tr.runID, status, e.clock.Now())
			return err
		})
	}
	if err != nil {
		e.log.ErrorContext(ctx, "store the Run's status", "run", tr.runID, "err", err)
	} else if !stored { // the User cancelled it as it ended, and that was stored first
		status = Cancelled
	}
	tr.Emit(agent.TraceEvent{Kind: agent.RunEnded, RunStatus: string(status)})
	e.log.InfoContext(ctx, "a Run ended", "run", tr.runID, "status", status) // what a driver of the dev server waits for
	span := oteltrace.SpanFromContext(ctx)
	span.SetAttributes(telemetry.RunStatus.String(string(status)))
	if status == Failed {
		span.SetStatus(codes.Error, string(reason))
	}
	span.End()

	e.mu.Lock()
	delete(e.live, tr.runID)
	e.mu.Unlock()
	tr.finish()
}

// Cancel cancels the signed-in User's Run `id` if it is going, storing it cancelled
// before it stops, so nothing it does from now on counts, then waits a moment for it to
// stop, so its Trace says it ended. `found` is false when they have no such Run; one that
// has ended stays as it ended.
func (e *Engine) Cancel(ctx context.Context, id int64) (found bool, err error) {
	var stop func(context.Context)
	err = db.AsUser(ctx, e.pool, func(tx pgx.Tx) (err error) {
		if _, _, found, err = loadStatus(ctx, tx, id); err != nil || !found {
			return err
		}
		stop, err = e.CancelIn(ctx, tx, id, nil)
		return err
	})
	if err != nil || !found {
		return found, err
	}
	stop(ctx)
	return true, nil
}

// CancelIn stores the signed-in User's Run `id` cancelled in `tx` if it is going, by
// `cancelledBy`, a document its kind's page tells, or nil when the User cancels it, and
// is `stop`, which stops it and waits a moment for it to, as Cancel does: call it only
// once `tx` has committed, so a Run is never stopped by a cancel that didn't happen.
func (e *Engine) CancelIn(ctx context.Context, tx pgx.Tx, id int64, cancelledBy json.RawMessage) (stop func(context.Context), err error) {
	none := func(context.Context) {}
	cancelled, err := setStatus(ctx, tx, id, Cancelled, e.clock.Now())
	if err != nil || !cancelled {
		return none, err
	}
	if cancelledBy != nil {
		if err := setCancelledBy(ctx, tx, id, cancelledBy); err != nil {
			return none, err
		}
	}
	return func(ctx context.Context) {
		if tr := e.running(id); tr != nil {
			tr.cancel()
			wait, done := context.WithTimeout(ctx, cancelWait)
			defer done()
			select {
			case <-tr.done:
			case <-wait.Done():
			}
		}
	}, nil
}

// LockRunIfGoingIn locks the Run `id` in the caller's transaction `q` while it is going,
// so a cancel lands before or after what the caller stores for it, never between. `going`
// is false once the Run has ended.
func (e *Engine) LockRunIfGoingIn(ctx context.Context, q db.Querier, id int64) (going bool, err error) {
	return lockRunIfGoing(ctx, q, id)
}

// cancelWait bounds how long Cancel waits for a cancelled Run to record its end.
const cancelWait = 2 * time.Second

// Status is the `kind` and `status` of the signed-in User's Run `id`, `found` false when
// they have none.
func (e *Engine) Status(ctx context.Context, id int64) (kind Kind, status Status, found bool, err error) {
	err = db.AsUser(ctx, e.pool, func(tx pgx.Tx) (err error) {
		kind, status, found, err = loadStatus(ctx, tx, id)
		return err
	})
	return kind, status, found, err
}

// List is the signed-in User's Runs, newest first, without their Traces.
func (e *Engine) List(ctx context.Context) (list []Run, err error) {
	err = db.AsUser(ctx, e.pool, func(tx pgx.Tx) (err error) {
		list, err = listRuns(ctx, tx)
		return err
	})
	return list, err
}

// TraceAfter is the stored Trace Events of the signed-in User's Run `id` with a Seq
// above `afterSeq`.
func (e *Engine) TraceAfter(ctx context.Context, id int64, afterSeq int) (traceEvents []StoredTraceEvent, err error) {
	err = db.AsUser(ctx, e.pool, func(tx pgx.Tx) (err error) {
		traceEvents, err = loadTrace(ctx, tx, id, afterSeq)
		return err
	})
	return traceEvents, err
}

// Follow follows the Run `id`'s Trace Events from now on, while it goes in this process:
// the channel closes once the Run has ended, or falls behind, and `stop` stops following.
// `ok` is false when the Run isn't going here.
func (e *Engine) Follow(id int64) (traceEvents <-chan StoredTraceEvent, stop func(), ok bool) {
	tr := e.running(id)
	if tr == nil {
		return nil, nil, false
	}
	return tr.subscribe()
}

func (e *Engine) running(id int64) *liveRun {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.live[id]
}

// carryOut carries out `b` with the agent loop. A panic, say in a tool, fails the Run
// rather than Dandori.
func (e *Engine) carryOut(ctx context.Context, tr agent.Trace, b agent.Brief) (err error) {
	defer func() {
		if p := recover(); p != nil {
			e.log.ErrorContext(ctx, "a Run panicked", "panic", p, "stack", string(debug.Stack()))
			err = &agent.Failure{Reason: agent.Crashed, Detail: fmt.Sprint(p)}
		}
	}()
	if e.cfg.LLM == nil {
		return &agent.Failure{Reason: agent.NoModel}
	}
	loop := agent.Loop{LLM: tracedLLM{e.cfg.LLM, e.tracer}, Model: e.cfg.Model, Retries: e.cfg.Retries, Backoff: e.cfg.Backoff, MaxTurns: e.cfg.MaxTurns}
	return loop.Run(ctx, b, tr)
}

// LeaveOnSuccess has the Run `ctx` is running in, as its Brief's tools or CheckFinalText
// find it, `store` what it leaves with `store`, in the transaction storing it succeeded:
// what it leaves commits only with its success, never with a Run the User cancelled as it
// ended. An error from `store` fails the Run.
func (e *Engine) LeaveOnSuccess(ctx context.Context, store func(ctx context.Context, tx pgx.Tx) error) {
	if tr := e.running(IDFrom(ctx)); tr != nil {
		tr.leaveOnSuccess = store // set and read only in the Run's own goroutine
	}
}

// idKey carries the id of the Run a Brief's tools are running in.
type idKey struct{}

// IDFrom is the id of the Run a Brief's tool is running in.
func IDFrom(ctx context.Context) int64 {
	id, _ := ctx.Value(idKey{}).(int64)
	return id
}

// Find is the signed-in User's Run `id` with its Trace, `found` false when they
// have none.
func (e *Engine) Find(ctx context.Context, id int64) (run Run, found bool, err error) {
	err = db.AsUser(ctx, e.pool, func(tx pgx.Tx) (err error) {
		run, found, err = loadRun(ctx, tx, id)
		return err
	})
	return run, found, err
}

// liveRun is a Run while it runs: each Trace Event it is given is stored with the Run, in
// order, as the Run's User, and sent to everyone following the Run.
type liveRun struct {
	e      *Engine
	userID string
	runID  int64
	cancel context.CancelFunc
	// spanCtx holds the Run's span, for logs whose ctx storeContext leaves none; it may
	// be cancelled, but the span it carries is still readable.
	spanCtx context.Context
	// leaveOnSuccess stores what the Run leaves as it is stored succeeded;
	// see Engine.LeaveOnSuccess.
	leaveOnSuccess func(ctx context.Context, tx pgx.Tx) error

	mu   sync.Mutex
	seq  int
	subs map[chan StoredTraceEvent]struct{}
	done chan struct{} // closed once the Run has ended
}

// Emit implements agent.Trace.
func (t *liveRun) Emit(ev agent.TraceEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seq++
	stored := StoredTraceEvent{Seq: t.seq, At: t.e.clock.Now(), TraceEvent: ev}
	ctx, cancel := t.storeContext()
	defer cancel()
	err := db.AsUser(ctx, t.e.pool, func(tx pgx.Tx) error {
		return insertTraceEvent(ctx, tx, t.runID, stored)
	})
	if err != nil {
		t.e.log.ErrorContext(t.spanCtx, "store a Trace Event", "run", t.runID, "seq", t.seq, "err", err)
	}
	for ch := range t.subs {
		select {
		case ch <- stored:
		default: // too slow to keep up: it catches up from the stored Trace
			delete(t.subs, ch)
			close(ch)
		}
	}
}

func (t *liveRun) subscribe() (<-chan StoredTraceEvent, func(), bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	select {
	case <-t.done:
		return nil, nil, false
	default:
	}
	ch := make(chan StoredTraceEvent, 64)
	t.subs[ch] = struct{}{}
	return ch, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if _, ok := t.subs[ch]; ok {
			delete(t.subs, ch)
			close(ch)
		}
	}, true
}

// finish ends every follower's channel.
func (t *liveRun) finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	close(t.done)
	for ch := range t.subs {
		delete(t.subs, ch)
		close(ch)
	}
}

// storeContext is the Run's User's, but not the Run's: a cancelled Run still records how
// it ended.
func (t *liveRun) storeContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(db.WithUser(context.Background(), t.userID), 10*time.Second)
}
