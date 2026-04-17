package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
	mcp "github.com/workergraph/workergraph/internal/api/mcp"
	"github.com/workergraph/workergraph/internal/config"
	internalserver "github.com/workergraph/workergraph/internal/server"
	"github.com/workergraph/workergraph/internal/store/memory"
)

const version = "0.1.0"

var build = "development"

var debug bool

func main() {
	root := &cobra.Command{
		Use:          "workergraph",
		Short:        "WorkerGraph — Observability and AI-readable interface for distributed worker pools",
		SilenceUsage: true,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			if debug {
				slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})))
			}
		},
	}
	root.PersistentFlags().BoolVar(&debug, "debug", false, "enable debug logging for HTTP requests")
	root.AddCommand(newServeCommand(), newVersionCommand(), newQueryCommand(), newAdapterCommand(), newMCPCommand())
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newServeCommand() *cobra.Command {
	var configPath string
	var addr string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the WorkerGraph server",
		RunE: func(_ *cobra.Command, _ []string) error {
			cfg, err := loadConfig(configPath)
			if err != nil {
				return err
			}
			if addr != "" {
				cfg.Server.HTTPAddr = addr
			}
			return internalserver.Run(cfg)
		},
	}
	cmd.Flags().StringVar(&configPath, "config", "workergraph.yaml", "path to configuration file")
	cmd.Flags().StringVar(&addr, "addr", "", "override HTTP listen address")
	return cmd
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version info",
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "WorkerGraph v%s\nBuild: %s\nGo: %s\n", version, build, runtime.Version())
		},
	}
}

func newQueryCommand() *cobra.Command {
	query := &cobra.Command{Use: "query", Short: "Query a running WorkerGraph server"}
	query.AddCommand(newQueuesQueryCommand(), newIncidentsQueryCommand(), newWorkersQueryCommand())
	return query
}

func newQueuesQueryCommand() *cobra.Command {
	var serverURL, environment, status, riskLevel, format string
	cmd := &cobra.Command{
		Use:   "queues",
		Short: "Query queues from a running server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			params := map[string]string{"environment": environment, "status": status, "risk_level": riskLevel}
			return fetchAndPrint(cmd.Context(), cmd.OutOrStdout(), serverURL, "/v1/queues", params, format)
		},
	}
	cmd.Flags().StringVar(&serverURL, "server", "http://localhost:8080", "WorkerGraph server base URL")
	cmd.Flags().StringVar(&environment, "environment", "", "filter by environment")
	cmd.Flags().StringVar(&status, "status", "", "filter by queue status")
	cmd.Flags().StringVar(&riskLevel, "risk-level", "", "filter by risk level")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	return cmd
}

func newIncidentsQueryCommand() *cobra.Command {
	var serverURL, status, severity, format string
	cmd := &cobra.Command{
		Use:   "incidents",
		Short: "Query incidents from a running server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			params := map[string]string{"status": status, "severity": severity}
			return fetchAndPrint(cmd.Context(), cmd.OutOrStdout(), serverURL, "/v1/incidents", params, format)
		},
	}
	cmd.Flags().StringVar(&serverURL, "server", "http://localhost:8080", "WorkerGraph server base URL")
	cmd.Flags().StringVar(&status, "status", "", "filter by incident status")
	cmd.Flags().StringVar(&severity, "severity", "", "filter by incident severity")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	return cmd
}

func newWorkersQueryCommand() *cobra.Command {
	var serverURL, status, poolID, format string
	cmd := &cobra.Command{
		Use:   "workers",
		Short: "Query workers from a running server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			params := map[string]string{"status": status, "pool_id": poolID}
			return fetchAndPrint(cmd.Context(), cmd.OutOrStdout(), serverURL, "/v1/workers", params, format)
		},
	}
	cmd.Flags().StringVar(&serverURL, "server", "http://localhost:8080", "WorkerGraph server base URL")
	cmd.Flags().StringVar(&status, "status", "", "filter by worker status")
	cmd.Flags().StringVar(&poolID, "pool-id", "", "filter by pool ID")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	return cmd
}

func newAdapterCommand() *cobra.Command {
	adapter := &cobra.Command{Use: "adapter", Short: "Inspect registered adapters"}
	var serverURL string
	list := &cobra.Command{
		Use:   "list",
		Short: "List registered adapters",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return fetchAndPrint(cmd.Context(), cmd.OutOrStdout(), serverURL, "/v1/adapters/health", nil, "text")
		},
	}
	list.Flags().StringVar(&serverURL, "server", "http://localhost:8080", "WorkerGraph server base URL")
	adapter.AddCommand(list)
	return adapter
}

func newMCPCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Start the MCP server in stdio mode",
		RunE: func(cmd *cobra.Command, _ []string) error {
			store := memory.NewStore()
			server := mcp.NewServer(store.Queues(), store.Jobs(), store.Attempts(), store.Workers(), store.Incidents(), store.Policies(), store.Owners())
			return server.ServeStdio(cmd.Context())
		},
	}
}

func loadConfig(path string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err == nil {
		return cfg, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return config.Default(), nil
	}
	return nil, err
}

func fetchAndPrint(ctx context.Context, out io.Writer, serverURL, endpoint string, params map[string]string, format string) error {
	base, err := url.Parse(serverURL)
	if err != nil {
		return err
	}
	base.Path = strings.TrimSuffix(base.Path, "/") + endpoint
	query := base.Query()
	for key, value := range params {
		if value != "" {
			query.Set(key, value)
		}
	}
	base.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return err
	}
	slog.Debug("HTTP request", "method", request.Method, "url", base.String())
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		if isConnectionRefused(err) {
			return fmt.Errorf("cannot reach WorkerGraph server at %s. Is the server running?\n  Try: make run", serverURL)
		}
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	slog.Debug("HTTP response", "status", response.Status, "body_length", len(body))
	if response.StatusCode >= http.StatusBadRequest {
		return fmt.Errorf("server returned %s: %s", response.Status, strings.TrimSpace(string(body)))
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		_, err = out.Write(body)
		return err
	}
	if format == "json" {
		_, err = fmt.Fprintln(out, string(body))
		return err
	}
	formatted, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, string(formatted))
	return err
}

func isConnectionRefused(err error) bool {
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return opErr.Op == "dial"
	}
	return false
}
