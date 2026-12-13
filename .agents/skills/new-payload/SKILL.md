---
name: new-payload
description: Step-by-step checklist for adding a new payload type to the registry. Use when creating new message types for the agentic system or any polymorphic message flow.
argument-hint: [PayloadTypeName]
---

# New Payload Type Checklist

## What payload type are you adding?

$ARGUMENTS

## Step 1: Define the Type

Create your payload struct with JSON tags and its type constants:

```go
// yourpackage/types.go
package yourpackage

import (
    "encoding/json"
    "errors"

    "github.com/c360studio/semengine/message"
)

const (
    Domain          = "yourdomain"
    CategoryYourCat = "your_category"
    Version         = "v1"
)

type YourMessage struct {
    ID      string `json:"id"`
    Content string `json:"content"`
    // ... your fields
}
```

## Step 2: Implement `message.Payload`

SemEngine's `message.Payload` (`message/payload.go:50-69` at `fc5b464e`) needs `Schema`, `Validate`, and payload-only
JSON. The envelope (`message.BaseMessage`) adds the type wrapper; do not wrap it yourself. Use a type alias to avoid
infinite recursion (pattern: `cmd/semteams/research/artifact.go:148,202,296-305`).

```go
func (m *YourMessage) Schema() message.Type {
    return message.Type{Domain: Domain, Category: CategoryYourCat, Version: Version}
}

func (m *YourMessage) Validate() error {
    if m.ID == "" {
        return errors.New("id required")
    }
    return nil
}

func (m *YourMessage) MarshalJSON() ([]byte, error) {
    type Alias YourMessage
    return json.Marshal((*Alias)(m))
}

func (m *YourMessage) UnmarshalJSON(data []byte) error {
    type Alias YourMessage
    return json.Unmarshal(data, (*Alias)(m))
}
```

## Step 3: Add a RegisterPayloads Function

Registration is explicit: importing a package registers nothing (`AGENTS.md` § 1). Add a `RegisterPayloads`
function on SemEngine's `payloadregistry` (pattern: `cmd/semteams/research/artifact.go:326`):

```go
// yourpackage/payload_registry.go
package yourpackage

import "github.com/c360studio/semengine/payloadregistry"

func RegisterPayloads(reg *payloadregistry.Registry) error {
    return reg.Register(&payloadregistry.Registration{
        Factory:     func() any { return &YourMessage{} },
        Domain:      Domain,
        Category:    CategoryYourCat,
        Version:     Version,
        Description: "Description of your message type",
    })
}
```

## Step 4: Call It From the Composition Root

Add the call to `registerProductPayloads` in `cmd/semteams/product_tools.go`, which runs after
`runtimecatalog.RegisterPayloads` so product types layer on the framework set. Return the error; never `panic` or use
`init()`.

## Step 5: Write a Round-Trip Test

Register on a fresh registry, wrap in `message.NewBaseMessage`, decode with `message.NewDecoder(reg)` (pattern:
`TestProductionPayloadRegistryDecodesProductPayloads`, `cmd/semteams/payload_registry_test.go:78`). Cite a spec
Requirement on the test (`task test:spec`).

```go
// yourpackage/types_test.go
package yourpackage

import (
    "encoding/json"
    "reflect"
    "testing"

    "github.com/c360studio/semengine/message"
    "github.com/c360studio/semengine/payloadregistry"
)

// spec: openspec/specs/<capability>/spec.md#Requirement: <name>
func TestYourMessage_RoundTrip(t *testing.T) {
    reg := payloadregistry.New()
    if err := RegisterPayloads(reg); err != nil {
        t.Fatal(err)
    }
    original := &YourMessage{ID: "test-1", Content: "hello"}

    wire, err := json.Marshal(message.NewBaseMessage(original.Schema(), original, "round-trip-test"))
    if err != nil {
        t.Fatal(err)
    }
    decoded, err := message.NewDecoder(reg).Decode(wire)
    if err != nil {
        t.Fatal(err)
    }
    if err := decoded.Validate(); err != nil {
        t.Fatal(err)
    }
    if !reflect.DeepEqual(original, decoded.Payload()) {
        t.Fatalf("decoded %#v, want %#v", decoded.Payload(), original)
    }
}
```

## Verification Checklist

- [ ] `Schema()` returns the same Domain/Category/Version the registration uses
- [ ] `MarshalJSON`/`UnmarshalJSON` use a type alias and emit payload-only JSON
- [ ] `RegisterPayloads(*payloadregistry.Registry) error` exists and returns registration errors
- [ ] It is called from `registerProductPayloads` (`cmd/semteams/product_tools.go`)
- [ ] Round-trip test passes: `go test -run TestYourMessage_RoundTrip ./yourpackage/...`
- [ ] `task schema:generate` produces no diff (commit schemas if changed)

## Common Mistakes

| Symptom | Cause | Fix |
|---------|-------|-----|
| `Register` fails: `schema consistency check failed` | `Schema()` disagrees with the registration's Domain/Category/Version | Use the same constants in both |
| `Decode` reports an unregistered type | `RegisterPayloads` not called | Call it from `registerProductPayloads` |
| Payload JSON nested twice under `"payload"` | `MarshalJSON` wraps the payload in an envelope | Marshal only the alias; `message.NewBaseMessage` adds the envelope |
| Stack overflow on Marshal | No type alias in `MarshalJSON` | Add `type Alias YourMessage` before the marshal call |
| `decoded.Validate()` fails | `Validate` rejects the fixture | Fix the fixture or the rule; the envelope validates its payload |
| Schema validation fails in CI | Forgot `task schema:generate` | Run it and commit the generated files |

## Debugging

```go
// List all payloads registered on the product registry
for name, reg := range registry.List() {
    fmt.Printf("%s: %s\n", name, reg.Description)
}

// Inspect the wire envelope
wire, _ := json.MarshalIndent(message.NewBaseMessage(p.Schema(), p, "debug"), "", "  ")
fmt.Println(string(wire))
```

SemEngine's message and registry reference lives in its repository
([`message/`](https://github.com/c360studio/semengine/tree/fc5b464e9a921702b0ab50a9589830023b2132f5/message),
[`payloadregistry/`](https://github.com/c360studio/semengine/tree/fc5b464e9a921702b0ab50a9589830023b2132f5/payloadregistry)).
