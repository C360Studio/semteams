// Package trajectory provides the SemTeams trajectory-gateway component: the
// product-served HTTP route for observed loop trajectory pages (#406, design
// D1-D3 of openspec change preswap-trajectory-gateway). It forwards
// GET {prefix}/trajectories/{loopId} as one agentic.query.trajectory request
// and answers the responder's page verbatim only after strict validation.
package trajectory

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/c360studio/semstreams/component"
	"github.com/c360studio/semstreams/natsclient"
	"github.com/c360studio/semstreams/pkg/errs"
)

const (
	// ComponentName is the factory name and the default instance name.
	ComponentName = "trajectory-gateway"

	// QueriesPortName names the one nats-request output the route sends on.
	QueriesPortName = "agentic_queries"

	// DefaultSubject is the fallback request subject when no agentic_queries
	// output is configured. agentic-loop answers it
	// (semstreams processor/agentic-loop/config.go:383 at 8b99efe9).
	DefaultSubject = "agentic.query.trajectory"

	// DefaultQueryTimeout matches the frozen graph-gateway query timeout.
	DefaultQueryTimeout = 60 * time.Second
)

// Config is the trajectory-gateway configuration. Schema descriptions avoid
// commas because the schema tag parser splits on them.
type Config struct {
	Ports        *component.PortConfig `json:"ports,omitempty" schema:"type:ports,description:Port configuration. One nats-request output named agentic_queries with one concrete subject; agentic.query.trajectory is supplied when omitted,category:basic"`
	QueryTimeout time.Duration         `json:"query_timeout,omitempty" schema:"type:int,description:Trajectory query timeout in nanoseconds (default 60s),category:basic"`
}

func defaultQueriesOutput() component.PortDefinition {
	return component.PortDefinition{
		Name:     QueriesPortName,
		Required: true,
		Config: component.NATSRequestPort{
			Subject:   DefaultSubject,
			Interface: &component.InterfaceContract{Type: "agentic.query", Version: "v1"},
		},
	}
}

// ApplyDefaults supplies the agentic_queries output and the query timeout
// when they are omitted.
func (c *Config) ApplyDefaults() {
	if c.Ports == nil {
		c.Ports = &component.PortConfig{}
	}
	if len(c.Ports.Outputs) == 0 {
		c.Ports.Outputs = []component.PortDefinition{defaultQueriesOutput()}
	}
	if c.QueryTimeout == 0 {
		c.QueryTimeout = DefaultQueryTimeout
	}
}

// DefaultConfig returns the configuration ApplyDefaults produces from empty.
func DefaultConfig() Config {
	var cfg Config
	cfg.ApplyDefaults()
	return cfg
}

// Validate requires no inputs, a positive timeout and exactly one
// agentic_queries nats-request output with one concrete (wildcard-free)
// subject, since a request needs one subject to send on.
func (c *Config) Validate() error {
	if c.Ports == nil {
		return errs.WrapInvalid(errs.ErrInvalidConfig, "Config", "Validate", "ports configuration required")
	}
	if len(c.Ports.Inputs) != 0 {
		return errs.WrapInvalid(errs.ErrInvalidConfig, "Config", "Validate", "trajectory-gateway does not accept input ports")
	}
	if c.QueryTimeout <= 0 {
		return errs.WrapInvalid(errs.ErrInvalidConfig, "Config", "Validate", "query_timeout must be positive")
	}
	if _, err := querySubject(c.Ports.Outputs); err != nil {
		return errs.WrapInvalid(err, "Config", "Validate", "invalid agentic_queries output")
	}
	return nil
}

func querySubject(outputs []component.PortDefinition) (string, error) {
	if len(outputs) != 1 || outputs[0].Name != QueriesPortName {
		return "", fmt.Errorf("exactly one output named %q required", QueriesPortName)
	}
	port, err := outputs[0].Resolve(component.DirectionOutput)
	if err != nil {
		return "", fmt.Errorf("resolve output %q: %w", QueriesPortName, err)
	}
	facts, err := port.Facts()
	if err != nil {
		return "", fmt.Errorf("inspect output %q: %w", QueriesPortName, err)
	}
	if facts.Kind() != component.PortKindNATSRequest {
		return "", fmt.Errorf("output %q must use %s, got %q", QueriesPortName, component.PortKindNATSRequest, facts.Kind())
	}
	subjects := facts.NATSSubjects()
	if len(subjects) != 1 || !isConcreteSubject(subjects[0]) {
		return "", fmt.Errorf("output %q must declare one concrete subject", QueriesPortName)
	}
	return subjects[0], nil
}

func isConcreteSubject(subject string) bool {
	if subject == "" || strings.ContainsAny(subject, " \t\r\n") {
		return false
	}
	for _, token := range strings.Split(subject, ".") {
		if token == "" || token == "*" || token == ">" {
			return false
		}
	}
	return true
}

var schema = component.GenerateConfigSchema(reflect.TypeOf(Config{}))

// Component serves the trajectory route. It retains no context.Context.
type Component struct {
	config  Config
	subject string
	outputs []component.Port
	client  *natsclient.Client
	logger  *slog.Logger

	running  atomic.Bool
	requests atomic.Uint64
	failures atomic.Uint64

	mu        sync.RWMutex
	startTime time.Time
	lastErr   string
}

var _ component.LifecycleComponent = (*Component)(nil)

// Create is the trajectory-gateway factory.
func Create(rawConfig json.RawMessage, deps component.Dependencies) (component.Discoverable, error) {
	if deps.NATSClient == nil {
		return nil, errs.WrapInvalid(errs.ErrInvalidConfig, "trajectory.Create", "factory", "NATSClient required")
	}
	cfg, outputs, subject, err := resolveConfig(rawConfig)
	if err != nil {
		return nil, err
	}
	return &Component{
		config:  cfg,
		subject: subject,
		outputs: outputs,
		client:  deps.NATSClient,
		logger:  deps.GetLoggerWithComponent(ComponentName),
	}, nil
}

// DeclarePorts is the component.PortDeclarer: the ports Create reports for
// rawConfig, computed without dependencies.
func DeclarePorts(rawConfig json.RawMessage, _ string) (component.PortConfig, error) {
	_, outputs, _, err := resolveConfig(rawConfig)
	if err != nil {
		return component.PortConfig{}, err
	}
	return component.PortConfigFrom(nil, outputs), nil
}

// resolveConfig decodes rawConfig strictly (an unknown key is refused),
// applies defaults and validates. Create and DeclarePorts share it.
func resolveConfig(rawConfig json.RawMessage) (Config, []component.Port, string, error) {
	var cfg Config
	if len(rawConfig) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(rawConfig))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&cfg); err != nil {
			return Config{}, nil, "", errs.WrapInvalid(err, "trajectory.Create", "factory", "config unmarshal")
		}
	}
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return Config{}, nil, "", errs.Wrap(err, "trajectory.Create", "factory", "config validation")
	}
	subject, err := querySubject(cfg.Ports.Outputs)
	if err != nil {
		return Config{}, nil, "", errs.WrapInvalid(err, "trajectory.Create", "factory", "resolve subject")
	}
	port, err := cfg.Ports.Outputs[0].Resolve(component.DirectionOutput)
	if err != nil {
		return Config{}, nil, "", errs.WrapInvalid(err, "trajectory.Create", "factory", "resolve output port")
	}
	return cfg, []component.Port{port}, subject, nil
}

// Register registers the trajectory-gateway factory.
func Register(registry *component.Registry) error {
	return registry.RegisterWithConfig(component.RegistrationConfig{
		Name:        ComponentName,
		Factory:     Create,
		Ports:       DeclarePorts,
		Schema:      schema,
		Type:        "gateway",
		Protocol:    "http",
		Domain:      "agentic",
		Description: "Product-served observed loop trajectory pages over agentic.query.trajectory",
		Version:     "0.1.0",
	})
}

// Meta implements component.Discoverable.
func (c *Component) Meta() component.Metadata {
	return component.Metadata{
		Name:        ComponentName,
		Type:        "gateway",
		Description: "Observed loop trajectory route",
		Version:     "0.1.0",
	}
}

// InputPorts returns none: the component is HTTP-driven.
func (c *Component) InputPorts() []component.Port { return nil }

// OutputPorts returns the agentic_queries request output.
func (c *Component) OutputPorts() []component.Port {
	return append([]component.Port(nil), c.outputs...)
}

// ConfigSchema implements component.Discoverable.
func (c *Component) ConfigSchema() component.ConfigSchema { return schema }

// Initialize is a no-op; dependencies are bound at factory time.
func (c *Component) Initialize() error { return nil }

// Start marks the component running. Handlers are served by the service
// manager's HTTP server; the component starts no goroutines.
func (c *Component) Start(ctx context.Context) error {
	if ctx == nil {
		return errs.WrapInvalid(errs.ErrInvalidConfig, "trajectory.Component", "Start", "context cannot be nil")
	}
	c.mu.Lock()
	c.startTime = time.Now()
	c.mu.Unlock()
	c.running.Store(true)
	return nil
}

// Stop marks the component stopped. In-flight requests are owned by the
// parent HTTP server's graceful shutdown.
func (c *Component) Stop(ctx context.Context) error {
	if ctx == nil {
		return errs.WrapInvalid(errs.ErrInvalidData, "trajectory.Component", "Stop", "nil context")
	}
	c.running.Store(false)
	return nil
}

// Health reports running state and the failed-request count.
func (c *Component) Health() component.HealthStatus {
	c.mu.RLock()
	start, lastErr := c.startTime, c.lastErr
	c.mu.RUnlock()
	running := c.running.Load()
	status := "stopped"
	var uptime time.Duration
	if running {
		status = "running"
		uptime = time.Since(start)
	}
	return component.HealthStatus{
		Healthy:    running,
		LastCheck:  time.Now(),
		ErrorCount: int(c.failures.Load()),
		LastError:  lastErr,
		Uptime:     uptime,
		Status:     status,
	}
}

// DataFlow reports request throughput and error rate averaged since start.
func (c *Component) DataFlow() component.FlowMetrics {
	c.mu.RLock()
	start := c.startTime
	c.mu.RUnlock()
	total, failed := c.requests.Load(), c.failures.Load()
	var errorRate, perSecond float64
	if total > 0 {
		errorRate = float64(failed) / float64(total)
	}
	if !start.IsZero() {
		if seconds := time.Since(start).Seconds(); seconds > 0 {
			perSecond = float64(total) / seconds
		}
	}
	return component.FlowMetrics{MessagesPerSecond: perSecond, ErrorRate: errorRate, LastActivity: time.Now()}
}

func (c *Component) recordFailure(message string) {
	c.failures.Add(1)
	c.mu.Lock()
	c.lastErr = message
	c.mu.Unlock()
}
