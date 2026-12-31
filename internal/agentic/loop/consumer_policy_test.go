package agenticloop

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/pkg/errs"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

type loopPolicyHandle struct {
	drains atomic.Int32
	closed chan struct{}
	// drained, when non-nil, is signalled on each Drain so a test can wait
	// for an owner stop that runs after the delivery's callback returned.
	drained chan struct{}
}

func (*loopPolicyHandle) Stop() {}
func (h *loopPolicyHandle) Drain() {
	h.drains.Add(1)
	if h.drained != nil {
		select {
		case h.drained <- struct{}{}:
		default:
		}
	}
}
func (h *loopPolicyHandle) Closed() <-chan struct{} { return h.closed }

// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestAgenticLoopConsumerPolicyOwnsMaxAckPending(t *testing.T) {
	for _, tt := range []struct {
		portName string
		fixed    int
	}{
		{portName: "agent.task", fixed: 1},
		{portName: "agent.response", fixed: 1},
		{portName: "tool.result", fixed: 1},
		{portName: "agent.signal", fixed: 10},
	} {
		for _, requested := range []int{0, 4, -1} {
			t.Run(fmt.Sprintf("%s_requested_%d", tt.portName, requested), func(t *testing.T) {
				port, err := (component.PortDefinition{
					Name: tt.portName,
					Config: component.JetStreamPort{
						StreamName: "AGENT", Subjects: []string{tt.portName + ".*"}, MaxAckPending: requested,
					},
				}).Resolve(component.DirectionInput)
				if err != nil {
					t.Fatal(err)
				}

				cfg, fixed, err := agenticLoopConsumerPolicy(port)
				if fixed != tt.fixed {
					t.Fatalf("fixed = %d, want %d", fixed, tt.fixed)
				}
				if requested == 0 {
					if err != nil || cfg.MaxAckPending != 0 {
						t.Fatalf("policy = %+v, error = %v; want fixed component policy accepted", cfg, err)
					}
					return
				}
				if !errs.IsInvalid(err) || !strings.Contains(err.Error(), tt.portName) ||
					!strings.Contains(err.Error(), "max_ack_pending") ||
					!strings.Contains(err.Error(), fmt.Sprintf("at %d", tt.fixed)) {
					t.Fatalf("error = %v, want invalid error naming port, field, and fixed value", err)
				}
			})
		}
	}
}

// Each lane settles one message at a time, so a port that asks for "all" or
// "none" is refused on every input, the settle-only ones included.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestAgenticLoopConsumerPolicyRefusesUnsafeAckPolicy(t *testing.T) {
	for _, portName := range []string{
		"agent.task", "agent.response", "tool.result",
		"agent.signal", "agent.approval_response", "agent.toolcall.approved", "agent.toolcall.rejected",
	} {
		for ackPolicy, refused := range map[string]bool{"": false, "explicit": false, "all": true, "none": true} {
			t.Run(fmt.Sprintf("%s_ack_%q", portName, ackPolicy), func(t *testing.T) {
				port, err := (component.PortDefinition{
					Name: portName,
					Config: component.JetStreamPort{
						StreamName: "AGENT", Subjects: []string{portName + ".*"}, AckPolicy: ackPolicy,
					},
				}).Resolve(component.DirectionInput)
				require.NoError(t, err)

				cfg, _, err := agenticLoopConsumerPolicy(port)
				if !refused {
					require.NoError(t, err)
					require.Equal(t, "explicit", cfg.AckPolicy)
					return
				}
				require.True(t, errs.IsInvalid(err), "error = %v, want invalid", err)
				require.ErrorContains(t, err, portName)
				require.ErrorContains(t, err, "ack_policy")
			})
		}
	}
}

// upstream spec: semstreams agentic-loop / Long-running loop heartbeat policy is valid before acquisition (8b99efe9)
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestLongRunningLoopHeartbeatPolicyValidatedBeforeConsumerAcquisition(t *testing.T) {
	for _, portName := range []string{"agent.task", "agent.response", "tool.result"} {
		for _, test := range []struct {
			name      string
			heartbeat string
			wantErr   bool
		}{
			{name: "legacy invalid", heartbeat: "60s", wantErr: true},
			{name: "default valid", heartbeat: "15s"},
		} {
			t.Run(portName+"/"+test.name, func(t *testing.T) {
				port, err := (component.PortDefinition{
					Name:     portName,
					Config:   component.JetStreamPort{StreamName: "AGENT", Subjects: []string{portName + ".>"}},
					Required: true,
				}).Resolve(component.DirectionInput)
				require.NoError(t, err)

				config := DefaultConfig()
				config.Consumer.HeartbeatInterval = test.heartbeat
				var acquired atomic.Int32
				var acquiredConfig natsclient.StreamConsumerConfig
				c := &Component{
					config:             config,
					logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
					waitForStreamInput: func(context.Context, string) error { return nil },
					consumeStream: func(_ context.Context, _ context.Context, _ natsclient.PortConsumerContext, cfg natsclient.StreamConsumerConfig, _ func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
						acquired.Add(1)
						acquiredConfig = cfg
						return &loopPolicyHandle{closed: make(chan struct{})}, nil
					},
				}

				err = c.setupConsumer(
					t.Context(), t.Context(), port, portName+".>", func(context.Context, []byte) error { return nil },
					nil,
				)
				if test.wantErr {
					require.Error(t, err)
					require.True(t, errs.IsInvalid(err))
					require.Contains(t, err.Error(), "agentic-loop")
					require.Contains(t, err.Error(), portName)
					require.Contains(t, err.Error(), "1m0s")
					require.Contains(t, err.Error(), "15s")
					require.Contains(t, err.Error(), "30s")
					require.Zero(t, acquired.Load(), "invalid policy must fail before allocation")
					return
				}
				require.NoError(t, err)
				require.Equal(t, int32(1), acquired.Load(), "valid policy must reach allocation")
				require.Equal(t, []time.Duration{30 * time.Second, 2 * time.Minute}, acquiredConfig.BackOff)
			})
		}
	}
}

// upstream spec: semstreams agentic-loop / Long-running loop heartbeat policy is valid before acquisition (8b99efe9)
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestLoopDefaultConsumerDeclaresValidHeartbeatPolicy(t *testing.T) {
	consumer := DefaultConsumerConfig()
	require.Equal(t, "90s", consumer.AckWait)
	require.Equal(t, "15s", consumer.HeartbeatInterval)
	require.Equal(t, 2, consumer.MaxDeliver)
	require.Equal(t, 15*time.Second, consumer.ParsedHeartbeatInterval())

	omitted := ConsumerConfig{}
	omitted.EnsureDefaults()
	require.Equal(t, 2, omitted.MaxDeliver)
}

// upstream spec: semstreams agentic-loop / Long-running loop heartbeat policy is valid before acquisition (8b99efe9)
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestResolveConfigAppliesLoopMaxDeliverFloor(t *testing.T) {
	t.Run("explicit one reports observed and required values", func(t *testing.T) {
		_, _, _, err := resolveConfig(json.RawMessage(`{"consumer":{"max_deliver":1}}`))

		require.Error(t, err)
		require.True(t, errs.IsInvalid(err))
		require.Contains(t, err.Error(), "max_deliver 1")
		require.Contains(t, err.Error(), "required minimum 2")
	})

	t.Run("explicit zero resolves to default two", func(t *testing.T) {
		config, _, _, err := resolveConfig(json.RawMessage(`{"consumer":{"max_deliver":0}}`))

		require.NoError(t, err)
		require.Equal(t, 2, config.Consumer.MaxDeliver)
	})
}

// upstream spec: semstreams agentic-loop / Long-running loop heartbeat policy is valid before acquisition (8b99efe9)
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestLoopMaxDeliverCoversFixedBackOffBeforeConsumerAcquisition(t *testing.T) {
	for _, test := range []struct {
		name       string
		maxDeliver int
		wantErr    bool
	}{
		{name: "single delivery refused", maxDeliver: 1, wantErr: true},
		{name: "two deliveries acquired", maxDeliver: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			port, err := (component.PortDefinition{
				Name:     "agent.task",
				Config:   component.JetStreamPort{StreamName: "AGENT", Subjects: []string{"agent.task.>"}},
				Required: true,
			}).Resolve(component.DirectionInput)
			require.NoError(t, err)

			config := DefaultConfig()
			config.Consumer.MaxDeliver = test.maxDeliver
			validationErr := config.Validate()
			if test.wantErr {
				require.Error(t, validationErr)
				require.True(t, errs.IsInvalid(validationErr))
				require.Contains(t, validationErr.Error(), "max_deliver")
			} else {
				require.NoError(t, validationErr)
			}
			var acquired atomic.Int32
			var acquiredConfig natsclient.StreamConsumerConfig
			c := &Component{
				config: config, logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
				waitForStreamInput: func(context.Context, string) error { return nil },
				consumeStream: func(_ context.Context, _ context.Context, _ natsclient.PortConsumerContext, cfg natsclient.StreamConsumerConfig, _ func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
					acquired.Add(1)
					acquiredConfig = cfg
					return &loopPolicyHandle{closed: make(chan struct{})}, nil
				},
			}

			err = c.setupConsumer(
				t.Context(), t.Context(), port, "agent.task.>", func(context.Context, []byte) error { return nil },
				nil,
			)
			if test.wantErr {
				require.Error(t, err)
				require.True(t, errs.IsInvalid(err))
				require.Contains(t, err.Error(), "max_deliver")
				require.Contains(t, err.Error(), "1")
				require.Contains(t, err.Error(), "2")
				require.Zero(t, acquired.Load(), "invalid retry floor must fail before allocation")
				return
			}
			require.NoError(t, err)
			require.Equal(t, int32(1), acquired.Load())
			require.Equal(t, 2, acquiredConfig.MaxDeliver)
			require.Equal(t, []time.Duration{30 * time.Second, 2 * time.Minute}, acquiredConfig.BackOff)
		})
	}
}

// upstream spec: semstreams agentic-loop / Long-running loop heartbeat policy is valid before acquisition (8b99efe9)
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestShippedLoopFixturesResolveValidHeartbeatPolicy(t *testing.T) {
	// SemTeams's shipped flow configs (loop instance teams-loop); the frozen
	// SemStreams list named files that live only in the SemStreams repository.
	for _, path := range []string{
		"configs/flow-bootstrap.json",
		"configs/e2e-flow-bootstrap.json",
	} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			encoded, err := os.ReadFile(filepath.Join("..", "..", "..", path))
			require.NoError(t, err)
			var assembly struct {
				Components map[string]struct {
					Config json.RawMessage `json:"config"`
				} `json:"components"`
			}
			require.NoError(t, json.Unmarshal(encoded, &assembly))
			loop, ok := assembly.Components["teams-loop"]
			require.True(t, ok, "teams-loop component missing")

			config, _, _, err := resolveConfig(loop.Config)
			require.NoError(t, err)
			heartbeat := config.Consumer.ParsedHeartbeatInterval()
			require.Positive(t, heartbeat)
			require.LessOrEqual(t, heartbeat, 15*time.Second)
			require.Equal(t, 2, config.Consumer.MaxDeliver)
		})
	}
}
