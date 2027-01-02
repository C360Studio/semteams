// Package main implements the entry point for the SemTeams application.
// SemTeams is an always-on program manager for a configurable portfolio.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	_ "net/http/pprof" // Register pprof handlers on DefaultServeMux (served by service.MaybeStartPProf)
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semengine/metric"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/payloadregistry"
	"github.com/c360studio/semengine/pkg/lifecycle"
	"github.com/c360studio/semengine/pkg/projection"
	rulepkg "github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/service"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/cmd/semteams/approvalpause"
	"github.com/c360studio/semteams/cmd/semteams/backup"
	"github.com/c360studio/semteams/cmd/semteams/chain"
	"github.com/c360studio/semteams/cmd/semteams/chainpause"
	"github.com/c360studio/semteams/cmd/semteams/portfolio"
	"github.com/c360studio/semteams/cmd/semteams/portresolver"
	"github.com/c360studio/semteams/cmd/semteams/signin"
	"github.com/c360studio/semteams/cmd/semteams/tools/githubread"
	"github.com/c360studio/semteams/cmd/semteams/vocab"
	"github.com/c360studio/semteams/cmd/semteams/workgraph"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	"github.com/c360studio/semteams/internal/agentic/milestone"
	"github.com/c360studio/semteams/internal/agentic/rulefamily"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"
	"github.com/c360studio/semteams/internal/agentic/tools/executors"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
	"github.com/c360studio/semteams/internal/persona"
	"github.com/c360studio/semteams/internal/runtimecatalog"
)

// Build information. The Dockerfile and the Publish workflow set these via
// -ldflags "-X main.version=… -X main.commit=… -X main.buildDate=…"; a plain
// `go build` reports dev/unknown.
var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

const appName = "semteams"

// rulePackID names the rule pack whose stored rules the rule manager applies.
// It equals the rule component's pack_id in configs/*-bootstrap.json; the rule
// manager's Start refuses a mismatch, naming both packs.
const rulePackID = "semteams"

func main() {
	// Add panic recovery
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			_, _ = fmt.Fprintf(os.Stderr, "PANIC: %v\nStack trace:\n%s\n", r, string(buf[:n]))
			os.Exit(2)
		}
	}()

	// Run application with proper error handling
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	// 0. Register semantic vocabularies before config/rule validation —
	// beta.159 validates every authored predicate (rule fields/actions,
	// projection contracts, ownership claims) against the vocabulary
	// registry, and import side effects are not an authoring contract.
	// Register the agentic vocabulary directly (omitting unported
	// vocabulary/builtins and unused vocabulary/rulepacks), then the
	// SemTeams-local vocabulary (cmd/semteams/vocab).
	agvocab.Register()
	vocab.Register()

	// 0b. The operator commands backup, restore and export work on a deployment
	// that is not running, and start nothing (#532).
	if len(os.Args) > 1 && backup.IsCommand(os.Args[1]) {
		return runOperatorCommand(os.Args[1:])
	}

	// 1. Print banner
	printBanner()

	// 2. Parse and validate CLI flags
	cliCfg, shouldExit, err := parseCLI()
	if shouldExit || err != nil {
		return err
	}

	// 2.5. Start pprof server if debug mode enabled (before NATS - independent).
	// ADR-058 step 4: shared helper, deliberately NOT a Service (kept early so a
	// wedged boot stays profilable). Mirrors upstream cmd/semstreams/main.go.
	pprof := service.MaybeStartPProf(cliCfg.Debug, cliCfg.DebugPort, slog.Default())
	defer func() {
		if pprof == nil {
			return
		}
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = pprof.Shutdown(stopCtx)
	}()

	// 3. Load and validate configuration
	cfg, err := loadConfig(cliCfg.ConfigPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// Deliberate divergence from upstream cmd/semstreams/main.go step 3
	// (ADR-029 mirror note): upstream additionally runs
	// rulepackcap.ValidateConfig + graphresearch.ValidateConfig here.
	// SemTeams composes its packs in component config (rules_files +
	// projection_contracts) and wires no capability blocks, so both are
	// structural no-ops — omitted rather than mirrored. Revisit if a
	// capability block ever lands in a bootstrap.
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	// Sign-in is checked before anything is contacted (#491).
	signInSettings, err := checkSignIn(cliCfg.Validate)
	if err != nil {
		return err
	}

	if cliCfg.Validate {
		fmt.Println("✓ Configuration is valid")
		return nil
	}

	// 4. Connect to NATS (required - semteams cannot operate without NATS).
	// Reads the FILE configuration's nats.urls (docs/boot.md step 2).
	ctx, cancelRuntime := context.WithCancel(context.Background())
	defer cancelRuntime()
	natsClient, err := connectToNATSWithSpinner(ctx, cfg)
	if err != nil {
		return err
	}
	defer natsClient.Close(ctx)

	// 5. Create the full logger with NATS publisher (no nil, no mutation).
	// Reads the FILE configuration (log-forwarder exclude_sources): the logger
	// precedes the configuration manager (#407 D3). On a first boot the LOGS
	// stream does not exist until composeRuntime creates streams, so records
	// emitted while the configuration manager starts reach stdout only.
	logger := setupLogger(cliCfg.LogLevel, cliCfg.LogFormat, natsClient, cfg)
	slog.SetDefault(logger)

	slog.Info("SemTeams ready",
		"version", version,
		"commit", commit,
		"build_date", buildDate)

	// 6-11b. Configuration manager, then every later step from the effective
	// configuration (SemEngine docs/boot.md steps 3-8).
	rt, err := composeRuntime(ctx, cfg, natsClient, logger, cliCfg.PersonaFragmentsPath, cliCfg.PersonaOverlayPath)
	if err != nil {
		return err
	}
	defer stopConfigManager(rt.configManager)
	manager := rt.manager
	chainPauseHTTP := rt.chainPauseHTTP

	// 12. Register product HTTP middleware. Per beta.23: must run before
	// StartAll, since the framework reads the chain at server boot. The
	// chain checks who is calling and what they may do. See
	// cmd/semteams/middleware.go for the chain definition.
	//
	// Placement: after composeRuntime, whose effective platform names each
	// person, and before runWithSignalHandling. Moving it after StartAll
	// drops the chain, which would serve every route without sign-in.
	signIn := signin.New(signInSettings, rt.platform.Org, rt.platform.Platform, slog.Default())
	observer, err := newWorkObserver(rt.platform, rt.mutation, slog.Default())
	if err != nil {
		return err
	}
	manager.UseHTTPMiddleware(productMiddleware(signIn, chainPauseHTTP, observer.Routes(), slog.Default())...)

	// 13. Run application with signal handling
	services := servicesWithObserver{observer: observer, interval: workgraph.Interval, serviceLifecycle: servicesWithPeople{
		serviceLifecycle: manager,
		writePeople:      func(ctx context.Context) error { return signIn.WritePeople(ctx, rt.mutation) },
	}}
	return runWithSignalHandling(ctx, services, rt.rules, cliCfg.ShutdownTimeout)
}

// runOperatorCommand runs a command until it ends or a stop signal interrupts it.
func runOperatorCommand(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return backup.Run(ctx, args, version, os.Stdout)
}

// servicesWithPeople writes the people who may sign in to the graph once the
// services run, because graph-ingest is one of them. A failed write fails the
// start, so runUntilShutdown stops everything again.
type servicesWithPeople struct {
	serviceLifecycle
	writePeople func(context.Context) error
}

// StartAll starts the services and then writes the people.
func (s servicesWithPeople) StartAll(ctx context.Context) error {
	if err := s.serviceLifecycle.StartAll(ctx); err != nil {
		return err
	}
	return s.writePeople(ctx)
}

// servicesWithObserver runs the work observation (#531) while the services run.
// Starting it contacts nothing by itself, so GitHub cannot fail the start.
type servicesWithObserver struct {
	serviceLifecycle
	observer *workgraph.Observer
	interval time.Duration
}

// StartAll starts the services and then the observation, which also ends with
// ctx, the stop signal's context.
func (s servicesWithObserver) StartAll(ctx context.Context) error {
	if err := s.serviceLifecycle.StartAll(ctx); err != nil {
		return err
	}
	s.observer.Start(ctx, s.interval)
	return nil
}

// StopAll ends the observation before the graph it writes to. The services are
// stopped even when it does not end in time.
func (s servicesWithObserver) StopAll(ctx context.Context) error {
	observed := s.observer.Stop(ctx)
	return errors.Join(observed, s.serviceLifecycle.StopAll(ctx))
}

// newWorkObserver composes the observation from the portfolio document and the
// GitHub settings that github_read uses. It reads no issues without a token,
// because GitHub's GraphQL answers nobody without one.
func newWorkObserver(platform types.PlatformMeta, graph workgraph.Graph, logger *slog.Logger) (*workgraph.Observer, error) {
	cfg := workgraph.Config{
		Org: platform.Org, Platform: platform.Platform, Graph: graph, Logger: logger,
		OffReason:      envPortfolioPath + " is not set",
		NoIssuesReason: "no GitHub token: set " + envGitHubToken + " or " + envGitHubTokenFallback,
	}
	if path := strings.TrimSpace(os.Getenv(envPortfolioPath)); path != "" {
		document, err := portfolio.LoadFile(path)
		if err != nil {
			return nil, fmt.Errorf("load %s for the work observation: %w", envPortfolioPath, err)
		}
		cfg.Portfolio = document
	}
	if token := gitHubToken(); token != "" {
		cfg.Issues = githubread.NewHTTPClient(token, os.Getenv(envGitHubAPIURL), 0)
	}
	return workgraph.NewObserver(cfg), nil
}

// checkSignIn refuses to start unless sign-in is set up or switched off. With
// validateOnly, an unset variable is accepted: --validate checks a config file,
// and nothing is served. It then returns no settings.
func checkSignIn(validateOnly bool) (*signin.Settings, error) {
	value := os.Getenv(signin.EnvSignIn)
	if validateOnly && value == "" {
		return nil, nil
	}
	settings, err := signin.Load(value, os.Getenv(signin.EnvClientSecret), os.Getenv(envPortfolioPath))
	if err != nil {
		return nil, fmt.Errorf("sign-in: %w", err)
	}
	if settings.Off {
		slog.Warn("sign-in is off: anyone who can reach SemTeams has full access", "variable", signin.EnvSignIn)
	}
	return settings, nil
}

// stopConfigManager stops the configuration manager under a fresh bounded
// context, after the services have stopped.
func stopConfigManager(manager *config.Manager) {
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := manager.Stop(stopCtx); err != nil {
		slog.Warn("stop configuration manager", "error", err)
	}
}

// composedRuntime is what composeRuntime hands back to run(). effective,
// platform and wiring are the values every post-Start step consumed; the boot
// order test reads them.
type composedRuntime struct {
	configManager  *config.Manager
	manager        *service.Manager
	rules          *rulepkg.ConfigManager
	chainPauseHTTP *chainpause.HTTPHandler
	mutation       *projection.MutationClient
	effective      *config.Config
	platform       types.PlatformMeta
	wiring         effectiveWiring
}

// composeRuntime starts the configuration manager and composes every service
// from the effective configuration it holds, in SemEngine's boot order
// (docs/boot.md:21-37 at v0.1.0-alpha.16): Start, effective, streams,
// registrations, tools, ConfigureFromServices(effective.Services) with the
// platform from effective. cfg is the file configuration; only the
// configuration manager's construction and arbitration read it here (#407).
// On error the configuration manager, if started, is stopped.
func composeRuntime(
	ctx context.Context,
	cfg *config.Config,
	natsClient *natsclient.Client,
	logger *slog.Logger,
	personaRoot, personaOverlay string,
) (_ *composedRuntime, err error) {
	// 6. Rule manager; its key family registers before the configuration
	// manager starts (ADR-029).
	ruleManager, err := rulepkg.NewConfigManager(rulePackID, logger)
	if err != nil {
		return nil, fmt.Errorf("create rule manager: %w", err)
	}

	// 7. Configuration manager: constructed from, and arbitrated against, the
	// FILE configuration. From here on only `effective` is read
	// (docs/boot.md:37): it is the stored copy when the stored copy wins.
	metricsRegistry, effective, configManager, err := setupRemainingInfrastructure(ctx, cfg, natsClient, logger, ruleManager)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			stopConfigManager(configManager)
		}
	}()
	platform := extractPlatformMeta(effective)

	// 8. Streams from the effective configuration (stored components' ports).
	if err := ensureStreamsWithSpinner(ctx, effective, natsClient); err != nil {
		return nil, err
	}

	// 8b. Defaults on the effective clone, in memory only: never written to the
	// configuration bucket (#407 D2).
	ensureServiceManagerConfig(effective)
	ensureMetricsConfig(effective)

	// 8c. The shared tool registry and the lifecycle manager exist before the
	// catalog registers, because SemEngine hands neither to factories through
	// component.Dependencies (semengine#29): the agent-runtime factories and
	// the rule processor are bound to them at registration (manifest D2;
	// processor/rule/register.go:29,45). Executors are added in 9d, before
	// any factory runs.
	toolRegistry := agentictools.NewExecutorRegistry()
	lifecycleManager := lifecycle.NewManager(natsClient, logger)
	componentRegistry, manager, err := setupRegistriesAndManager(runtimecatalog.Wiring{
		Tools:     toolRegistry,
		Lifecycle: lifecycleManager,
		Rules:     rulefamily.Config{Platform: platform, Lifecycle: lifecycleManager, Logger: logger},
	})
	if err != nil {
		return nil, err
	}

	// 9a. Build the shared payload registry (framework first-party builtins +
	// SemTeams-local product payloads). Per beta.18 it is constructor-injected via
	// component.Dependencies.PayloadRegistry, so it must exist before services are
	// constructed. See buildPayloadRegistry for the full set + ADR references.
	payloadReg, err := buildPayloadRegistry()
	if err != nil {
		return nil, err
	}

	// Seed persona fragments before constructing the tool registry.
	personaMgr := loadPersonaFragments(ctx, natsClient, personaRoot, personaOverlay)

	// 9c. Wire the agent-run substrate: the shared Lifecycle harness Manager +
	// agent-run workflow (ADR-053 Phase 1) + the MilestoneSubscriber (observe-
	// only at beta.160 — terminal lifecycle mutations are product-rule work) +
	// the graph runtime's typed mutation client. Runs BEFORE
	// setupToolsAndPreprocessor because WireGraphRuntime returns the
	// static projection MutationClient that executors.RegisterBuiltins threads
	// into the builtin graph-writing tools — same order as upstream
	// cmd/semstreams/main.go (ADR-029). beta.160 removed the ownership
	// substrate (registries, heartbeaters, shutdown joins) wholesale; the
	// mutation client carries no background goroutines, so there is nothing to
	// defer here anymore.
	substrate, err := wireAgentRunSubstrate(ctx, manager, natsClient, lifecycleManager, platform, logger)
	if err != nil {
		return nil, err
	}

	// 9d–9g. Build + register tool executors, start the evidence preprocessor
	// (ADR-036 §Phase 2), and start the chain-pause subscriber (ADR-037 v1).
	// Extracted to keep run() under revive's function-length threshold while
	// keeping the ordering invariant: tools before svcDeps, preprocessors after.
	wiring := effectiveWiringFrom(effective, logger)
	chainPauseHTTP, err := setupToolsAndPreprocessor(ctx, toolRegistry, lifecycleManager, wiring, natsClient, platform, componentRegistry, personaMgr, ruleManager, substrate.mutation, slog.Default())
	if err != nil {
		return nil, err
	}

	// 9h. Product-shell slash commands. Registered before
	// configureAndCreateServices so agentic-dispatch loads them during
	// component construction. Commands are power-user shortcuts over the same
	// governed graph actions the UI exposes; they do not introduce a separate
	// execution plane.
	if err := registerProductCommands(platform, slog.Default()); err != nil {
		return nil, err
	}

	// 10. Create service dependencies, plumbing the shared registries so
	// every component constructed by the service manager sees the same
	// tool + payload registry instances.
	svcDeps := createServiceDependencies(natsClient, metricsRegistry, logger, platform, configManager, componentRegistry)
	svcDeps.PayloadRegistry = payloadReg

	// 11. Configure and create services
	if err := configureAndCreateServices(effective, manager, svcDeps); err != nil {
		return nil, err
	}

	// 11b. Validate each rule pack's local projection-contract composition and
	// inject the pack's contract-bound mutation client into the rule processor.
	// Done HERE — after configureAndCreateServices constructs the rule processor
	// (so the manager sees its ProjectionBinder) and BEFORE StartAll — never
	// from the hot-reload path (repeated binding reaches the processor's
	// one-time injection guard). beta.160: the bind is FAIL-CLOSED and a boot
	// gate, matching upstream §11b (ADR-029) — every composition, overlap, and
	// mutation-client injection error aborts boot. A silently-failed bind would
	// boot green with the reconcile_predicates lane never injected, and every
	// owned write (e.g. autoresearch/04c best-value upsert) would then fail at
	// runtime.
	if err := service.ConfigureRulePackMutations(manager); err != nil {
		return nil, fmt.Errorf("validate rule-pack composition: %w", err)
	}

	// 11c. Stored rules apply before any component starts (design D1;
	// SemEngine docs/boot.md:196-207): the rule manager reads the stored rule
	// set completely and applies it to the one rule processor the composition
	// built, so after a restart a stored disabled or edited rule cannot fire
	// its file-set action first. It takes exactly one processor; zero or two
	// fail the boot (processor/rule/config_manager.go:119-135). A refused
	// stored rule fails it too, naming the rule, before StartAll. No boot step
	// can fail between here and StartAll; StartAll's own failure stops the
	// rule manager (runUntilShutdown).
	if err := ruleManager.Start(ctx, service.ComponentsImplementing[*rulepkg.Processor](manager)); err != nil {
		return nil, fmt.Errorf("start rule configuration manager: %w", err)
	}

	return &composedRuntime{
		configManager:  configManager,
		manager:        manager,
		rules:          ruleManager,
		chainPauseHTTP: chainPauseHTTP,
		mutation:       substrate.mutation,
		effective:      effective,
		platform:       platform,
		wiring:         wiring,
	}, nil
}

// setupToolsAndPreprocessor groups the ordered tool-registry + evidence-
// preprocessor + chain-pause subscriber wiring so run()'s statement count
// stays under revive's function-length limit. Ordering within this function is
// load-bearing: tools must be registered before svcDeps is built; the
// preprocessors subscribe after tools so their triple-publishers are live.
//
// Returns the tool registry and the chain-pause HTTP handler. The HTTP handler
// is wired into productMiddleware by run() so it is registered before StartAll.
func setupToolsAndPreprocessor(
	ctx context.Context,
	toolRegistry *agentictools.ExecutorRegistry,
	lifecycleManager *lifecycle.Manager,
	wiring effectiveWiring,
	natsClient *natsclient.Client,
	platform types.PlatformMeta,
	componentRegistry *component.Registry,
	personaMgr *persona.Manager,
	ruleManager *rulepkg.ConfigManager,
	mutationClient *projection.MutationClient,
	logger *slog.Logger,
) (*chainpause.HTTPHandler, error) {
	// 9c. First-party tool executors. Pattern-B tools (create_rule, etc.)
	// each need their matching manager; nil manager → registerX skips.
	//
	// SkipBuiltins[bash, decide]:
	//   - bash (ADR-041 Phase 4): the product shell registers its own
	//     chain-scoped wrapper under the canonical "bash" name in
	//     registerProductTools (registerChainBash).
	//   - decide (ADR-060 §7 / #272): the product shell registers
	//     researchdecide.Executor under the canonical "decide" name in
	//     registerProductTools (registerResearchDecide) so decide.subtopics
	//     advertises minItems=1/maxItems=4 and enforces the 1..4 fan-out
	//     ceiling pre-mutation before delegating to DecideExecutor.

	restrictedDecideActions := wiring.restrictedDecideActions
	if err := executors.RegisterBuiltins(ctx, toolRegistry, executors.ToolDependencies{
		NATSClient:              natsClient,
		MutationClient:          mutationClient,
		Platform:                platform,
		Logger:                  logger,
		RuleManager:             ruleManager,
		PersonaManager:          personaMgr,
		ComponentRegistry:       componentRegistry,
		LoopsBucket:             wiring.loopsBucket,
		RestrictedDecideActions: restrictedDecideActions,
		SkipBuiltins:            []string{"bash", "decide"},
	}); err != nil {
		return nil, fmt.Errorf("register builtin tools: %w", err)
	}

	// 9d. Product-shell-local tool executors (add_source_repo,
	// emit_research_artifact, emit_plan, researchdecide wrapper,
	// chain-scoped bash wrapper).
	// Each tool's registration comment lives in registerProductTools;
	// see ADR-029 + tools/README.md for discipline. The dev-via-spec-arc
	// executors (emit_dev_via_spec_artifact, builder_decide,
	// bootstrap_workspace) retired in the ADR-042 MVP-7 follow-up sweep.
	if err := registerProductTools(toolRegistry, natsClient, platform, wiring.storageBuckets, restrictedDecideActions, logger); err != nil {
		return nil, fmt.Errorf("register product tools: %w", err)
	}

	// 9e. Chain-pause subscriber + HTTP handler (ADR-037 v1).
	// Subscribes to agent.failed.> and stamps §D5 audit triples when a
	// managed-arc loop fails. Returns the HTTP handler for POST
	// /teams-loop/chain-pause/decide — mounted in productMiddleware.
	chainPauseHTTP, err := startChainPauseSubscriber(ctx, wiring.loopFailedSubject, natsClient, platform, lifecycleManager, ruleManager, toolRegistry, logger)
	if err != nil {
		return nil, fmt.Errorf("start chain-pause subscriber: %w", err)
	}

	// 9f. Approval-pause subscriber (ADR-053 §4c PR-1). Subscribes to
	// agent.approval_pending.> and stamps agent.run.approval-pending on the run
	// entity when an in-run loop's gated tool call pauses the loop, so rule
	// agent-run/12 can transition the run executing→awaiting_approval (the
	// run-phase reflection of the loop-level approval_required gate). No HTTP
	// surface — the approve/reject decision reuses the existing dispatch
	// POST /teams-dispatch/loops/{id}/approval (ADR-030); PR-2 will add the
	// resume-marker half.
	if err := startApprovalPauseSubscriber(ctx, wiring.approvalPendingSubject, wiring.approvalResponseSubject, natsClient, platform, logger); err != nil {
		return nil, fmt.Errorf("start approval-pause subscriber: %w", err)
	}

	// 9g. (ADR-053) The hand-rolled chain milestone stampers were RETIRED
	// here — they wrote chain.* projections onto the canonical
	// chain.agent.execution.<id> entity, which is now owned exclusively by
	// the agent-run lifecycle substrate (run_scope=new mint + the agent-run
	// transition rules). The dual-write was the adoption-plan hedge; keeping
	// it meant the DispatchedStamper raced the mint for the same entity and
	// the lifecycle-attach CAS lost, so no run was ever minted. Removing the
	// stampers makes agent-run the sole writer of the run entity. The
	// resolver/lineage helpers survive for chainbash + the sandbox tools
	// (migrated to typed RunID in the follow-up slice).
	return chainPauseHTTP, nil
}

// startChainPauseSubscriber builds the chain-pause pauser + decision handler,
// starts the NATS subscriber on agent.failed.>, and returns the HTTP handler
// for POST /teams-loop/chain-pause/decide. ADR-037 v1 — operator authority only.
//
// TODO(adr-037-d3): When chain_failure_authority config field lands, validate
// at config-load that only "operator" is accepted in v1. "coordinator" / "auto"
// must reject with explicit migration message.
func startChainPauseSubscriber(
	ctx context.Context,
	loopFailedSubject string,
	natsClient *natsclient.Client,
	platform types.PlatformMeta,
	runs agentrun.MintableManager,
	rules chainpause.RuleReader,
	tools chainpause.ToolLister,
	logger *slog.Logger,
) (*chainpause.HTTPHandler, error) {
	triplePublisher := agentictools.NewNATSTriplePublisher(natsClient)
	taskPublisher := chainpause.NewNATSTaskPublisher(natsClient)

	// ADR-038 PR B Phase 3: chainpause writes §D5 audit triples on the canonical
	// chain entity. ADR-053 Phase 5 (semstreams#250): the Pauser reads the run
	// anchor straight off the LoopFailedEvent (event.RunEntityID); the
	// DecisionHandler — which only has an HTTP-body failed_loop_id, no event —
	// reads the failed loop entity's agent.run.entity-id via a single graph read.
	// No more ancestry-walk Resolver.
	pauser := chainpause.NewPauser(triplePublisher)
	sub := chainpause.NewSubscriber(pauser, loopFailedSubject, logger)
	if err := sub.Start(ctx, natsClient); err != nil {
		return nil, fmt.Errorf("subscribe to agent.failed events: %w", err)
	}
	logger.Info("chain-pause subscriber started",
		slog.String("org", platform.Org),
		slog.String("platform", platform.Platform),
		slog.String("loop_failed_subject", loopFailedSubject))

	chainEntityReader := chain.NewNATSEntityReader(natsClient, chain.DefaultGraphQueryEntitySubject)
	// SUBSCRIBE-side (agent.failed wildcard): config-derived (effectiveWiringFrom).
	// REQUEST-side (graph.query.entity literal): constant — see
	// startChainMilestoneSubscribers for the same rationale. A retry mints its
	// linked run with the lifecycle manager and reads its pack's first step
	// from the effective rule set (openspec/changes/archive/2026-12-12-chainpause-retry-run).
	decisionHandler := chainpause.NewDecisionHandler(chainpause.DecisionDeps{
		Publisher: triplePublisher,
		Tasks:     taskPublisher,
		Entities:  chainEntityReader,
		Runs:      runs,
		Rules:     rules,
		Tools:     tools,
		Platform:  platform,
		Logger:    logger,
	})
	httpHandler := chainpause.NewHTTPHandler(decisionHandler, logger)
	return httpHandler, nil
}

// startApprovalPauseSubscriber wires the ADR-053 §4c PR-1 approval-pause subscriber:
// it subscribes to agent.approval_pending.> (the loop-level tool-gate event, which
// carries only the loop id — NO run anchor, unlike the #250 LoopFailedEvent), reads
// the gated loop's run anchor via a single graph entity read, and stamps
// agent.run.approval-pending on the run entity so rule agent-run/12 transitions the
// run executing→awaiting_approval. Mirrors startChainPauseSubscriber's wiring.
//
// SUBSCRIBE-side (agent.approval_pending wildcard): config-derived via portresolver.
// REQUEST-side (graph.query.entity literal): constant — same rationale as
// startChainPauseSubscriber. A run-less gated loop (front-door coordinator) resolves
// no anchor and is a no-op.
func startApprovalPauseSubscriber(ctx context.Context, approvalPendingSubject, approvalResponseSubject string, natsClient *natsclient.Client, platform types.PlatformMeta, logger *slog.Logger) error {
	approvalProjection, err := approvalpause.NewNATSProjection(natsClient, platform.Org, platform.Platform)
	if err != nil {
		return fmt.Errorf("approval projection: %w", err)
	}
	entityReader := chain.NewNATSEntityReader(natsClient, chain.DefaultGraphQueryEntitySubject)

	// PAUSE subject (agent.approval_pending, published by teams-loop) + RESUME
	// subject (agent.approval_response, published by teams-dispatch's approval
	// endpoint). Both config-derived via portresolver (effectiveWiringFrom);
	// REQUEST-side graph read uses the literal constant (same rationale as
	// startChainPauseSubscriber).
	pauser := approvalpause.NewPauser(entityReader, approvalProjection, platform.Org, platform.Platform)
	sub := approvalpause.NewSubscriber(pauser, approvalPendingSubject, approvalResponseSubject, logger)
	if err := sub.Start(ctx, natsClient); err != nil {
		return fmt.Errorf("subscribe to agent.approval_pending/response events: %w", err)
	}
	logger.Info("approval-pause subscriber started",
		slog.String("org", platform.Org),
		slog.String("platform", platform.Platform),
		slog.String("approval_pending_subject", approvalPendingSubject),
		slog.String("approval_response_subject", approvalResponseSubject))
	return nil
}

// loadPersonaFragments seeds the PERSONAS KV bucket from a directory
// tree shaped <root>/<role>/*.md and returns the manager so it can be
// threaded into executors.RegisterBuiltins. Non-fatal on init failure —
// callers must nil-check the return before relying on it.
//
// When overlay != "", a SECOND tree is loaded after the base. LoadFromDirectory
// upserts fragments keyed by <role>/<file-stem>, so an overlay fragment with the
// same id OVERWRITES the base one and a new-id fragment is ADDED. This is the
// deployment-mode persona-variant seam (ADR-029 product-shell wiring): e.g. the
// autonomous coordinator overlay ADDS coordinator/12-autonomous-clarification-
// policy.md for deployments that bar ask_user via
// agentic-tools.restricted_decide_actions (ADR-053 §4b), so the coordinator
// resolves ambiguity with respond_direct upfront instead of attempting a
// rejected ask_user. The base tree stays the interactive default.
//
// NOTE on assembly order: the digit filename prefix (00/10/12/…) is a
// human-readable convention, NOT a framework-enforced sort key — the file
// loader sets no Category/Priority, and the prompt registry sorts only on those,
// so same-category fragments assemble in non-deterministic order. Overlay
// fragments must therefore be SELF-CONTAINED (the autonomous fragment states its
// own policy in full; it does not rely on appearing after the base contract).
//
// A non-empty overlay that does NOT resolve to a directory is logged loudly and
// skipped (base persona only) — upstream LoadFromDirectory treats a missing dir
// as a no-op (returns nil), so without this guard a typo'd overlay path would
// boot the policy-gated deployment on the wrong persona with no product-shell
// signal.
func loadPersonaFragments(ctx context.Context, natsClient *natsclient.Client, root, overlay string) *persona.Manager {
	if root == "" {
		slog.Debug("persona fragments path empty, skipping load")
		return nil
	}
	mgr, err := persona.NewManager(ctx, natsClient)
	if err != nil {
		slog.Warn("persona manager init failed; persona CRUD tools and fragment loading disabled",
			"error", err)
		return nil
	}
	slog.Info("loading persona fragments", "root", root)
	if err := persona.LoadFromDirectory(ctx, root, mgr, slog.Default()); err != nil {
		slog.Warn("persona fragment loader reported errors",
			"path", root,
			"error", err)
		// Return the manager anyway — partial load is better than no persona
		// CRUD tooling and the caller already logged the specifics.
	}
	if overlay != "" {
		if fi, statErr := os.Stat(overlay); statErr != nil || !fi.IsDir() {
			slog.Warn("persona overlay path does not resolve to a directory; overlay NOT applied (base persona only) — check -persona-overlay / SEMTEAMS_PERSONA_OVERLAY_PATH",
				"path", overlay,
				"error", statErr)
		} else {
			slog.Info("applying persona overlay (overwrites/adds same-id fragments)", "overlay", overlay)
			if err := persona.LoadFromDirectory(ctx, overlay, mgr, slog.Default()); err != nil {
				slog.Warn("persona overlay loader reported errors",
					"path", overlay,
					"error", err)
			}
		}
	}
	return mgr
}

// effectiveWiring is every setting the tool and pause wiring reads from the
// configuration. effectiveWiringFrom builds it once from the effective
// configuration so no tool or subscriber reads the file copy (#407 D1).
type effectiveWiring struct {
	restrictedDecideActions []string
	loopsBucket             string
	storageBuckets          map[string]string
	loopFailedSubject       string
	approvalPendingSubject  string
	approvalResponseSubject string
}

func effectiveWiringFrom(effective *config.Config, logger *slog.Logger) effectiveWiring {
	return effectiveWiring{
		restrictedDecideActions: extractRestrictedDecideActions(effective, logger),
		loopsBucket:             extractLoopsBucket(effective),
		storageBuckets:          extractStorageBuckets(effective),
		loopFailedSubject:       portresolver.SubjectOrDefault(effective, "teams-loop", "agent.failed", chainpause.DefaultLoopFailedSubject),
		approvalPendingSubject:  portresolver.SubjectOrDefault(effective, "teams-loop", "agent.approval_pending", approvalpause.DefaultApprovalPendingSubject),
		approvalResponseSubject: portresolver.SubjectOrDefault(effective, "teams-dispatch", "agent.approval_response", approvalpause.DefaultApprovalResponseSubject),
	}
}

// extractLoopsBucket resolves stateful tools against their declared authority
// port. An absent override leaves RegisterBuiltins on the framework default.
func extractLoopsBucket(cfg *config.Config) string {
	for _, cc := range cfg.Components {
		if cc.Name != "agentic-tools" || !cc.Enabled {
			continue
		}
		var declared struct {
			Ports *component.PortConfig `json:"ports"`
		}
		if err := json.Unmarshal(cc.Config, &declared); err != nil || declared.Ports == nil {
			continue
		}
		for _, port := range declared.Ports.Inputs {
			if port.Name == "agent_loops" {
				if kv, ok := port.Config.(component.KVReadPort); ok {
					return kv.Bucket
				}
			}
		}
	}
	return ""
}

// extractStorageBuckets maps logical trajectory StorageInstance names (e.g.
// "agent-content-store" or the objectstore component instance name) to their
// configured JetStream ObjectStore bucket names so NATSToolResultResolver
// follows TrajectoryFactV1.Evidence.StorageInstance without hardcoding (#271 M6).
func extractStorageBuckets(cfg *config.Config) map[string]string {
	if cfg == nil || len(cfg.Components) == 0 {
		return nil
	}
	buckets := make(map[string]string)
	for instName, cc := range cfg.Components {
		if !cc.Enabled {
			continue
		}
		switch cc.Name {
		case "objectstore":
			var ocfg struct {
				BucketName string `json:"bucket_name"`
			}
			if err := json.Unmarshal(cc.Config, &ocfg); err == nil && ocfg.BucketName != "" {
				buckets[instName] = ocfg.BucketName
				buckets[cc.Name] = ocfg.BucketName
				if _, exists := buckets["agent-content-store"]; !exists {
					buckets["agent-content-store"] = ocfg.BucketName
				}
			}
		case "agentic-loop":
			var lcfg struct {
				ContentBucketName string `json:"content_bucket_name"`
			}
			if err := json.Unmarshal(cc.Config, &lcfg); err == nil && lcfg.ContentBucketName != "" {
				buckets["agent-content-store"] = lcfg.ContentBucketName
				buckets[lcfg.ContentBucketName] = lcfg.ContentBucketName
			}
		}
	}
	if len(buckets) == 0 {
		return nil
	}
	return buckets
}

// extractRestrictedDecideActions reads the deployment-level decide-action
// restriction policy (semstreams#239, beta.104) from the agentic-tools
// component config. The decide tool bars these action names for EVERY
// coordinator task — front-door and rule-spawned alike — composing with and
// taking precedence over the per-task action_allowlist. This is the
// run-level CLARIFICATION POLICY seam (ADR-053 Phase 4b): empty = interactive
// (ask_user available, the default); ["ask_user"] = autonomous (the
// coordinator must resolve without deferring to the user). The framework owns
// the generic restrict-list; this product maps its run mode onto it.
//
// Independent reimplementation of upstream cmd/semstreams/main.go per ADR-029
// — not an import. A malformed policy is logged (not silently dropped) so an
// operator-requested gate never disappears unnoticed.
func extractRestrictedDecideActions(cfg *config.Config, logger *slog.Logger) []string {
	for _, cc := range cfg.Components {
		if cc.Name != "agentic-tools" || !cc.Enabled {
			continue
		}
		var tcfg struct {
			RestrictedDecideActions []string `json:"restricted_decide_actions"`
		}
		if err := json.Unmarshal(cc.Config, &tcfg); err != nil {
			logger.Warn("agentic-tools config unparseable for restricted_decide_actions — clarification policy NOT applied",
				"error", err)
			continue
		}
		if len(tcfg.RestrictedDecideActions) > 0 {
			return tcfg.RestrictedDecideActions
		}
	}
	return nil
}

// parseCLI parses and validates CLI flags.
func parseCLI() (*CLIConfig, bool, error) {
	cliCfg := parseFlags()
	if err := validateFlags(cliCfg); err != nil {
		return nil, false, fmt.Errorf("invalid flags: %w", err)
	}

	if cliCfg.ShowVersion {
		fmt.Printf("%s version %s (commit %s, built %s)\n", appName, version, commit, buildDate)
		return nil, true, nil
	}

	if cliCfg.ShowHelp {
		printHelp()
		return nil, true, nil
	}

	return cliCfg, false, nil
}

// connectToNATSWithSpinner connects to NATS with a spinner for user feedback.
// NATS is a hard requirement - semteams cannot operate without it.
func connectToNATSWithSpinner(ctx context.Context, cfg *config.Config) (*natsclient.Client, error) {
	spinner := NewSpinner("Connecting to NATS...")
	spinner.Start()

	natsClient, err := createNATSClient(cfg)
	if err != nil {
		spinner.StopWithError(err)
		return nil, fmt.Errorf("create NATS client: %w", err)
	}

	if err := natsClient.Connect(ctx); err != nil {
		spinner.StopWithError(err)
		return nil, fmt.Errorf("connect to NATS: %w", err)
	}

	connCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if err := natsClient.WaitForConnection(connCtx); err != nil {
		spinner.StopWithError(err)
		return nil, fmt.Errorf("NATS connection timeout: %w", err)
	}

	spinner.Stop()
	return natsClient, nil
}

// ensureStreamsWithSpinner creates JetStream streams with a spinner for user feedback.
func ensureStreamsWithSpinner(ctx context.Context, cfg *config.Config, natsClient *natsclient.Client) error {
	spinner := NewSpinner("Creating JetStream streams...")
	spinner.Start()

	// Use a quiet logger for stream creation (we have the spinner for feedback)
	quietLogger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	streamsManager := config.NewStreamsManager(natsClient, quietLogger)

	if err := streamsManager.EnsureStreams(ctx, cfg); err != nil {
		spinner.StopWithError(err)
		return fmt.Errorf("ensure streams: %w", err)
	}

	spinner.Stop()
	return nil
}

// setupRemainingInfrastructure creates metrics and starts the config manager,
// returning the effective configuration it holds after Start (a deep copy:
// the stored copy when it wins over the file, with the minted platform ID).
func setupRemainingInfrastructure(
	ctx context.Context,
	cfg *config.Config,
	natsClient *natsclient.Client,
	logger *slog.Logger,
	ruleManager *rulepkg.ConfigManager,
) (*metric.MetricsRegistry, *config.Config, *config.Manager, error) {
	// Create metrics registry
	metricsRegistry := metric.NewMetricsRegistry()

	// Create and start config manager
	configManager, err := config.NewConfigManager(cfg, natsClient, logger, config.WithKeyFamily(ruleManager.KeyFamily()))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create config manager: %w", err)
	}

	if err := configManager.Start(ctx); err != nil {
		return nil, nil, nil, fmt.Errorf("start config manager: %w", err)
	}

	// Config.Start mints the durable platform suffix; all writers use that identity.
	return metricsRegistry, configManager.GetConfig().Get(), configManager, nil
}

// createNATSClient creates a NATS client from config.
func createNATSClient(cfg *config.Config) (*natsclient.Client, error) {
	natsURLs := "nats://localhost:4222"

	// Environment variable override takes precedence
	if envURL := os.Getenv("SEMTEAMS_NATS_URLS"); envURL != "" {
		natsURLs = envURL
	} else if len(cfg.NATS.URLs) > 0 {
		natsURLs = strings.Join(cfg.NATS.URLs, ",")
	}

	return natsclient.NewClient(natsURLs)
}

// extractPlatformMeta extracts platform identity from config.
func extractPlatformMeta(cfg *config.Config) types.PlatformMeta {

	return types.PlatformMeta{
		Org:      cfg.Platform.Org,
		Platform: cfg.Platform.ID,
	}
}

// setupRegistriesAndManager creates registries and service manager. It reads
// no configuration; service defaults are applied by composeRuntime.
// The product catalog selects factories implemented by frozen SemStreams.
func setupRegistriesAndManager(wiring runtimecatalog.Wiring) (*component.Registry, *service.Manager, error) {
	componentRegistry := component.NewRegistry()

	if err := runtimecatalog.RegisterComponents(componentRegistry, wiring); err != nil {
		return nil, nil, fmt.Errorf("register framework components: %w", err)
	}

	factories := componentRegistry.ListFactories()
	slog.Info("Component factories registered", "count", len(factories))

	serviceRegistry := service.NewServiceRegistry()
	if err := service.RegisterAll(serviceRegistry); err != nil {
		return nil, nil, fmt.Errorf("register services: %w", err)
	}

	manager := service.NewServiceManager(serviceRegistry)

	return componentRegistry, manager, nil
}

// ensureServiceManagerConfig ensures service-manager config exists with defaults
func ensureServiceManagerConfig(cfg *config.Config) {
	if cfg.Services == nil {
		cfg.Services = make(types.ServiceConfigs)
	}

	if _, exists := cfg.Services["service-manager"]; !exists {
		slog.Debug("Adding default service-manager config")
		defaultConfig := map[string]any{
			"http_port":  8080,
			"swagger_ui": true,
			"server_info": map[string]string{
				"title":       "SemTeams API",
				"description": "Always-on program manager for a configurable portfolio",
				"version":     version,
			},
		}
		defaultConfigJSON, _ := json.Marshal(defaultConfig)
		cfg.Services["service-manager"] = types.ServiceConfig{
			Enabled: true,
			Config:  defaultConfigJSON,
		}
		slog.Debug("Service-manager config added", "enabled", true)
	} else {
		slog.Debug("Service-manager config already exists", "enabled", cfg.Services["service-manager"].Enabled)
	}
}

// ensureMetricsConfig ensures metrics service is always present with defaults.
// Observability should not be opt-in — metrics are critical for tuning and SLA validation.
func ensureMetricsConfig(cfg *config.Config) {
	if _, exists := cfg.Services["metrics"]; !exists {
		slog.Debug("Adding default metrics config")
		// beta.160 metrics service config is strict-decoded: port + path
		// only (include_go_metrics retired).
		defaultConfig := map[string]any{
			"port": 9090,
			"path": "/metrics",
		}
		defaultConfigJSON, _ := json.Marshal(defaultConfig)
		cfg.Services["metrics"] = types.ServiceConfig{
			Enabled: true,
			Config:  defaultConfigJSON,
		}
		slog.Debug("Metrics config added", "port", 9090)
	}
}

// createServiceDependencies creates the Dependencies struct for services
func createServiceDependencies(
	natsClient *natsclient.Client,
	metricsRegistry *metric.MetricsRegistry,
	logger *slog.Logger,
	platform types.PlatformMeta,
	configManager *config.Manager,
	componentRegistry *component.Registry,
) *service.Dependencies {
	return &service.Dependencies{
		NATSClient:        natsClient,
		MetricsRegistry:   metricsRegistry,
		Logger:            logger,
		Platform:          platform,
		Manager:           configManager,
		ComponentRegistry: componentRegistry,
	}
}

// buildPayloadRegistry constructs the shared payload registry from the product
// catalog's framework owners (message, agentic, objectstore, lifecycle, and
// inference), then layers SemTeams-local payloads on top. It must exist before
// services are constructed because it is injected via
// component.Dependencies.PayloadRegistry.
func buildPayloadRegistry() (*payloadregistry.Registry, error) {
	reg := payloadregistry.New()
	if err := runtimecatalog.RegisterPayloads(reg); err != nil {
		return nil, fmt.Errorf("register builtin payloads: %w", err)
	}
	if err := registerProductPayloads(reg); err != nil {
		return nil, fmt.Errorf("register product payloads: %w", err)
	}
	return reg, nil
}

// wireAgentRunSubstrate builds the shared Lifecycle harness Manager (ADR-047),
// wires the beta.160 graph runtime (typed mutation client over the canonical
// semstreams.graph.mutation/v1 port), registers the agent-run workflow
// (ADR-053 D2), and wires the MilestoneSubscriber as a Service. It plumbs the
// Manager onto svcDeps.LifecycleManager so the rule processor factory installs
// it (its Setup calls SetLifecycleManager when deps.LifecycleManager is
// non-nil); with that, lifecycle_* rule actions and
// $entity.triple.agent.run.entity-id resolve at evaluation time instead of
// failing closed.
//
// beta.160 graph foundation cutover: the ADR-056 ownership substrate
// (registries, owner-token leases, heartbeaters, OWNER_PRESENCE, the shutdown
// cancel+join) is deleted upstream — replaced by local projection.Contract
// intent validated per-mutation with CAS revisions at the graph authority.
// service.WireGraphRuntime creates the static MutationClient (threaded into
// executors.RegisterBuiltins at §9d) and no background coordination service,
// so this helper returns nothing that needs deferring. Mirrors upstream
// cmd/semstreams/main.go §9–10d (ADR-029) — the helper only exists to keep
// run() under revive's function-length limit, NOT a semantic divergence.
//
// The MilestoneSubscriber is observe-only at beta.160: it subscribes
// agent.complete.*/agent.failed.*, pre-resolves the run, and fans out to
// registered product handlers — it no longer carries a TriplePublisher and no
// longer auto-transitions a dispatched root run to failed/cancelled (the old
// dispatched-zombie-prevention fallback). Terminal run transitions are the
// agent-run rule pack's job (configs/rules/agent-run/); the dispatched-root
// gap is audited in the beta.160 config-migration pass.
func wireAgentRunSubstrate(
	ctx context.Context,
	manager *service.Manager,
	natsClient *natsclient.Client,
	mgr *lifecycle.Manager,
	platform types.PlatformMeta,
	logger *slog.Logger,
) (agentRunSubstrate, error) {
	substrate := agentRunSubstrate{lifecycle: mgr}

	mutationClient, err := service.WireGraphRuntime(ctx, natsClient, logger, builtinProjectionContracts()...)
	if err != nil {
		return substrate, fmt.Errorf("wire graph runtime: %w", err)
	}
	substrate.mutation = mutationClient

	if err := agentrun.Register(mgr); err != nil {
		return substrate, fmt.Errorf("register agent-run workflow: %w", err)
	}

	// ADR-053 Phase 4a — the agent-run MilestoneSubscriber (observe-only; see
	// the doc comment) under the ServiceManager's ordered shutdown. Its Start
	// aborts boot on a genuine consumer-start failure; the stream-absent case
	// graceful-skips inside the subscriber (gh#246). Mirrors upstream
	// cmd/semstreams/main.go §10d (ADR-029). RegisterInstance is fallible at
	// beta.160 (rejected after the service set is sealed).
	sub := agentrun.NewMilestoneSubscriber(mgr, agentrun.NewNATSLoopTripleReader(natsClient),
		platform.Org, platform.Platform, logger)
	if err := manager.RegisterInstance("milestone", milestone.NewService(sub, natsClient,
		agentrun.StartConfig{StreamName: agentrun.AgentStreamName}, logger)); err != nil {
		return substrate, fmt.Errorf("register milestone service: %w", err)
	}

	return substrate, nil
}

// agentRunSubstrate bundles what wireAgentRunSubstrate hands back to run():
// the Lifecycle harness Manager (threaded into svcDeps at §10) and the static
// projection MutationClient (threaded into executors.RegisterBuiltins at §9d).
type agentRunSubstrate struct {
	lifecycle *lifecycle.Manager
	mutation  *projection.MutationClient
}

// builtinProjectionContracts uses the public framework contracts so domain/system
// ordering and typed birth schemas cannot drift in a product-shell copy, and
// adds SemTeams' own contracts for the people who may sign in and for work.
func builtinProjectionContracts() []projection.Contract {
	return append(workgraph.Contracts(), agentic.LoopExecutionContract(), agentic.LessonContract(), signin.PersonContract())
}

// configureAndCreateServices configures the manager and creates all services
func configureAndCreateServices(
	cfg *config.Config,
	manager *service.Manager,
	svcDeps *service.Dependencies,
) error {
	slog.Debug("Configuring Manager")
	if err := manager.ConfigureFromServices(cfg.Services, svcDeps); err != nil {
		return fmt.Errorf("configure service manager: %w", err)
	}

	// beta.160: ConfigureFromServices creates every enabled configured
	// service itself — a second per-service CreateService loop (the
	// pre-160 shape) double-registers and aborts boot. Mirrors upstream
	// cmd/semstreams/main.go configureAndCreateServices (ADR-029).
	return nil
}

// runWithSignalHandling starts services and handles shutdown signals
func runWithSignalHandling(
	ctx context.Context,
	manager serviceLifecycle,
	rules ruleLifecycle,
	shutdownTimeout time.Duration,
) error {
	slog.Debug("Setting up signal handling")
	signalCtx, signalCancel := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer signalCancel()

	return runUntilShutdown(signalCtx, manager, rules, shutdownTimeout)
}

type serviceLifecycle interface {
	StartAll(context.Context) error
	StopAll(context.Context) error
}

// ruleLifecycle is the started rule configuration manager's stop.
type ruleLifecycle interface {
	Stop(context.Context) error
}

// runUntilShutdown starts the services and stops them once ctx, the stop signal's
// context, ends. ctx bounds StartAll only (SemEngine service/service_manager.go:355
// at v0.1.0-beta.1): a signal during boot ends StartAll with an error, and a
// signal after it stops nothing by itself; shutdown does, on fresh contexts.
// A failed StartAll still stops the rule manager and the services: SemEngine's
// StopAll reruns a rollback that itself failed (docs/boot.md, step 10).
func runUntilShutdown(
	ctx context.Context,
	manager serviceLifecycle,
	rules ruleLifecycle,
	shutdownTimeout time.Duration,
) error {
	slog.Info("Starting all services")
	if err := manager.StartAll(ctx); err != nil {
		return errors.Join(fmt.Errorf("start services: %w", err), shutdown(manager, rules, shutdownTimeout))
	}
	slog.Info("All services started successfully")

	<-ctx.Done()
	slog.Info("Received shutdown signal")

	if err := shutdown(manager, rules, shutdownTimeout); err != nil {
		return fmt.Errorf("graceful shutdown failed: %w", err)
	}

	slog.Info("SemTeams shutdown complete")
	return nil
}

// shutdown stops the rule manager first, so no stored change reaches a
// stopping processor, then the services; StopAll is attempted even when the
// rule manager's Stop fails. Each gets a fresh context bounded by timeout
// (design D1; SemEngine docs/boot.md:216-226). Both errors are reported.
func shutdown(manager serviceLifecycle, rules ruleLifecycle, timeout time.Duration) error {
	var errs []error
	if rules != nil {
		ruleCtx, cancel := context.WithTimeout(context.Background(), timeout)
		if err := rules.Stop(ruleCtx); err != nil {
			errs = append(errs, fmt.Errorf("stop rule configuration manager: %w", err))
		}
		cancel()
	}
	stopCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := manager.StopAll(stopCtx); err != nil {
		errs = append(errs, fmt.Errorf("stop services: %w", err))
	}
	return errors.Join(errs...)
}

// printHelp prints help information
func printHelp() {
	printDetailedHelp()
}

// loadConfig loads configuration from the specified file path
func loadConfig(path string) (*config.Config, error) {
	loader := config.NewLoader()
	cfg, err := loader.LoadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	return cfg, nil
}
