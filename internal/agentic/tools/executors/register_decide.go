package executors

import (
	"fmt"
	"log/slog"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/natsclient"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"
)

// registerDecide wires the coordinator's decide terminal tool. The tool
// publishes triples via the graph.mutation.triple.append NATS surface (same
// path rule actions use). A registry-level failure (duplicate name)
// returns the error so RegisterBuiltins can surface it at boot.
func registerDecide(tools *agentictools.ExecutorRegistry, natsClient *natsclient.Client, platform component.PlatformMeta, restrictedDecideActions []string, logger *slog.Logger) error {
	publisher := agentictools.NewNATSTriplePublisher(natsClient)
	executor := agentictools.NewDecideExecutor(publisher, platform, restrictedDecideActions)
	if err := tools.RegisterTool(agentictools.DecideToolName, executor); err != nil {
		return fmt.Errorf("register decide: %w", err)
	}
	logger.Info("Registered decide tool",
		slog.String("org", platform.Org),
		slog.String("platform", platform.Platform),
		slog.Int("restricted_decide_actions", len(restrictedDecideActions)))
	return nil
}
