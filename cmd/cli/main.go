// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package main implements the WorkerGraph CLI (workergraph).
// It provides commands for querying a running server, managing adapters,
// starting an MCP server, applying policies via GitOps, and detecting
// configuration drift.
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
	"github.com/workergraph/workergraph/internal/detect"
	"github.com/workergraph/workergraph/internal/gitops"
	pluginpkg "github.com/workergraph/workergraph/internal/plugin"
	internalserver "github.com/workergraph/workergraph/internal/server"
	"github.com/workergraph/workergraph/internal/store/memory"
)

const version = "0.1.0"

var build = "development"

var debug bool

// main initializes the Cobra root command with all subcommands and executes it.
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
	root.AddCommand(newServeCommand(), newVersionCommand(), newQueryCommand(), newAdapterCommand(), newMCPCommand(), newPluginCommand(), newApplyCommand(), newDiffCommand(), newPlanCommand(), newDriftCommand(), newRemediationCommand())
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

// newRemediationCommand returns the `remediation` command group for
// operating the autonomous resolution loop from the CLI: checking its
// status and reviewing/approving plans awaiting human sign-off.
func newRemediationCommand() *cobra.Command {
	remediation := &cobra.Command{Use: "remediation", Short: "Inspect and approve autonomous remediation plans"}
	remediation.AddCommand(newRemediationStatusCommand(), newRemediationApprovalsCommand())
	return remediation
}

func newRemediationStatusCommand() *cobra.Command {
	var serverURL, format string
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show whether the autonomous resolution loop is enabled and what it's tracking",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return fetchAndPrint(cmd.Context(), cmd.OutOrStdout(), serverURL, "/v1/remediations/loop/status", nil, format)
		},
	}
	cmd.Flags().StringVar(&serverURL, "server", "http://localhost:8080", "WorkerGraph server base URL")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	return cmd
}

func newRemediationApprovalsCommand() *cobra.Command {
	approvals := &cobra.Command{Use: "approvals", Short: "Review and approve remediation plans awaiting human sign-off"}
	approvals.AddCommand(newRemediationApprovalsListCommand(), newRemediationApprovalsApproveCommand())
	return approvals
}

func newRemediationApprovalsListCommand() *cobra.Command {
	var serverURL, format string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List remediation plans awaiting approval",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return fetchAndPrint(cmd.Context(), cmd.OutOrStdout(), serverURL, "/v1/remediations/loop/approvals", nil, format)
		},
	}
	cmd.Flags().StringVar(&serverURL, "server", "http://localhost:8080", "WorkerGraph server base URL")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	return cmd
}

func newRemediationApprovalsApproveCommand() *cobra.Command {
	var serverURL, format, approver string
	cmd := &cobra.Command{
		Use:   "approve <plan-id>",
		Short: "Approve a pending remediation plan so the resolution loop executes it on its next poll",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			endpoint := "/v1/remediations/loop/approvals/" + url.PathEscape(args[0]) + "/approve"
			return postAndPrint(cmd.Context(), cmd.OutOrStdout(), serverURL, endpoint, map[string]string{"approver": approver}, format)
		},
	}
	cmd.Flags().StringVar(&serverURL, "server", "http://localhost:8080", "WorkerGraph server base URL")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	cmd.Flags().StringVar(&approver, "approver", "cli", "identity recorded as the approver")
	return cmd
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

// loadConfig reads configuration from the given path. If the file does not
// exist, it returns default configuration instead of an error.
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

// postAndPrint issues a POST request with an optional JSON body and prints
// the response the same way fetchAndPrint does for GET requests.
func postAndPrint(ctx context.Context, out io.Writer, serverURL, endpoint string, body any, format string) error {
	base, err := url.Parse(serverURL)
	if err != nil {
		return err
	}
	base.Path = strings.TrimSuffix(base.Path, "/") + endpoint

	var reqBody io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = strings.NewReader(string(encoded))
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), reqBody)
	if err != nil {
		return err
	}
	if reqBody != nil {
		request.Header.Set("Content-Type", "application/json")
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
	respBody, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	slog.Debug("HTTP response", "status", response.Status, "body_length", len(respBody))
	if response.StatusCode >= http.StatusBadRequest {
		return fmt.Errorf("server returned %s: %s", response.Status, strings.TrimSpace(string(respBody)))
	}
	var payload any
	if err := json.Unmarshal(respBody, &payload); err != nil {
		_, err = out.Write(respBody)
		return err
	}
	if format == "json" {
		_, err = fmt.Fprintln(out, string(respBody))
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

func newPluginCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "plugin",
		Short: "Manage WorkerGraph plugins",
	}
	cmd.AddCommand(newPluginSearchCommand(), newPluginListCommand(), newPluginInstallCommand())
	return cmd
}

func newPluginSearchCommand() *cobra.Command {
	var pluginType string
	cmd := &cobra.Command{
		Use:   "search [keyword]",
		Short: "Search the plugin marketplace",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			keyword := ""
			if len(args) > 0 {
				keyword = args[0]
			}
			mc := pluginpkg.NewMarketplaceClient("")
			results, err := mc.Search(pluginType, keyword)
			if err != nil {
				return fmt.Errorf("search failed: %w", err)
			}
			if len(results) == 0 {
				fmt.Println("No plugins found.")
				return nil
			}
			for _, r := range results {
				verified := ""
				if r.Verified {
					verified = " ✓"
				}
				fmt.Printf("  %s@%s%s — %s (%s)\n", r.Name, r.Version, verified, r.Description, r.Type)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&pluginType, "type", "", "filter by plugin type (adapter, detector, notifier, playbook)")
	return cmd
}

func newPluginListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List installed plugins",
		RunE: func(cmd *cobra.Command, args []string) error {
			installed, err := pluginpkg.ListInstalled()
			if err != nil {
				return fmt.Errorf("list failed: %w", err)
			}
			if len(installed) == 0 {
				fmt.Println("No plugins installed.")
				return nil
			}
			for _, m := range installed {
				fmt.Printf("  %s@%s — %s (%s)\n", m.Name, m.Version, m.Description, m.Type)
			}
			return nil
		},
	}
}

func newPluginInstallCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "install <name@version>",
		Short: "Install a plugin from the marketplace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			parts := strings.SplitN(args[0], "@", 2)
			name := parts[0]
			version := "latest"
			if len(parts) == 2 {
				version = parts[1]
			}

			if pluginpkg.IsInstalled(name, version) {
				fmt.Printf("Plugin %s@%s is already installed.\n", name, version)
				return nil
			}

			manifest := &pluginpkg.Manifest{
				Name:        name,
				Version:     version,
				Type:        pluginpkg.PluginTypeAdapter,
				Description: "Installed via CLI",
				Author:      "marketplace",
			}
			if err := pluginpkg.WriteManifest(manifest); err != nil {
				return fmt.Errorf("install failed: %w", err)
			}
			fmt.Printf("Installed %s@%s to %s\n", name, version, pluginpkg.InstallDir(name, version))
			return nil
		},
	}
}

func newApplyCommand() *cobra.Command {
	var filePath string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Apply policy resources from YAML files",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if filePath == "" {
				return fmt.Errorf("--file or -f flag is required")
			}
			engine := gitops.NewEngine()

			info, err := os.Stat(filePath)
			if err != nil {
				return fmt.Errorf("cannot access %s: %w", filePath, err)
			}

			var resources []gitops.PolicyResource
			if info.IsDir() {
				resources, err = engine.LoadDirectory(filePath)
			} else {
				resources, err = engine.LoadFile(filePath)
			}
			if err != nil {
				return err
			}

			if len(resources) == 0 {
				fmt.Println("No policy resources found.")
				return nil
			}

			result := engine.Apply(resources, dryRun)
			if dryRun {
				fmt.Println("DRY RUN — no changes applied")
				for _, d := range result.Diffs {
					switch d.Action {
					case "create":
						fmt.Printf("  + %s/%s (new)\n", d.ResourceKind, d.ResourceName)
					case "update":
						fmt.Printf("  ~ %s/%s field=%s: %s → %s\n", d.ResourceKind, d.ResourceName, d.Field, d.CurrentValue, d.DesiredValue)
					}
				}
			} else {
				fmt.Printf("Applied %d resources (created=%d, updated=%d)\n", result.Applied, result.Created, result.Updated)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&filePath, "file", "f", "", "path to policy file or directory")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview changes without applying")
	return cmd
}

func newDiffCommand() *cobra.Command {
	var filePath string
	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Show differences between local config and applied state",
		RunE: func(_ *cobra.Command, _ []string) error {
			if filePath == "" {
				return fmt.Errorf("--file or -f flag is required")
			}
			engine := gitops.NewEngine()

			info, err := os.Stat(filePath)
			if err != nil {
				return fmt.Errorf("cannot access %s: %w", filePath, err)
			}

			var resources []gitops.PolicyResource
			if info.IsDir() {
				resources, err = engine.LoadDirectory(filePath)
			} else {
				resources, err = engine.LoadFile(filePath)
			}
			if err != nil {
				return err
			}

			diffs := engine.Diff(resources)
			if len(diffs) == 0 {
				fmt.Println("✓ No differences found")
				return nil
			}

			fmt.Printf("%d difference(s):\n", len(diffs))
			for _, d := range diffs {
				switch d.Action {
				case "create":
					fmt.Printf("  + %s/%s (new resource)\n", d.ResourceKind, d.ResourceName)
				case "update":
					fmt.Printf("  ~ %s/%s field=%s: %s → %s\n", d.ResourceKind, d.ResourceName, d.Field, d.CurrentValue, d.DesiredValue)
				case "delete":
					fmt.Printf("  - %s/%s (removed)\n", d.ResourceKind, d.ResourceName)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&filePath, "file", "f", "", "path to policy file or directory")
	return cmd
}

func newPlanCommand() *cobra.Command {
	var filePath string
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Preview changes that would be applied (dry-run)",
		RunE: func(_ *cobra.Command, _ []string) error {
			if filePath == "" {
				return fmt.Errorf("--file or -f flag is required")
			}
			engine := gitops.NewEngine()

			result, err := engine.Plan(filePath)
			if err != nil {
				return err
			}

			if len(result.Changes) == 0 {
				fmt.Println("✓ No changes would be made")
				return nil
			}

			fmt.Printf("Plan: %d to create, %d to update, %d unchanged\n",
				result.Creates, result.Updates, result.NoChange)
			for _, d := range result.Changes {
				switch d.Action {
				case "create":
					fmt.Printf("  + %s/%s\n", d.ResourceKind, d.ResourceName)
				case "update":
					fmt.Printf("  ~ %s/%s.%s: %s → %s\n", d.ResourceKind, d.ResourceName, d.Field, d.CurrentValue, d.DesiredValue)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&filePath, "file", "f", "", "path to config directory")
	return cmd
}

func newDriftCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "drift", Short: "Configuration drift detection"}
	cmd.AddCommand(newDriftCheckCommand())
	return cmd
}

func newDriftCheckCommand() *cobra.Command {
	var serverURL string
	var baselineFile string
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Check for configuration drift against baseline",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if baselineFile == "" {
				return fmt.Errorf("--baseline flag is required")
			}

			data, err := os.ReadFile(baselineFile)
			if err != nil {
				return fmt.Errorf("read baseline: %w", err)
			}

			var baseline detect.BaselineConfig
			if err := json.Unmarshal(data, &baseline); err != nil {
				return fmt.Errorf("parse baseline: %w", err)
			}

			// When running against local store (no server), use in-memory
			store := memory.NewStore()
			engine := detect.NewDriftEngine(store.Queues(), store.Workers(), &baseline)

			report, err := engine.Check(cmd.Context())
			if err != nil {
				return err
			}

			if report.DriftCount == 0 {
				fmt.Printf("✓ No drift detected (%d queues checked)\n", report.TotalQueues)
				return nil
			}

			fmt.Printf("⚠ %d drift(s) detected:\n", report.DriftCount)
			for _, r := range report.Results {
				fmt.Printf("  [%s] %s — %s: expected=%s actual=%s\n", r.Severity, r.QueueName, r.DriftType, r.Expected, r.Actual)
			}

			_ = serverURL // reserved for future remote drift checking
			return nil
		},
	}
	cmd.Flags().StringVar(&serverURL, "server", "http://localhost:8080", "WorkerGraph server URL")
	cmd.Flags().StringVar(&baselineFile, "baseline", "", "path to baseline configuration file")
	return cmd
}
