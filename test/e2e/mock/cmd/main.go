// Package main provides the standalone mock servers for E2E testing.
// It runs OpenAI and AGNTCY mock servers.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/c360studio/semteams/test/e2e/mock"
)

func main() {
	port := flag.Int("port", 8080, "Port for OpenAI mock server")
	agntcyPort := flag.Int("agntcy-port", 8081, "Port for AGNTCY mock server")
	fixturePath := flag.String("fixture", "", "Path to a YAML fixture file for deterministic journey responses (optional; takes precedence over the default heuristic)")
	oidcHost := flag.String("oidc-host", "mock-llm", "Name the backend uses for the stand-in OpenID Connect provider")
	oidcPort := flag.Int("oidc-port", 8443, "Port for the stand-in provider")
	oidcBrowserURL := flag.String("oidc-browser-url", "https://localhost:8443", "Address the browser uses for the stand-in provider")
	oidcCertFile := flag.String("oidc-cert-file", "", "Where to write the stand-in provider's certificate; the provider runs only when this is set")
	flag.Parse()

	// First, so that the certificate exists once the OpenAI server reports healthy.
	if *oidcCertFile != "" {
		oidcServer, err := mock.NewOIDCServer(*oidcHost, *oidcPort, *oidcBrowserURL, *oidcCertFile)
		if err != nil {
			log.Fatalf("Failed to set up the stand-in provider: %v", err)
		}
		if err := oidcServer.Start(); err != nil {
			log.Fatalf("Failed to start the stand-in provider: %v", err)
		}
		defer func() { _ = oidcServer.Stop() }()
		log.Printf("Stand-in OpenID Connect provider at %s", oidcServer.Issuer())
	}

	// Start OpenAI mock server
	openaiAddr := fmt.Sprintf(":%d", *port)
	openaiServer := mock.NewOpenAIServer().
		WithToolArgs("query_entity", `{"entity_id": "c360.logistics.environmental.sensor.temperature.temp-sensor-001"}`).
		// Return JSON format for workflow condition evaluation
		WithCompletionContent(`{"valid": true, "summary": "Analysis complete. Temperature sensor reading exceeds threshold. Recommend monitoring HVAC system."}`)

	// Load fixture if provided. When set, the fixture drives responses
	// deterministically regardless of request state (see WithFixture).
	if *fixturePath != "" {
		fixture, err := mock.LoadFixture(*fixturePath)
		if err != nil {
			log.Fatalf("Failed to load fixture %q: %v", *fixturePath, err)
		}
		openaiServer = openaiServer.WithFixture(fixture)
		log.Printf("Loaded fixture: %s (%d responses) from %s", fixture.Name, len(fixture.Responses), *fixturePath)
	}

	if err := openaiServer.Start(openaiAddr); err != nil {
		log.Fatalf("Failed to start OpenAI mock server: %v", err)
	}
	log.Printf("Mock OpenAI server listening on %s", openaiServer.URL())
	log.Printf("  Health endpoint: %s/health", openaiServer.URL())
	log.Printf("  Chat completions: %s/v1/chat/completions", openaiServer.URL())

	// Start AGNTCY mock server
	agntcyAddr := fmt.Sprintf(":%d", *agntcyPort)
	agntcyServer := mock.NewAGNTCYServer()

	if err := agntcyServer.Start(agntcyAddr); err != nil {
		log.Fatalf("Failed to start AGNTCY mock server: %v", err)
	}
	log.Printf("Mock AGNTCY server listening on %s", agntcyServer.URL())
	log.Printf("  Directory: %s/v1/agents/register", agntcyServer.URL())
	log.Printf("  OTEL HTTP: %s/v1/traces", agntcyServer.URL())

	// Wait for shutdown signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	log.Println("Shutting down...")
	if err := openaiServer.Stop(); err != nil {
		log.Printf("Error stopping OpenAI mock: %v", err)
	}
	if err := agntcyServer.Stop(); err != nil {
		log.Printf("Error stopping AGNTCY mock: %v", err)
	}
}
