//go:build integration

package agentictools_test

import (
	"context"
	"log/slog"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/pkg/projection"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
	builtins "github.com/c360studio/semteams/internal/agentic/vocab"
)

var lessonBirthPredicates = []string{
	agvocab.LessonCategory,
	agvocab.LessonPolarity,
	agvocab.LessonSeverity,
	agvocab.LessonCreatedAt,
	agvocab.LessonSummary,
	agvocab.LessonDetail,
	agvocab.LessonInjectionForm,
	agvocab.LessonEvidence,
	agvocab.LessonAppliesTo,
	agvocab.LessonObservedRole,
	agvocab.ActionExecutedBy,
}

// lessonCurationRig is a graph-ingest-backed lesson writer pair: the real
// emit_lesson executor (birth) and the curator (lifecycle), over one
// contract-validating mutation client.
type lessonCurationRig struct {
	client    *natsclient.Client
	mutations *projection.MutationClient
	contract  projection.Contract
	curator   *agentictools.LessonCurator
	executor  *agentictools.EmitLessonExecutor
}

func newLessonCurationRig(t *testing.T, ctx context.Context) lessonCurationRig {
	t.Helper()
	client := graphMutationTestClient(t)
	ingest := startGraphIngestForMutationTest(t, client)
	builtins.Register()

	const evidenceID = "acme.ops.agentic-loop.agent.execution.loop-abc"
	now := time.Now().UTC()
	require.NoError(t, ingest.CreateEntity(ctx, &graph.EntityState{
		ID:          evidenceID,
		MessageType: agentic.LoopExecutionMessageType(),
		Triples: []message.Triple{{
			Subject: evidenceID, Predicate: agvocab.LoopRole, Object: "ops",
			Source: "lesson-curator-integration", Timestamp: now, Confidence: 1,
		}},
		UpdatedAt: now,
	}))

	lessonContract := agentictools.LessonProjectionContract()
	require.Len(t, lessonContract.Groups, 1)
	mutations, err := projection.NewMutationClient(projection.MutationClientConfig{
		NATS:      client,
		Contracts: []projection.Contract{lessonContract},
	})
	require.NoError(t, err)
	return lessonCurationRig{
		client:    client,
		mutations: mutations,
		contract:  lessonContract,
		curator:   agentictools.NewLessonCurator(mutations, mutations, slog.Default()),
		executor: agentictools.NewEmitLessonExecutor(
			agentictools.NewNATSLessonStore(client),
			types.PlatformMeta{Org: "acme", Platform: "ops"},
			slog.Default(),
		),
	}
}

// birthLesson emits one real lesson through emit_lesson and returns its ID.
func (r lessonCurationRig) birthLesson(t *testing.T, ctx context.Context, call *agentic.ToolCall) string {
	t.Helper()
	born, err := r.executor.Execute(ctx, *call)
	require.NoError(t, err)
	require.Empty(t, born.Error)
	require.Equal(t, true, born.Metadata["lesson_created"])
	entityID, ok := born.Metadata["lesson_id"].(string)
	require.True(t, ok)
	require.NotEmpty(t, entityID)
	return entityID
}

// reemitStatus re-runs an identical emit_lesson and returns the status it reads.
func (r lessonCurationRig) reemitStatus(t *testing.T, ctx context.Context, call *agentic.ToolCall) any {
	t.Helper()
	call.ID += "-reemit"
	reemitted, err := r.executor.Execute(ctx, *call)
	require.NoError(t, err)
	require.Empty(t, reemitted.Error)
	require.Equal(t, false, reemitted.Metadata["lesson_created"])
	return reemitted.Metadata["lesson_status"]
}

// The routine production sequence: a lesson born by emit_lesson is curated
// directly, with no seeded lifecycle state. SemEngine reconciles replace only
// the request source's statements (semengine alpha.16
// processor/graph-ingest/entity_writes.go:404-419), so the curator must own
// the lifecycle group under the birth source or the born status survives.
//
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegration_LessonCurationAfterBirthKeepsOneLifecycleStatus(t *testing.T) {
	ctx := context.Background()
	rig := newLessonCurationRig(t, ctx)
	const supersedingID = "acme.ops.lesson.agent.record.99999999-9999-5999-8999-999999999999"

	cases := []struct {
		name         string
		curate       func(entityID string) error
		status       string
		supersededBy string
		retired      bool
	}{
		{name: "promote", curate: func(id string) error { return rig.curator.Promote(ctx, id) }, status: "active"},
		{name: "retire", curate: func(id string) error { return rig.curator.Retire(ctx, id) }, status: "retired", retired: true},
		{
			name:   "supersede",
			curate: func(id string) error { return rig.curator.Supersede(ctx, id, supersedingID) },
			status: "superseded", supersededBy: supersedingID,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := validLessonToolCall("birth-direct-" + tc.name)
			call.Arguments["category"] = "direct-" + tc.name
			call.Arguments["summary"] = "lesson curated directly after its birth: " + tc.name
			entityID := rig.birthLesson(t, ctx, call)
			born := readEntityKV(t, rig.client, entityID)
			assertLifecycleGroup(t, born, "proposed", "", false)
			birthBefore := birthObjectSets(t, born)

			require.NoError(t, tc.curate(entityID))
			curated := readEntityKV(t, rig.client, entityID)
			assertBirthObjectSetsUnchanged(t, birthBefore, curated)
			assertLifecycleGroup(t, curated, tc.status, tc.supersededBy, tc.retired)
			require.Equal(t, tc.status, rig.reemitStatus(t, ctx, call))
		})
	}

	// Mutually exclusive siblings: retiring a superseded lesson clears its
	// superseded-by, and superseding a retired one clears its retired-at.
	call := validLessonToolCall("birth-direct-siblings")
	call.Arguments["category"] = "direct-siblings"
	call.Arguments["summary"] = "lesson whose lifecycle siblings must not outlive a transition"
	entityID := rig.birthLesson(t, ctx, call)
	birthBefore := birthObjectSets(t, readEntityKV(t, rig.client, entityID))
	require.NoError(t, rig.curator.Supersede(ctx, entityID, supersedingID))
	require.NoError(t, rig.curator.Retire(ctx, entityID))
	retired := readEntityKV(t, rig.client, entityID)
	assertBirthObjectSetsUnchanged(t, birthBefore, retired)
	assertLifecycleGroup(t, retired, "retired", "", true)
	require.NoError(t, rig.curator.Supersede(ctx, entityID, supersedingID))
	superseded := readEntityKV(t, rig.client, entityID)
	assertBirthObjectSetsUnchanged(t, birthBefore, superseded)
	assertLifecycleGroup(t, superseded, "superseded", supersedingID, false)
	require.Equal(t, "superseded", rig.reemitStatus(t, ctx, call))
}

// A dirty lifecycle group, seeded under its owner, transitions through every
// curator path without touching birth predicates.
//
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegration_LessonCuratorFromPublicProjectionContractPreservesBirthPredicates(t *testing.T) {
	ctx := context.Background()
	rig := newLessonCurationRig(t, ctx)
	client, mutations, curator, executor, lessonContract := rig.client, rig.mutations, rig.curator, rig.executor, rig.contract

	call := validLessonToolCall("birth-curator")
	call.LoopID = "loop-curator"
	call.Arguments["category"] = "curator-lifecycle"
	call.Arguments["summary"] = "curator transitions preserve lesson birth identity"
	born, execErr := executor.Execute(ctx, *call)
	require.NoError(t, execErr)
	require.Empty(t, born.Error)
	require.Equal(t, true, born.Metadata["lesson_created"])
	entityID, ok := born.Metadata["lesson_id"].(string)
	require.True(t, ok)
	require.NotEmpty(t, entityID)
	birthBefore := birthObjectSets(t, readEntityKV(t, client, entityID))

	const supersedingID = "acme.ops.lesson.agent.record.99999999-9999-5999-8999-999999999999"
	staleRetiredAt := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	seedLifecycleGroup(t, ctx, mutations, lessonContract.Name, lessonContract.Groups[0].Name, entityID, []message.Triple{
		lifecycleSeedTriple(entityID, agvocab.LessonStatus, "proposed", staleRetiredAt),
		lifecycleSeedTriple(entityID, agvocab.LessonSupersededBy, supersedingID, staleRetiredAt),
		lifecycleSeedTriple(entityID, agvocab.LessonRetiredAt, staleRetiredAt.Format(time.RFC3339), staleRetiredAt),
	})
	seeded := readEntityKV(t, client, entityID)
	require.Equal(t, []string{"proposed"}, sortedObjects(seeded, agvocab.LessonStatus))
	require.Equal(t, []string{supersedingID}, sortedObjects(seeded, agvocab.LessonSupersededBy))
	require.Equal(t, []string{staleRetiredAt.Format(time.RFC3339)}, sortedObjects(seeded, agvocab.LessonRetiredAt))

	require.NoError(t, curator.Promote(ctx, entityID))
	promoted := readEntityKV(t, client, entityID)
	assertBirthObjectSetsUnchanged(t, birthBefore, promoted)
	assertLifecycleGroup(t, promoted, "active", "", false)

	require.NoError(t, curator.Supersede(ctx, entityID, supersedingID))
	superseded := readEntityKV(t, client, entityID)
	assertBirthObjectSetsUnchanged(t, birthBefore, superseded)
	assertLifecycleGroup(t, superseded, "superseded", supersedingID, false)

	require.NoError(t, curator.Retire(ctx, entityID))
	retired := readEntityKV(t, client, entityID)
	assertBirthObjectSetsUnchanged(t, birthBefore, retired)
	assertLifecycleGroup(t, retired, "retired", "", true)

	require.NoError(t, curator.Supersede(ctx, entityID, supersedingID))
	supersededAgain := readEntityKV(t, client, entityID)
	assertBirthObjectSetsUnchanged(t, birthBefore, supersededAgain)
	assertLifecycleGroup(t, supersededAgain, "superseded", supersedingID, false)

	call.ID = "reemit-curator"
	reemitted, reemitErr := executor.Execute(ctx, *call)
	require.NoError(t, reemitErr)
	require.Empty(t, reemitted.Error,
		"an identical strict create must verify the retained identity instead of reporting a collision")
	require.Equal(t, false, reemitted.Metadata["lesson_created"])
	require.Equal(t, "superseded", reemitted.Metadata["lesson_status"])
}

// seedLifecycleGroup writes a dirty lifecycle group under the group's owner,
// agentic.LessonSource. A lifecycle statement under any other source is outside
// the supported writer contract (notes/5.4.md): SemEngine's source-scoped
// reconcile would leave it beside the curator's.
func seedLifecycleGroup(
	t *testing.T,
	ctx context.Context,
	writer projection.PredicateReconciler,
	contractName string,
	groupName string,
	entityID string,
	desired []message.Triple,
) {
	t.Helper()
	_, err := writer.Reconcile(ctx, projection.ReconcileMutation{
		Contract: contractName,
		Group:    groupName,
		EntityID: entityID,
		Desired:  desired,
		Metadata: projection.MutationMetadata{
			RequestID: "seed-dirty-lesson-lifecycle",
			Source:    agentic.LessonSource,
			Timestamp: desired[0].Timestamp,
		},
	})
	require.NoError(t, err)
}

func lifecycleSeedTriple(entityID, predicate, object string, timestamp time.Time) message.Triple {
	return message.Triple{
		Subject:    entityID,
		Predicate:  predicate,
		Object:     object,
		Source:     agentic.LessonSource,
		Timestamp:  timestamp,
		Confidence: 1,
	}
}

func assertBirthObjectSetsUnchanged(
	t *testing.T,
	want map[string][]string,
	entity *graph.EntityState,
) {
	t.Helper()
	require.Equal(t, want, birthObjectSets(t, entity),
		"every official birth predicate must retain its exact object set")
}

func assertLifecycleGroup(
	t *testing.T,
	entity *graph.EntityState,
	status string,
	supersededBy string,
	wantRetiredAt bool,
) {
	t.Helper()
	require.Equal(t, []string{status}, sortedObjects(entity, agvocab.LessonStatus))
	require.Equal(t, optionalObject(supersededBy), sortedObjects(entity, agvocab.LessonSupersededBy))
	retiredAt := sortedObjects(entity, agvocab.LessonRetiredAt)
	if !wantRetiredAt {
		require.Empty(t, retiredAt)
		return
	}
	require.Len(t, retiredAt, 1)
	_, err := time.Parse(time.RFC3339, retiredAt[0])
	require.NoError(t, err)
}

func birthObjectSets(t *testing.T, entity *graph.EntityState) map[string][]string {
	t.Helper()
	sets := make(map[string][]string, len(lessonBirthPredicates))
	for _, predicate := range lessonBirthPredicates {
		objects := sortedObjects(entity, predicate)
		require.NotEmpty(t, objects, "birth predicate %s must be present", predicate)
		sets[predicate] = objects
	}
	return sets
}

func sortedObjects(entity *graph.EntityState, predicate string) []string {
	var objects []string
	for _, triple := range entity.Triples {
		if triple.Predicate != predicate {
			continue
		}
		if object, ok := triple.Object.(string); ok {
			objects = append(objects, object)
		}
	}
	sort.Strings(objects)
	return objects
}

func optionalObject(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}
