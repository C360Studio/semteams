package contract

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semengine/model"
)

var pricingDateRe = regexp.MustCompile(`\b20\d{2}-\d{2}-\d{2}\b`)

type expectedPrice struct {
	model string
	in    float64
	out   float64
	// cached is the teams-loop price of cached input; 0 means that none may be
	// configured, because the provider's endpoint does no prompt caching.
	cached float64
}

// TestBootstrapEndpointsDeclarePricing locks in #248 / #301 Slice 1:
// every model_registry endpoint in configs/flow-bootstrap.json and
// configs/e2e-flow-bootstrap.json must declare positive input and output
// prices per 1M tokens for the expected model, and a dated note under
// product.model_registry_notes.endpoints (SemEngine refuses undeclared keys
// beside the endpoint). Every capability in model_registry.capabilities must
// resolve via model.ResolveEndpointName to a priced endpoint so processor/agentic-loop stamps agent.loop.cost-usd
// on both direct-endpoint and capability-spawned loops.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestBootstrapEndpointsDeclarePricing(t *testing.T) {
	cases := []struct {
		path   string
		prices map[string]expectedPrice
	}{
		{
			path: "../../configs/flow-bootstrap.json",
			prices: map[string]expectedPrice{
				"claude-haiku":  {model: "claude-haiku-4-5-20251001", in: 1.0, out: 5.0},
				"claude-sonnet": {model: "claude-sonnet-4-6", in: 3.0, out: 15.0},
				"gemini-flash":  {model: "gemini-helium", in: 1.5, out: 7.5, cached: 0.075},
				"gemini-pro":    {model: "gemini-4-neon", in: 3.0, out: 15.0, cached: 0.15},
			},
		},
		{
			path: "../../configs/e2e-flow-bootstrap.json",
			prices: map[string]expectedPrice{
				"general": {model: "mock-model", in: 1.5, out: 7.5, cached: 0.075},
				"fast":    {model: "mock-model", in: 1.5, out: 7.5, cached: 0.075},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			data, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatalf("read %s: %v", tc.path, err)
			}
			if errs := validateBootstrapEndpointPricing(data, tc.prices); len(errs) > 0 {
				t.Fatalf("%s endpoint pricing violations:\n- %s", tc.path, strings.Join(errs, "\n- "))
			}
		})
	}
}

// TestBootstrapEndpointsDeclarePricingSensitivity is the paired sensitivity
// test proving validateBootstrapEndpointPricing fails when an endpoint omits
// input/output pricing, omits a dated note, or drifts from expected rates.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestBootstrapEndpointsDeclarePricingSensitivity(t *testing.T) {
	baseData, err := os.ReadFile("../../configs/flow-bootstrap.json")
	if err != nil {
		t.Fatalf("read flow-bootstrap.json: %v", err)
	}
	wantPrices := map[string]expectedPrice{
		"claude-haiku":  {model: "claude-haiku-4-5-20251001", in: 1.0, out: 5.0},
		"claude-sonnet": {model: "claude-sonnet-4-6", in: 3.0, out: 15.0},
		"gemini-flash":  {model: "gemini-helium", in: 1.5, out: 7.5, cached: 0.075},
		"gemini-pro":    {model: "gemini-4-neon", in: 3.0, out: 15.0, cached: 0.15},
	}

	mutateEndpoint := func(t *testing.T, endpoint string, fn func(ep map[string]any)) []byte {
		t.Helper()
		var root map[string]any
		if err := json.Unmarshal(baseData, &root); err != nil {
			t.Fatalf("unmarshal base config: %v", err)
		}
		mr := root["model_registry"].(map[string]any)
		eps := mr["endpoints"].(map[string]any)
		ep := eps[endpoint].(map[string]any)
		fn(ep)
		out, err := json.Marshal(root)
		if err != nil {
			t.Fatalf("marshal mutated config: %v", err)
		}
		return out
	}

	t.Run("missing input_price_per_1m_tokens fails", func(t *testing.T) {
		mutated := mutateEndpoint(t, "claude-haiku", func(ep map[string]any) {
			delete(ep, "input_price_per_1m_tokens")
		})
		errs := validateBootstrapEndpointPricing(mutated, wantPrices)
		if !containsSubstring(errs, `endpoint "claude-haiku": input_price_per_1m_tokens must be > 0`) {
			t.Fatalf("expected missing input price error, got: %v", errs)
		}
	})

	t.Run("missing output_price_per_1m_tokens fails", func(t *testing.T) {
		mutated := mutateEndpoint(t, "gemini-flash", func(ep map[string]any) {
			delete(ep, "output_price_per_1m_tokens")
		})
		errs := validateBootstrapEndpointPricing(mutated, wantPrices)
		if !containsSubstring(errs, `endpoint "gemini-flash": output_price_per_1m_tokens must be > 0`) {
			t.Fatalf("expected missing output price error, got: %v", errs)
		}
	})

	mutateNotes := func(t *testing.T, fn func(notes map[string]any)) []byte {
		t.Helper()
		var root map[string]any
		if err := json.Unmarshal(baseData, &root); err != nil {
			t.Fatalf("unmarshal base config: %v", err)
		}
		fn(root["product"].(map[string]any)["model_registry_notes"].(map[string]any)["endpoints"].(map[string]any))
		out, err := json.Marshal(root)
		if err != nil {
			t.Fatalf("marshal mutated config: %v", err)
		}
		return out
	}

	t.Run("missing note fails", func(t *testing.T) {
		mutated := mutateNotes(t, func(notes map[string]any) { delete(notes, "gemini-pro") })
		errs := validateBootstrapEndpointPricing(mutated, wantPrices)
		if !containsSubstring(errs, `endpoint "gemini-pro": product.model_registry_notes must include a YYYY-MM-DD verification date`) {
			t.Fatalf("expected missing note error, got: %v", errs)
		}
	})

	t.Run("undated note fails", func(t *testing.T) {
		mutated := mutateNotes(t, func(notes map[string]any) {
			notes["claude-sonnet"] = "Anthropic Claude Sonnet pricing without a date stamp."
		})
		errs := validateBootstrapEndpointPricing(mutated, wantPrices)
		if !containsSubstring(errs, `endpoint "claude-sonnet": product.model_registry_notes must include a YYYY-MM-DD verification date`) {
			t.Fatalf("expected undated note error, got: %v", errs)
		}
	})

	mutateCached := func(t *testing.T, fn func(prices map[string]any)) []byte {
		t.Helper()
		var root map[string]any
		if err := json.Unmarshal(baseData, &root); err != nil {
			t.Fatalf("unmarshal base config: %v", err)
		}
		loop := root["components"].(map[string]any)["teams-loop"].(map[string]any)["config"].(map[string]any)
		fn(loop["cached_input_price_per_1m_tokens"].(map[string]any))
		out, err := json.Marshal(root)
		if err != nil {
			t.Fatalf("marshal mutated config: %v", err)
		}
		return out
	}

	t.Run("missing cached price fails", func(t *testing.T) {
		mutated := mutateCached(t, func(prices map[string]any) { delete(prices, "gemini-pro") })
		errs := validateBootstrapEndpointPricing(mutated, wantPrices)
		if !containsSubstring(errs, `endpoint "gemini-pro": teams-loop cached_input_price_per_1m_tokens = 0, want 0.15`) {
			t.Fatalf("expected missing cached price error, got: %v", errs)
		}
	})

	t.Run("cached price for an endpoint without prompt caching fails", func(t *testing.T) {
		mutated := mutateCached(t, func(prices map[string]any) { prices["claude-haiku"] = 0.1 })
		errs := validateBootstrapEndpointPricing(mutated, wantPrices)
		if !containsSubstring(errs, `endpoint "claude-haiku": teams-loop cached_input_price_per_1m_tokens = 0.1, want 0`) {
			t.Fatalf("expected unexpected cached price error, got: %v", errs)
		}
	})

	t.Run("model drift from expected table fails", func(t *testing.T) {
		mutated := mutateEndpoint(t, "gemini-flash", func(ep map[string]any) {
			ep["model"] = "gemini-3-flash-preview"
		})
		errs := validateBootstrapEndpointPricing(mutated, wantPrices)
		if !containsSubstring(errs, `endpoint "gemini-flash": model = "gemini-3-flash-preview", want "gemini-helium"`) {
			t.Fatalf("expected model drift error, got: %v", errs)
		}
	})

	t.Run("price drift from expected table fails", func(t *testing.T) {
		mutated := mutateEndpoint(t, "gemini-pro", func(ep map[string]any) {
			ep["input_price_per_1m_tokens"] = 99.0
		})
		errs := validateBootstrapEndpointPricing(mutated, wantPrices)
		if !containsSubstring(errs, `endpoint "gemini-pro": input_price_per_1m_tokens = 99.00, want 3.00`) {
			t.Fatalf("expected price drift error, got: %v", errs)
		}
	})
}

func validateBootstrapEndpointPricing(data []byte, wantPrices map[string]expectedPrice) []string {
	var errs []string

	cfg, err := config.NewLoader().LoadFromBytes(data)
	if err != nil {
		return []string{fmt.Sprintf("load config: %v", err)}
	}
	if cfg.ModelRegistry == nil {
		return []string{"model_registry is nil"}
	}
	if err := cfg.ModelRegistry.Validate(); err != nil {
		errs = append(errs, fmt.Sprintf("model_registry.Validate: %v", err))
	}

	var product struct {
		Notes struct {
			Endpoints map[string]string `json:"endpoints"`
		} `json:"model_registry_notes"`
	}
	if err := json.Unmarshal(cfg.Product, &product); err != nil {
		return append(errs, fmt.Sprintf("unmarshal product: %v", err))
	}

	if len(cfg.ModelRegistry.Endpoints) != len(wantPrices) {
		errs = append(errs, fmt.Sprintf("endpoint count = %d, want %d", len(cfg.ModelRegistry.Endpoints), len(wantPrices)))
	}

	for name, ep := range cfg.ModelRegistry.Endpoints {
		if ep == nil {
			errs = append(errs, fmt.Sprintf("endpoint %q is nil", name))
			continue
		}
		if ep.InputPricePer1MTokens <= 0 {
			errs = append(errs, fmt.Sprintf("endpoint %q: input_price_per_1m_tokens must be > 0 (got %v)", name, ep.InputPricePer1MTokens))
		}
		if ep.OutputPricePer1MTokens <= 0 {
			errs = append(errs, fmt.Sprintf("endpoint %q: output_price_per_1m_tokens must be > 0 (got %v)", name, ep.OutputPricePer1MTokens))
		}
		if !pricingDateRe.MatchString(product.Notes.Endpoints[name]) {
			errs = append(errs, fmt.Sprintf("endpoint %q: product.model_registry_notes must include a YYYY-MM-DD verification date", name))
		}
		if want, exists := wantPrices[name]; exists {
			if ep.Model != want.model {
				errs = append(errs, fmt.Sprintf("endpoint %q: model = %q, want %q", name, ep.Model, want.model))
			}
			if ep.InputPricePer1MTokens != want.in {
				errs = append(errs, fmt.Sprintf("endpoint %q: input_price_per_1m_tokens = %.2f, want %.2f", name, ep.InputPricePer1MTokens, want.in))
			}
			if ep.OutputPricePer1MTokens != want.out {
				errs = append(errs, fmt.Sprintf("endpoint %q: output_price_per_1m_tokens = %.2f, want %.2f", name, ep.OutputPricePer1MTokens, want.out))
			}
		} else {
			errs = append(errs, fmt.Sprintf("unexpected endpoint %q not in expected pricing table", name))
		}
	}

	var loop struct {
		Cached map[string]float64 `json:"cached_input_price_per_1m_tokens"`
	}
	if err := json.Unmarshal(cfg.Components["teams-loop"].Config, &loop); err != nil {
		return append(errs, fmt.Sprintf("unmarshal teams-loop config: %v", err))
	}
	for name, want := range wantPrices {
		if loop.Cached[name] != want.cached {
			errs = append(errs, fmt.Sprintf("endpoint %q: teams-loop cached_input_price_per_1m_tokens = %v, want %v", name, loop.Cached[name], want.cached))
		}
	}

	for capName := range cfg.ModelRegistry.Capabilities {
		resolved := model.ResolveEndpointName(cfg.ModelRegistry, capName)
		if resolved == "" {
			errs = append(errs, fmt.Sprintf("capability %q failed to resolve to an endpoint", capName))
			continue
		}
		ep := cfg.ModelRegistry.GetEndpoint(resolved)
		if ep == nil || ep.InputPricePer1MTokens <= 0 || ep.OutputPricePer1MTokens <= 0 {
			errs = append(errs, fmt.Sprintf("capability %q resolved to unpriced endpoint %q", capName, resolved))
		}
	}

	return errs
}

func containsSubstring(items []string, needle string) bool {
	for _, item := range items {
		if strings.Contains(item, needle) {
			return true
		}
	}
	return false
}
