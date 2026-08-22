package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"kea-api/internal/api"
	"kea-api/internal/hmrc"
	"kea-api/internal/mcp"
	"kea-api/internal/repository"
	"kea-api/internal/service"
	"kea-api/internal/workos"
)

// @title Kea API
// @version 2.0.0
// @description API for filing CT600 and Accounts.
// @host ct600.tallstreet.com
// @BasePath /
// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-API-Key
func main() {
	// Initialize Dependencies
	hmrcClient := hmrc.NewClient(
		"https://transaction-engine.tax.service.gov.uk/submission",
	)
	store := repository.NewFilingStore()
	renderer := service.NewRenderer("templates")

	apiHandler := &api.API{
		HMRCClient: hmrcClient,
		Store:      store,
		Renderer:   renderer,
	}

	mux := http.NewServeMux()

	// API routes
	api.RegisterRoutes(mux, apiHandler)

	// Register MCP Server on SSE
	mcp.RegisterMCPServer(apiHandler, mux)

	// Apply Middlewares (Idempotency -> Auth)
	// Health endpoint bypasses Auth inside ApiKeyMiddleware
	workosApiKey := os.Getenv("WORKOS_API_KEY")
	var workosClient workos.WorkOSClient
	if workosApiKey != "" {
		workosClient = workos.NewClient(workosApiKey, "")
	}
	handler := api.ApiKeyMiddleware(workosClient)(mux)
	handler = api.IdempotencyMiddleware(handler)

	port := ":8080"
	fmt.Printf("Server listening on port %s\n", port)
	if err := http.ListenAndServe(port, handler); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
