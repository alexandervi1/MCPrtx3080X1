//go:build windows

package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandervi1/MCPrtx3080X1/internal/config"
	"github.com/alexandervi1/MCPrtx3080X1/internal/server"
)

func main() {
	configPath := config.DefaultPath()
	cfg := config.Load(configPath)
	fmt.Fprintf(os.Stderr, "px1-mcp: config %s\n", configPath)

	srv := server.New(cfg, configPath)
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("px1-mcp: %v", err)
	}
}
