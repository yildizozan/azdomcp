// Command azdomcp is an MCP (stdio) server that exposes Azure DevOps Server
// (on-premises / TFS) projects, build/YAML pipelines, and classic Release
// Management — including logs — to AI agents, authenticating with a PAT.
//
// Configuration is via environment variables (see internal/config). All logging
// goes to stderr; stdout carries the JSON-RPC protocol.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/mark3labs/mcp-go/server"

	"azdomcp/internal/azdo"
	"azdomcp/internal/config"
	"azdomcp/internal/tools"
)

// version is the server version reported to MCP clients.
const version = "0.1.0"

func main() {
	log.SetOutput(os.Stderr)
	log.SetFlags(0)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("azdomcp: config error: %v", err)
	}
	if cfg.TLSInsecure {
		log.Printf("azdomcp: WARNING AZDO_TLS_INSECURE is set — TLS certificate verification is DISABLED")
	}

	httpClient, err := config.NewHTTPClient(cfg.TLSInsecure, cfg.CACertPath, cfg.Timeout)
	if err != nil {
		log.Fatalf("azdomcp: http client error: %v", err)
	}

	client := azdo.NewClient(cfg, httpClient)

	s := server.NewMCPServer(
		"azure-devops-server",
		version,
		server.WithToolCapabilities(true),
		server.WithRecovery(),
	)
	tools.RegisterAll(s, client)

	// Transport selected by AZDO_TRANSPORT (stdio|http).
	if cfg.Transport == "http" {
		httpSrv := server.NewStreamableHTTPServer(s,
			server.WithEndpointPath(cfg.HTTPPath),
			server.WithStateLess(cfg.HTTPStateless),
		)
		log.Printf("azdomcp %s ready on http://%s%s (streamable http, stateless=%t) — collection %s/%s (api-version %s, release %s)",
			version, cfg.HTTPAddr, cfg.HTTPPath, cfg.HTTPStateless,
			cfg.ServerURL, cfg.Collection, cfg.APIVersion, cfg.ReleaseCoreAPIVersion)
		srv := &http.Server{Handler: newHTTPHandler(httpSrv, cfg.HTTPPath, cfg.HTTPAllowedOrigins)}
		ln, err := net.Listen("tcp", cfg.HTTPAddr)
		if err == nil {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			err = serveUntilDone(ctx, srv, ln, shutdownGrace)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "azdomcp: http server error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	log.Printf("azdomcp %s ready on stdio — collection %s/%s (build/core api-version %s, release %s); waiting for an MCP client on stdin",
		version, cfg.ServerURL, cfg.Collection, cfg.APIVersion, cfg.ReleaseCoreAPIVersion)

	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "azdomcp: server error: %v\n", err)
		os.Exit(1)
	}
}
