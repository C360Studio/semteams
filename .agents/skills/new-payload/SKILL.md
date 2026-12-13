---
name: new-payload
description: Step-by-step checklist for adding a new payload type to the registry. Use when creating new message types for the agentic system or any polymorphic message flow.
argument-hint: [PayloadTypeName]
---

# New Payload Type Checklist

## What payload type are you adding?

$ARGUMENTS

## Step 1: Define the Type

Create your message struct with JSON tags and domain constants:

```go
// yourpackage/types.go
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

## Step 2: Implement MarshalJSON

**MUST wrap in BaseMessage. MUST use type alias to avoid infinite recursion.**

```go
// yourpackage/types.go
func (m *YourMessage) MarshalJSON() ([]byte, error) {
    type Alias YourMessage
    return json.Marshal(&message.BaseMessage{
        Type: message.MessageType{
            Domain:   Domain,
            Category: CategoryYourCat,
            Version:  Version,
        },
        Payload: (*Alias)(m),
    })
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

## Step 5: Write Round-Trip Test

```go
func TestYourMessage_RoundTrip(t *testing.T) {
    original := &YourMessage{ID: "test-1", Content: "hello"}

    data, err := json.Marshal(original)
    require.NoError(t, err)

    // Verify JSON has type wrapper
    require.Contains(t, string(data), `"domain":"yourdomain"`)

    var base message.BaseMessage
    err = json.Unmarshal(data, &base)
    require.NoError(t, err)

    result, ok := base.Payload.(*YourMessage)
    require.True(t, ok, "expected *YourMessage, got %T", base.Payload)
    assert.Equal(t, original.ID, result.ID)
    assert.Equal(t, original.Content, result.Content)
}
```

## Verification Checklist

- [ ] Domain/Category/Version constants match between registration and MarshalJSON
- [ ] MarshalJSON uses type alias (`type Alias YourMessage`) to prevent recursion
- [ ] `RegisterPayloads(*payloadregistry.Registry) error` exists and returns registration errors
- [ ] It is called from `registerProductPayloads` (`cmd/semteams/product_tools.go`)
- [ ] Round-trip test passes: `go test -run TestYourMessage_RoundTrip ./yourpackage/...`
- [ ] `task schema:generate` produces no diff (commit schemas if changed)

## Common Mistakes

| Symptom | Cause | Fix |
|---------|-------|-----|
| JSON missing `"type"` wrapper | Missing MarshalJSON | Implement MarshalJSON wrapping in BaseMessage |
| Deserializes as `*message.GenericPayload` | Domain/Category/Version mismatch | Ensure constants match between registration and MarshalJSON |
| Payload never appears in registry | `RegisterPayloads` not called | Call it from `registerProductPayloads` |
| Stack overflow on Marshal | No type alias in MarshalJSON | Add `type Alias YourMessage` before marshal call |
| Schema validation fails in CI | Forgot `task schema:generate` | Run it and commit the generated files |

## Debugging

```go
// List all payloads registered on the product registry
for name, reg := range registry.List() {
    fmt.Printf("%s: %s\n", name, reg.Description)
}

// Verify JSON structure
data, _ := json.MarshalIndent(msg, "", "  ")
fmt.Println(string(data))
// Should show: {"type":{"domain":"...","category":"...","version":"..."},"payload":{...}}
```

Read `docs/concepts/15-payload-registry.md` for full documentation.
