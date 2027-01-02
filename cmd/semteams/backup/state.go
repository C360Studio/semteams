package backup

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

// leftOut names the streams a backup does not hold: logs, metrics and health
// readings, which SemTeams creates again when it starts. Everything else is
// backed up, so add a stream here only when a start recreates all of it.
var leftOut = []string{"FLOWS", "HEALTH", "KV_GRAPH_STATUS", "LOGS", "METRICS"}

// consumerPosition is how far a durable consumer has read.
type consumerPosition struct{ Delivered, Acknowledged uint64 }

// streamState is what the comparison around a copy looks at.
type streamState struct {
	Created   time.Time
	LastSeq   uint64
	Messages  uint64
	Limit     string // how long messages are kept; empty when they do not expire
	Consumers map[string]consumerPosition
}

// limit says how long a stream keeps a message, or "" when it never expires.
func limit(cfg jetstream.StreamConfig) string {
	switch {
	case cfg.MaxAge > 0:
		return cfg.MaxAge.String()
	case cfg.AllowMsgTTL:
		return "set by each message"
	default:
		return ""
	}
}

// readStates reads every stream in the account except the named ones.
func readStates(ctx context.Context, js jetstream.JetStream, except []string) (map[string]streamState, error) {
	states := map[string]streamState{}
	streams := js.ListStreams(ctx)
	for info := range streams.Info() {
		name := info.Config.Name
		if slices.Contains(except, name) {
			continue
		}
		states[name] = streamState{
			Created: info.Created, LastSeq: info.State.LastSeq, Messages: info.State.Msgs, Limit: limit(info.Config),
		}
	}
	if err := streams.Err(); err != nil {
		return nil, fmt.Errorf("list the streams: %w", err)
	}
	for name, state := range states {
		consumers, err := readConsumers(ctx, js, name)
		if err != nil {
			return nil, err
		}
		state.Consumers = consumers
		states[name] = state
	}
	return states, nil
}

// readConsumers reads the durable consumers of a stream. The others belong to a
// client's session and go away on their own.
func readConsumers(ctx context.Context, js jetstream.JetStream, name string) (map[string]consumerPosition, error) {
	stream, err := js.Stream(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("read stream %s: %w", name, err)
	}
	positions := map[string]consumerPosition{}
	consumers := stream.ListConsumers(ctx)
	for info := range consumers.Info() {
		if info.Config.Durable != "" {
			positions[info.Name] = consumerPosition{Delivered: info.Delivered.Consumer, Acknowledged: info.AckFloor.Consumer}
		}
	}
	if err := consumers.Err(); err != nil {
		return nil, fmt.Errorf("list the consumers of stream %s: %w", name, err)
	}
	return positions, nil
}

// changes names every stream that differs between two readings. A lower message
// count is no change where messages expire.
func changes(before, after map[string]streamState) []string {
	var found []string
	for _, name := range slices.Sorted(maps.Keys(before)) {
		was, is := before[name], after[name]
		switch _, still := after[name]; {
		case !still:
			found = append(found, name+" was removed")
		case !was.Created.Equal(is.Created):
			found = append(found, name+" was created again")
		case was.LastSeq != is.LastSeq || (was.Limit == "" && was.Messages != is.Messages):
			found = append(found, name+" was written to")
		case !maps.Equal(was.Consumers, is.Consumers):
			found = append(found, "a consumer of "+name+" moved on")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(after)) {
		if _, known := before[name]; !known {
			found = append(found, name+" was added")
		}
	}
	return found
}
