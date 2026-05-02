// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package audit

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// ComplianceFramework identifies a compliance standard.
type ComplianceFramework string

const (
	FrameworkSOC2     ComplianceFramework = "soc2"
	FrameworkISO27001 ComplianceFramework = "iso27001"
	FrameworkHIPAA    ComplianceFramework = "hipaa"
	FrameworkPCI      ComplianceFramework = "pci"
)

// ControlMapping maps an audit action to a compliance control.
type ControlMapping struct {
	ControlID   string              `json:"control_id"`
	ControlName string              `json:"control_name"`
	Framework   ComplianceFramework `json:"framework"`
	Description string              `json:"description"`
	Actions     []string            `json:"actions"`
}

// EvidenceItem represents a piece of compliance evidence.
type EvidenceItem struct {
	ID          string    `json:"id"`
	ControlID   string    `json:"control_id"`
	Type        string    `json:"type"` // "audit_log", "policy_change", "remediation", "slo_compliance"
	Summary     string    `json:"summary"`
	Actor       string    `json:"actor"`
	Timestamp   time.Time `json:"timestamp"`
	Detail      map[string]interface{} `json:"detail,omitempty"`
}

// ComplianceReport is an audit-ready compliance report.
type ComplianceReport struct {
	ID            string              `json:"id"`
	Framework     ComplianceFramework `json:"framework"`
	Title         string              `json:"title"`
	GeneratedAt   time.Time           `json:"generated_at"`
	PeriodStart   time.Time           `json:"period_start"`
	PeriodEnd     time.Time           `json:"period_end"`
	Controls      []ControlResult     `json:"controls"`
	TotalControls int                 `json:"total_controls"`
	PassedControls int                `json:"passed_controls"`
	FailedControls int                `json:"failed_controls"`
	ComplianceRate float64            `json:"compliance_rate"`
	Evidence       []EvidenceItem     `json:"evidence"`
}

// ControlResult represents the compliance status of a single control.
type ControlResult struct {
	ControlID     string         `json:"control_id"`
	ControlName   string         `json:"control_name"`
	Status        string         `json:"status"` // "passed", "failed", "partial", "not_applicable"
	EvidenceCount int            `json:"evidence_count"`
	Findings      []string       `json:"findings,omitempty"`
}

// ReportGenerator generates compliance reports from audit data.
type ReportGenerator struct {
	auditStore store.AuditStore
	mappings   map[ComplianceFramework][]ControlMapping
}

// NewReportGenerator creates a new report generator.
func NewReportGenerator(auditStore store.AuditStore) *ReportGenerator {
	rg := &ReportGenerator{
		auditStore: auditStore,
		mappings:   make(map[ComplianceFramework][]ControlMapping),
	}
	rg.mappings[FrameworkSOC2] = soc2Mappings()
	rg.mappings[FrameworkISO27001] = iso27001Mappings()
	return rg
}

// GenerateReport produces a compliance report for the given framework and period.
func (rg *ReportGenerator) GenerateReport(ctx context.Context, framework ComplianceFramework, from, to time.Time) (*ComplianceReport, error) {
	mappings, ok := rg.mappings[framework]
	if !ok {
		return nil, fmt.Errorf("compliance: unknown framework %q", framework)
	}

	entries, err := rg.auditStore.ListAuditEntries(ctx)
	if err != nil {
		return nil, fmt.Errorf("compliance: list audit entries: %w", err)
	}

	// Filter to period
	var periodEntries []domain.AuditEntry
	for _, e := range entries {
		if (e.CreatedAt.Equal(from) || e.CreatedAt.After(from)) &&
			(e.CreatedAt.Equal(to) || e.CreatedAt.Before(to)) {
			periodEntries = append(periodEntries, e)
		}
	}

	// Build evidence and evaluate controls
	evidence := rg.collectEvidence(periodEntries, mappings)
	controls := rg.evaluateControls(mappings, evidence)

	passed := 0
	failed := 0
	for _, c := range controls {
		if c.Status == "passed" {
			passed++
		} else if c.Status == "failed" {
			failed++
		}
	}

	complianceRate := 0.0
	if len(controls) > 0 {
		complianceRate = float64(passed) / float64(len(controls)) * 100
	}

	report := &ComplianceReport{
		ID:             fmt.Sprintf("cr_%s_%d", framework, time.Now().UnixNano()),
		Framework:      framework,
		Title:          fmt.Sprintf("%s Compliance Report", strings.ToUpper(string(framework))),
		GeneratedAt:    time.Now().UTC(),
		PeriodStart:    from,
		PeriodEnd:      to,
		Controls:       controls,
		TotalControls:  len(controls),
		PassedControls: passed,
		FailedControls: failed,
		ComplianceRate: complianceRate,
		Evidence:       evidence,
	}

	return report, nil
}

// ExportCSV writes the report as CSV.
func (rg *ReportGenerator) ExportCSV(report *ComplianceReport, w io.Writer) error {
	writer := csv.NewWriter(w)
	defer writer.Flush()

	// Header
	if err := writer.Write([]string{
		"Control ID", "Control Name", "Status", "Evidence Count", "Findings",
	}); err != nil {
		return fmt.Errorf("compliance: write CSV header: %w", err)
	}

	for _, c := range report.Controls {
		findings := strings.Join(c.Findings, "; ")
		if err := writer.Write([]string{
			c.ControlID, c.ControlName, c.Status,
			fmt.Sprintf("%d", c.EvidenceCount), findings,
		}); err != nil {
			return fmt.Errorf("compliance: write CSV row: %w", err)
		}
	}

	return nil
}

// ListFrameworks returns supported compliance frameworks.
func (rg *ReportGenerator) ListFrameworks() []ComplianceFramework {
	var result []ComplianceFramework
	for k := range rg.mappings {
		result = append(result, k)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func (rg *ReportGenerator) collectEvidence(entries []domain.AuditEntry, mappings []ControlMapping) []EvidenceItem {
	actionToControl := make(map[string]string)
	for _, m := range mappings {
		for _, a := range m.Actions {
			actionToControl[a] = m.ControlID
		}
	}

	var evidence []EvidenceItem
	for _, e := range entries {
		controlID := actionToControl[e.Action]
		if controlID == "" {
			controlID = "general"
		}
		evidence = append(evidence, EvidenceItem{
			ID:        e.ID,
			ControlID: controlID,
			Type:      "audit_log",
			Summary:   fmt.Sprintf("%s by %s on %s:%s", e.Action, e.Actor, e.TargetType, e.TargetID),
			Actor:     e.Actor,
			Timestamp: e.CreatedAt,
			Detail:    e.Detail,
		})
	}

	sort.Slice(evidence, func(i, j int) bool {
		return evidence[i].Timestamp.Before(evidence[j].Timestamp)
	})
	return evidence
}

func (rg *ReportGenerator) evaluateControls(mappings []ControlMapping, evidence []EvidenceItem) []ControlResult {
	evidenceByControl := make(map[string]int)
	for _, e := range evidence {
		evidenceByControl[e.ControlID]++
	}

	results := make([]ControlResult, len(mappings))
	for i, m := range mappings {
		count := evidenceByControl[m.ControlID]
		status := "passed"
		var findings []string

		if count == 0 {
			status = "failed"
			findings = append(findings, "no audit evidence found for this control")
		}

		results[i] = ControlResult{
			ControlID:     m.ControlID,
			ControlName:   m.ControlName,
			Status:        status,
			EvidenceCount: count,
			Findings:      findings,
		}
	}

	return results
}

func soc2Mappings() []ControlMapping {
	return []ControlMapping{
		{
			ControlID:   "CC6.1",
			ControlName: "Logical Access Controls",
			Framework:   FrameworkSOC2,
			Description: "Logical access security over infrastructure and applications",
			Actions:     []string{"policy.created", "policy.updated", "policy.deleted"},
		},
		{
			ControlID:   "CC7.2",
			ControlName: "System Operations Monitoring",
			Framework:   FrameworkSOC2,
			Description: "Monitoring of system operations for anomalies",
			Actions:     []string{"remediation.created", "remediation.executed"},
		},
		{
			ControlID:   "CC7.3",
			ControlName: "Change Management",
			Framework:   FrameworkSOC2,
			Description: "Evaluation and approval of changes",
			Actions:     []string{"remediation.approved", "remediation.rejected"},
		},
		{
			ControlID:   "CC8.1",
			ControlName: "Incident Response",
			Framework:   FrameworkSOC2,
			Description: "Incident identification, response, and resolution",
			Actions:     []string{"remediation.created", "remediation.approved", "remediation.executed"},
		},
	}
}

func iso27001Mappings() []ControlMapping {
	return []ControlMapping{
		{
			ControlID:   "A.12.1",
			ControlName: "Operational Procedures",
			Framework:   FrameworkISO27001,
			Description: "Documented operating procedures for information processing",
			Actions:     []string{"policy.created", "policy.updated"},
		},
		{
			ControlID:   "A.12.4",
			ControlName: "Logging and Monitoring",
			Framework:   FrameworkISO27001,
			Description: "Event logging and administrator activities",
			Actions:     []string{"remediation.created", "remediation.approved", "remediation.rejected", "remediation.executed"},
		},
		{
			ControlID:   "A.16.1",
			ControlName: "Incident Management",
			Framework:   FrameworkISO27001,
			Description: "Management of information security incidents",
			Actions:     []string{"remediation.created", "remediation.executed"},
		},
		{
			ControlID:   "A.18.2",
			ControlName: "Information Security Reviews",
			Framework:   FrameworkISO27001,
			Description: "Independent review of information security",
			Actions:     []string{"policy.created", "policy.updated", "policy.deleted"},
		},
	}
}
