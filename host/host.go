// Package host is the session host: workspaces and worktrees, agents, PTYs (docs/architecture.md). It runs in the
// app's process. It is the source of truth for session state: every change is a core event, applied to the store
// it shares with the app, and kept in a log per session so it survives a restart.
//
// This package is the host's facade: the API the app calls, the hostapi contracts, written out on Host (api.go), each
// entry point recovering a panic into an error. The work is done by its parts, held as named fields, each in a
// package of its own that sees the host only as a hostcore.State: worktree (workspaces), agentrun (agents),
// sandboxhost (sandboxes), ship (code hosts and the Ship page), repos, jobs, utility, aireview, persist (what's kept
// on disk) and pricing (the price book). A part's own methods stay its own. The parts never import each other; what
// one needs of another it's given in Host.parts, as a func, and nowhere else.
//
// Lock order, outermost first: a session's agent's lock (agentrun), then the edit lock (State.Mutate), then the
// store's. Every other lock (the runner's, the logs', the sandbox settings', the ship and mirror states') is held
// only while its own fields are read or written, never while calling out.
//
// Work on a session's worktrees holds the session (sessionOps) before any lock; its end waits for those holds.
package host

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/core/eventstore"
	"github.com/liamg/oriel/host/agentrun"
	"github.com/liamg/oriel/host/aireview"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/host/hostcore"
	"github.com/liamg/oriel/host/jobs"
	"github.com/liamg/oriel/host/persist"
	"github.com/liamg/oriel/host/pricing"
	"github.com/liamg/oriel/host/repos"
	"github.com/liamg/oriel/host/sandboxhost"
	"github.com/liamg/oriel/host/ship"
	"github.com/liamg/oriel/host/utility"
	"github.com/liamg/oriel/host/worktree"
	"github.com/liamg/oriel/internal/clock"
	"github.com/liamg/oriel/sandbox"
	"github.com/liamg/oriel/sysload"
)

// Options configure a host.
type Options struct {
	Home      string // ~/.oriel: sessions/, workspaces/, repos.json
	Providers *agent.Providers
	Exec      agent.Exec // how agents' processes start; required to start one
	OrielBin  string     // the oriel binary the agents' hooks run; os.Executable() if ""
	Log       *slog.Logger
	Clock     clock.Clock            // the system's if nil
	Load      func() sysload.Reading // the machine's load; a sysload.Reader of its own if nil
	Version   string
	// Sandbox makes the container, gateway and egress proxy for a session that asks for one; nil refuses.
	Sandbox hostapi.SandboxFactory
	// Packs finds a kind's prompt pack (agent/packs.Get, with plugins' and the user's overrides).
	Packs func(name string) (agent.Pack, bool)
	// ReposDir is where repos.clone and new repos go; ~/src if "".
	ReposDir string
	// KeyWait is how long a git operation that may need a security-key touch runs before its session asks for one;
	// KeyWait (the constant) if 0, never if negative.
	KeyWait time.Duration
	// HTTP is the client the host's own requests go through (cost.dev's prices); http.DefaultClient if nil.
	HTTP *http.Client
	// PricesURL is where the price list is fetched from; cost.dev's (price.URL) if "".
	PricesURL string
	// CloseWait is how long Close waits for what the host still has running (closeWait if 0): quitting never hangs
	// on one, and what's left is logged by name.
	CloseWait time.Duration
	// NoAutoName never starts the agent that names a session (SessionSpec.AutoName): for fakes that script each start.
	NoAutoName bool
	// SessionIDs makes a new session's id; hostcore.NewSessionID (short and random) if nil. A test gives one that
	// counts, so what it draws is the same each run.
	SessionIDs func() string
}

// Host hosts sessions.
type Host struct {
	opts  Options
	store *eventstore.Store
	log   *slog.Logger
	env   hostcore.Env
	kinds kinds
	edit  sync.Mutex // one read-modify-write of a session's state at a time (State.Mutate)
	ops   sessionOps // work on a session's worktrees, kept apart from its end

	// The parts, each in a package of its own; the host's API is written out on it, each method calling the part
	// that does the work (api.go).
	logs    *persist.Logs
	stats   *persist.Stats
	strip   *persist.Strip
	picks   *persist.Picks
	repos   *repos.Registry
	run     *agentrun.Runner
	boxes   *sandboxhost.Boxes
	code    *ship.Ships
	jobs    *jobs.Jobs
	utility *utility.Utilities
	reviews *aireview.Reviews
	work    *worktree.Worktrees

	prices *pricing.Pricing

	closed   chan struct{}
	going    hostcore.Jobs // the env's goroutines (hostcore.Env.Go)
	stopOnce sync.Once
	closeErr error
}

// New starts a host: it reads back every session it had.
func New(opts Options) (*Host, error) {
	if err := defaults(&opts); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(opts.Home, "sessions"), 0o700); err != nil {
		return nil, err
	}
	w := &Host{opts: opts, store: eventstore.New(), log: opts.Log, closed: make(chan struct{})}
	w.env = hostcore.Env{Home: opts.Home, Log: opts.Log, Clock: opts.Clock, Closed: w.closed, Work: &w.going, SessionIDs: opts.SessionIDs, Git: &sandbox.Guard{}}
	if err := w.parts(); err != nil {
		return nil, err
	}
	if err := w.logs.Restore(w.store); err != nil {
		return nil, err
	}
	w.strip = persist.NewStrip(opts.Home, opts.Log)
	if err := w.strip.Restore(w.store); err != nil {
		w.log.Warn("the tab strip as it was left", "err", err)
	}
	w.picks = persist.NewPicks(opts.Home, opts.Log)
	if err := w.picks.Restore(w.store); err != nil {
		w.log.Warn("the last agent picked", "err", err)
	}
	w.stats.RestoreUsage()
	w.store.Subscribe(core.Filter{}, w.logs.Record)
	w.strip.Track(w.store)
	w.picks.Track(w.store)
	w.settle()
	_ = w.emit(core.MachineChanged{Machine: w.machineState()})
	w.repos.EmitChanged()
	w.run.EmitRules()
	w.resumeHandedOver()
	return w, nil
}

func defaults(opts *Options) error {
	if opts.Home == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		opts.Home = filepath.Join(home, ".oriel")
	}
	if opts.Providers == nil {
		opts.Providers = &agent.Providers{}
	}
	if opts.Log == nil {
		opts.Log = slog.New(slog.DiscardHandler)
	}
	opts.Clock = clock.Or(opts.Clock)
	if opts.Load == nil {
		opts.Load = sysload.NewReader().Read
	}
	if opts.OrielBin == "" {
		opts.OrielBin, _ = os.Executable()
	}
	if opts.ReposDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			opts.ReposDir = filepath.Join(home, "src")
		}
	}
	return nil
}

// parts makes the host's parts, each given what it needs of the others in its Deps. This is the one place the parts
// meet, so it's the whole list of who calls whom:
//
//   - worktree: repos (Resolve, Add, Repos, Dir)
//   - agentrun: repos (Repos), stats (AccountOf, Record, UsageSampled), ship (PROpen), and the host's AddRepo,
//     ShipRename and NewBranch, which keep the notes in step
//   - sandboxhost: agentrun (RunAwaitingKey, GatewayTools, Sandbox, Sandboxes, AppendItem, SetAgent,
//     RestartWhenIdle), repos (Repos), its own Config, and the host's AddRepo
//   - ship: agentrun (RunAwaitingKey, Wake)
//   - jobs: sandboxhost (Config) and the host's Start
//   - utility: agentrun (AppTools, SignedOut)
//   - aireview: agentrun (Pack, Protected, SignedOut)
func (w *Host) parts() error {
	st := state{w}
	w.logs = persist.NewLogs(w.env, st)
	w.prices = pricing.New(w.env, pricing.Deps{Client: w.opts.HTTP, URL: w.opts.PricesURL})
	w.stats = persist.NewStats(w.env, st, w.opts.Providers, w.prices.Book)
	var err error
	if w.repos, err = repos.New(w.env, st, func() string { return w.opts.ReposDir }); err != nil {
		return err
	}
	w.work = worktree.New(w.env, st, worktree.Deps{Kinds: &w.kinds, Resolve: w.repos.Resolve, AddRepo: w.repos.Add,
		Repos: w.repos.Repos, ReposDir: w.repos.Dir, NotesFiles: w.notesFiles})
	w.run = agentrun.New(w.env, st, agentrun.Deps{Providers: w.opts.Providers, Kinds: &w.kinds,
		MCPServers:     w.mcpServers,
		Exec:           w.opts.Exec,
		Sandbox:        w.opts.Sandbox,
		Packs:          w.opts.Packs,
		KeyWait:        w.opts.KeyWait,
		Repos:          w.repos.Repos,
		AddRepo:        w.AddRepo,
		AccountOf:      w.stats.AccountOf,
		Record:         w.stats.Record,
		UsageSampled:   w.stats.UsageSampled,
		PROpen:         func(id core.SessionID, project, branch string) bool { return w.code.PROpen(id, project, branch) },
		RenameBranch:   w.ShipRename,
		NewBranch:      w.NewBranch,
		MachineChanged: func() { _ = w.emit(core.MachineChanged{Machine: w.machineState()}) },
		Prices:         w.prices})
	if w.boxes, err = sandboxhost.New(w.sandboxDeps()); err != nil {
		return err
	}
	w.code = ship.New(w.env, st, ship.Deps{Kinds: &w.kinds, RunAwaitingKey: w.run.RunAwaitingKey, Wake: w.run.Wake,
		BranchRenamed: worktree.BranchRenamed})
	w.jobs = jobs.New(w.env, st, jobs.Deps{Providers: w.opts.Providers, Start: w.Start,
		Sandboxed: func() bool { return w.opts.Sandbox != nil && w.boxes.Config().Default != "host" }})
	w.utility = utility.New(w.env, utility.Deps{Providers: w.opts.Providers, Exec: w.opts.Exec,
		Tools: w.run.AppTools, SignedOut: w.run.SignedOut})
	w.reviews = aireview.New(w.env, st, aireview.Deps{Providers: w.opts.Providers, Exec: w.opts.Exec, Kinds: &w.kinds,
		Pack: func(name string) (agent.Pack, bool) {
			if w.opts.Packs == nil {
				return agent.Pack{}, false
			}
			return w.run.Pack(name)
		},
		Protected: w.run.Protected, SignedOut: w.run.SignedOut})
	return nil
}

// sandboxDeps are what the host's sandboxes need of it.
func (w *Host) sandboxDeps() sandboxhost.Deps {
	return sandboxhost.Deps{Env: w.env, State: state{w},
		RunAwaitingKey: func(ctx context.Context, id core.SessionID, what, project string, fn func(ctx context.Context) error) error {
			return w.run.RunAwaitingKey(ctx, id, what, project, fn)
		},
		Config:          func() sandbox.Config { return w.boxes.Config() },
		Providers:       w.opts.Providers.List,
		GatewayTools:    w.run.GatewayTools,
		Factory:         w.opts.Sandbox,
		Live:            func(id core.SessionID) hostapi.Sandbox { return w.run.Sandbox(id) },
		Running:         func() []hostapi.Sandbox { return w.run.Sandboxes() },
		Repos:           func() []core.Repo { return w.repos.Repos() },
		AddRepo:         w.AddRepo,
		Note:            func(id core.SessionID, it core.Item) { w.run.AppendItem(id, it) },
		SetAgent:        func(id core.SessionID, fn func(a *core.AgentState)) { w.run.SetAgent(id, fn) },
		RestartWhenIdle: w.run.RestartWhenIdle}
}

// settle puts back what the last process left running when it ended without handing over.
func (w *Host) settle() {
	w.run.Settle()
	for _, se := range w.store.State().Sessions {
		w.reviews.Settle(se)
	}
}

// HandOver stops every agent for the next start to resume, then closes the host: Oriel quitting.
func (w *Host) HandOver() {
	defer w.env.Recover("HandOver", nil)
	w.run.HandOver()
	_ = w.Close()
}

// Store is the session host's state, which the app shares.
func (w *Host) Store() core.Store { return w.store }

// Close stops every agent, without handing them over, and closes the logs. Only the first call does anything.
func (w *Host) Close() error {
	w.stopOnce.Do(func() {
		defer w.env.Recover("Close", &w.closeErr)
		close(w.closed)
		w.run.Close()
		w.waitGoing()
		w.stats.Close()
		w.strip.Close()
		w.picks.Close()
		w.closeErr = errors.Join(w.closeErr, w.logs.Close())
	})
	return w.closeErr
}

// closeWait is how long closing waits for the host's goroutines by default.
const closeWait = 5 * time.Second

// waitGoing waits for the reviews and the env's goroutines to end, as they do once the host closes, but only for
// CloseWait: one that doesn't is logged by name and left, so a quit never hangs on it.
func (w *Host) waitGoing() {
	done := make(chan struct{})
	go func() {
		w.reviews.Wait()
		w.going.Wait()
		close(done)
	}()
	t := time.NewTimer(cmp.Or(w.opts.CloseWait, closeWait))
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
		w.log.Warn("closing without waiting any longer", "still running", strings.Join(w.going.Running(), ", "))
	}
}

// notesFiles are the files the providers' agents read a workspace's notes from (agent.NotesFiles).
func (w *Host) notesFiles() []string { return agent.NotesFiles(w.opts.Providers.List()) }

// Busy names the host's work under way off its callers that will end on its own: agents starting, resumes,
// notices. A test waits for none before it counts what that work does.
func (w *Host) busy() []string {
	return append(w.run.Starting(), w.going.Transient()...)
}

// emit applies an event to the host's state.
func (w *Host) emit(ev core.Event) error {
	if err := w.store.Apply(ev); err != nil {
		w.log.Warn("event rejected", "type", core.EventName(ev), "err", err)
		return err
	}
	return nil
}

// session is a copy of a session's state.
func (w *Host) session(id core.SessionID) (core.SessionState, error) {
	se, ok := w.store.State().Session(id)
	if !ok {
		return core.SessionState{}, core.NoSession(id)
	}
	return se.Snapshot(), nil
}

func (w *Host) restatus(id core.SessionID) { hostcore.Restatus(state{w}, id) }

// state is the host as its parts see it.
type state struct{ w *Host }

func (s state) Snapshot() core.State { return s.w.store.State() }

func (s state) Session(id core.SessionID) (core.SessionState, error) { return s.w.session(id) }

func (s state) Emit(ev core.Event) error { return s.w.emit(ev) }

func (s state) Mutate(id core.SessionID, fn func(se core.SessionState) error) error {
	s.w.edit.Lock()
	defer s.w.edit.Unlock()
	se, err := s.w.session(id)
	if err != nil {
		return err
	}
	return fn(se)
}

// mcpServers are the MCP servers a session's agent reaches of its own: in a sandbox, the gateway and those it carries;
// on this machine, the ones installed for its provider.
func (w *Host) mcpServers(se core.SessionState) []agent.MCPServer {
	if se.Agent.Sandboxed && w.boxes != nil {
		return append([]agent.MCPServer{{Name: sandboxhost.GatewayServer}}, w.boxes.MCPServers()...)
	}
	if w.opts.Providers == nil {
		return nil
	}
	if p, ok := w.opts.Providers.Get(se.Agent.Provider); ok {
		if s, ok := p.(agent.MCPInstalled); ok {
			return s.MCPServers()
		}
	}
	return nil
}
