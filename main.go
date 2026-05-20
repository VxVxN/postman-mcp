package main

import (
	"fmt"
	"os"

	"github.com/VxVxN/postman-mcp/postman"

	"github.com/mark3labs/mcp-go/server"
)

func main() {
	apiKey := os.Getenv("POSTMAN_API_KEY")
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "POSTMAN_API_KEY is not set")
		os.Exit(1)
	}

	s := server.NewMCPServer(
		"postman-mcp",
		"0.1.0",
		server.WithToolCapabilities(false),
	)

	registerTools(s, postman.NewClient(apiKey))

	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}
