// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/store"
)

// ScheduleConfig configures automated report generation.
type ScheduleConfig struct {
	Enabled   bool              `yaml:"enabled" json:"enabled"`
	Schedule  string            `yaml:"schedule" json:"schedule"` // "daily", "weekly", "monthly"
	Framework ComplianceFramework `yaml:"framework" json:"framework"`
	Retention time.Duration     `yaml:"retention" json:"retention"`
}

// HashChainEntry represents a link in the cryptographic hash chain for tamper detection.
type HashChainEntry struct {
	Sequence    int       `json:"sequence"`
	EntryID     string    `json:"entry_id"`
	Action      string    `json:"action"`
	Actor       string    `json:"actor"`
	Timestamp   time.Time `json:"timestamp"`
	ContentHash string    `json:"content_hash"`
	PrevHash    string    `json:"prev_hash"`
	ChainHash   string    `json:"chain_hash"`
}

// RetentionPolicy defines how long audit data is retained.
type RetentionPolicy struct {
	Name           string        `json:"name" yaml:"name"`
	MaxAge         time.Duration `json:"max_age" yaml:"max_age"`
	MaxEntries     int           `json:"max_entries" yaml:"max_entries"`
	ArchiveEnabled bool          `json:"archive_enabled" yaml:"archive_enabled"`
}

// DefaultRetentionPolicy returns a sensible default retention policy.
func DefaultRetentionPolicy() RetentionPolicy {
	return RetentionPolicy{
		Name:           "default",
		MaxAge:         365 * 24 * time.Hour, // 1 year
		MaxEntries:     1_000_000,
		ArchiveEnabled: true,
	}
}

// AdvancedReportGenerator extends ReportGenerator with scheduling,
// hash chains, retention, and HTML export.
type AdvancedReportGenerator struct {
	*ReportGenerator
	mu         sync.RWMutex
	reports    []ComplianceReport
	hashChain  []HashChainEntry
	retention  RetentionPolicy
	schedules  []ScheduleConfig
	lastHash   string
	sequence   int
}

// NewAdvancedReportGenerator creates an advanced report generator.
func NewAdvancedReportGenerator(auditStore store.AuditStore, retention RetentionPolicy) *AdvancedReportGenerator {
	return &AdvancedReportGenerator{
		ReportGenerator: NewReportGenerator(auditStore),
		reports:         make([]ComplianceReport, 0),
		hashChain:       make([]HashChainEntry, 0),
		retention:       retention,
		lastHash:        "genesis",
	}
}

// AddSchedule adds a report generation schedule.
func (arg *AdvancedReportGenerator) AddSchedule(schedule ScheduleConfig) {
	arg.mu.Lock()
	defer arg.mu.Unlock()
	arg.schedules = append(arg.schedules, schedule)
}

// RunScheduler starts the scheduled report generation loop.
func (arg *AdvancedReportGenerator) RunScheduler(ctx context.Context) error {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			arg.checkSchedules(ctx)
		}
	}
}

func (arg *AdvancedReportGenerator) checkSchedules(ctx context.Context) {
	arg.mu.RLock()
	schedules := make([]ScheduleConfig, len(arg.schedules))
	copy(schedules, arg.schedules)
	arg.mu.RUnlock()

	now := time.Now().UTC()
	for _, s := range schedules {
		if !s.Enabled {
			continue
		}
		var from time.Time
		switch s.Schedule {
		case "daily":
			from = now.Add(-24 * time.Hour)
		case "weekly":
			from = now.Add(-7 * 24 * time.Hour)
		case "monthly":
			from = now.Add(-30 * 24 * time.Hour)
		default:
			continue
		}

		report, err := arg.GenerateReport(ctx, s.Framework, from, now)
		if err != nil {
			slog.Error("scheduled report generation failed",
				"framework", s.Framework,
				"schedule", s.Schedule,
				"error", err,
			)
			continue
		}

		arg.mu.Lock()
		arg.reports = append(arg.reports, *report)
		arg.mu.Unlock()

		slog.Info("scheduled report generated",
			"framework", s.Framework,
			"report_id", report.ID,
			"compliance_rate", report.ComplianceRate,
		)
	}

	// Apply retention
	arg.applyRetention()
}

// GenerateOnDemand generates a report on demand and stores it.
func (arg *AdvancedReportGenerator) GenerateOnDemand(ctx context.Context, framework ComplianceFramework, from, to time.Time) (*ComplianceReport, error) {
	report, err := arg.GenerateReport(ctx, framework, from, to)
	if err != nil {
		return nil, err
	}

	arg.mu.Lock()
	arg.reports = append(arg.reports, *report)
	arg.mu.Unlock()

	return report, nil
}

// ListReports returns all generated reports.
func (arg *AdvancedReportGenerator) ListReports() []ComplianceReport {
	arg.mu.RLock()
	defer arg.mu.RUnlock()

	result := make([]ComplianceReport, len(arg.reports))
	copy(result, arg.reports)
	sort.Slice(result, func(i, j int) bool {
		return result[i].GeneratedAt.After(result[j].GeneratedAt)
	})
	return result
}

// GetReport returns a specific report by ID.
func (arg *AdvancedReportGenerator) GetReport(reportID string) (*ComplianceReport, bool) {
	arg.mu.RLock()
	defer arg.mu.RUnlock()

	for i, r := range arg.reports {
		if r.ID == reportID {
			return &arg.reports[i], true
		}
	}
	return nil, false
}

// ExportHTML writes the report as an HTML document.
func (arg *AdvancedReportGenerator) ExportHTML(report *ComplianceReport, w io.Writer) error {
	tmpl, err := template.New("report").Parse(complianceHTMLTemplate)
	if err != nil {
		return fmt.Errorf("compliance: parse template: %w", err)
	}
	return tmpl.Execute(w, report)
}

// AppendToHashChain adds an audit entry to the cryptographic hash chain.
func (arg *AdvancedReportGenerator) AppendToHashChain(entryID, action, actor string, timestamp time.Time, detail string) HashChainEntry {
	arg.mu.Lock()
	defer arg.mu.Unlock()

	arg.sequence++
	contentHash := computeHash(fmt.Sprintf("%s|%s|%s|%s|%s", entryID, action, actor, timestamp.Format(time.RFC3339), detail))
	chainHash := computeHash(fmt.Sprintf("%s|%s", arg.lastHash, contentHash))

	entry := HashChainEntry{
		Sequence:    arg.sequence,
		EntryID:     entryID,
		Action:      action,
		Actor:       actor,
		Timestamp:   timestamp,
		ContentHash: contentHash,
		PrevHash:    arg.lastHash,
		ChainHash:   chainHash,
	}

	arg.hashChain = append(arg.hashChain, entry)
	arg.lastHash = chainHash

	return entry
}

// VerifyHashChain validates the integrity of the entire hash chain.
func (arg *AdvancedReportGenerator) VerifyHashChain() (bool, int) {
	arg.mu.RLock()
	defer arg.mu.RUnlock()

	if len(arg.hashChain) == 0 {
		return true, 0
	}

	prevHash := "genesis"
	for i, entry := range arg.hashChain {
		expectedChain := computeHash(fmt.Sprintf("%s|%s", prevHash, entry.ContentHash))
		if expectedChain != entry.ChainHash {
			return false, i
		}
		if entry.PrevHash != prevHash {
			return false, i
		}
		prevHash = entry.ChainHash
	}

	return true, len(arg.hashChain)
}

// GetHashChain returns the full hash chain for audit inspection.
func (arg *AdvancedReportGenerator) GetHashChain() []HashChainEntry {
	arg.mu.RLock()
	defer arg.mu.RUnlock()

	result := make([]HashChainEntry, len(arg.hashChain))
	copy(result, arg.hashChain)
	return result
}

// ChainOfCustody returns the hash chain entries for a specific remediation.
func (arg *AdvancedReportGenerator) ChainOfCustody(targetID string) []HashChainEntry {
	arg.mu.RLock()
	defer arg.mu.RUnlock()

	var result []HashChainEntry
	for _, entry := range arg.hashChain {
		if entry.EntryID == targetID || strings.Contains(entry.Action, targetID) {
			result = append(result, entry)
		}
	}
	return result
}

func (arg *AdvancedReportGenerator) applyRetention() {
	arg.mu.Lock()
	defer arg.mu.Unlock()

	if arg.retention.MaxAge > 0 {
		cutoff := time.Now().Add(-arg.retention.MaxAge)
		var kept []ComplianceReport
		for _, r := range arg.reports {
			if !r.GeneratedAt.Before(cutoff) {
				kept = append(kept, r)
			}
		}
		arg.reports = kept
	}

	if arg.retention.MaxEntries > 0 && len(arg.reports) > arg.retention.MaxEntries {
		arg.reports = arg.reports[len(arg.reports)-arg.retention.MaxEntries:]
	}
}

func computeHash(data string) string {
	h := sha256.Sum256([]byte(data))
	return hex.EncodeToString(h[:])
}

const complianceHTMLTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{{.Title}}</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif; max-width: 960px; margin: 0 auto; padding: 2rem; color: #333; }
        h1 { color: #1a1a2e; border-bottom: 2px solid #e0e0e0; padding-bottom: 0.5rem; }
        .summary { display: grid; grid-template-columns: repeat(4, 1fr); gap: 1rem; margin: 1.5rem 0; }
        .metric { background: #f8f9fa; border-radius: 8px; padding: 1rem; text-align: center; }
        .metric .value { font-size: 2rem; font-weight: bold; }
        .metric .label { font-size: 0.85rem; color: #666; }
        .passed .value { color: #28a745; }
        .failed .value { color: #dc3545; }
        table { width: 100%; border-collapse: collapse; margin: 1.5rem 0; }
        th, td { padding: 0.75rem; text-align: left; border-bottom: 1px solid #e0e0e0; }
        th { background: #f8f9fa; font-weight: 600; }
        .status-passed { color: #28a745; font-weight: 600; }
        .status-failed { color: #dc3545; font-weight: 600; }
        .status-partial { color: #ffc107; font-weight: 600; }
        .footer { margin-top: 2rem; padding-top: 1rem; border-top: 1px solid #e0e0e0; font-size: 0.85rem; color: #666; }
    </style>
</head>
<body>
    <h1>{{.Title}}</h1>
    <p><strong>Framework:</strong> {{.Framework}} | <strong>Period:</strong> {{.PeriodStart.Format "2006-01-02"}} to {{.PeriodEnd.Format "2006-01-02"}} | <strong>Generated:</strong> {{.GeneratedAt.Format "2006-01-02 15:04:05 UTC"}}</p>

    <div class="summary">
        <div class="metric"><div class="value">{{.TotalControls}}</div><div class="label">Total Controls</div></div>
        <div class="metric passed"><div class="value">{{.PassedControls}}</div><div class="label">Passed</div></div>
        <div class="metric failed"><div class="value">{{.FailedControls}}</div><div class="label">Failed</div></div>
        <div class="metric"><div class="value">{{printf "%.1f" .ComplianceRate}}%</div><div class="label">Compliance Rate</div></div>
    </div>

    <h2>Control Assessment</h2>
    <table>
        <thead>
            <tr><th>Control ID</th><th>Control Name</th><th>Status</th><th>Evidence Count</th><th>Findings</th></tr>
        </thead>
        <tbody>
            {{range .Controls}}
            <tr>
                <td>{{.ControlID}}</td>
                <td>{{.ControlName}}</td>
                <td class="status-{{.Status}}">{{.Status}}</td>
                <td>{{.EvidenceCount}}</td>
                <td>{{range .Findings}}{{.}} {{end}}</td>
            </tr>
            {{end}}
        </tbody>
    </table>

    <h2>Evidence Trail</h2>
    <table>
        <thead>
            <tr><th>ID</th><th>Control</th><th>Type</th><th>Summary</th><th>Actor</th><th>Timestamp</th></tr>
        </thead>
        <tbody>
            {{range .Evidence}}
            <tr>
                <td>{{.ID}}</td>
                <td>{{.ControlID}}</td>
                <td>{{.Type}}</td>
                <td>{{.Summary}}</td>
                <td>{{.Actor}}</td>
                <td>{{.Timestamp.Format "2006-01-02 15:04:05"}}</td>
            </tr>
            {{end}}
        </tbody>
    </table>

    <div class="footer">
        <p>Report ID: {{.ID}} | Generated by WorkerGraph Compliance Engine</p>
    </div>
</body>
</html>`
