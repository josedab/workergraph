// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// SIEMExporter exports audit entries to external SIEM systems.
type SIEMExporter struct {
	mu         sync.Mutex
	cfg        SIEMConfig
	httpClient *http.Client
	buffer     []domain.AuditEntry
	stats      ExportStats
}

// SIEMConfig configures the SIEM export pipeline.
type SIEMConfig struct {
	Provider    SIEMProvider  `json:"provider" yaml:"provider"`
	Endpoint    string        `json:"endpoint" yaml:"endpoint"`
	Token       string        `json:"token" yaml:"token"`
	Index       string        `json:"index" yaml:"index"`
	Source      string        `json:"source" yaml:"source"`
	SourceType  string        `json:"source_type" yaml:"source_type"`
	BatchSize   int           `json:"batch_size" yaml:"batch_size"`
	FlushInterval time.Duration `json:"flush_interval" yaml:"flush_interval"`
	Enabled     bool          `json:"enabled" yaml:"enabled"`
}

// SIEMProvider identifies the target SIEM system.
type SIEMProvider string

const (
	SIEMSplunkHEC   SIEMProvider = "splunk_hec"
	SIEMElastic     SIEMProvider = "elastic"
	SIEMGenericHTTP SIEMProvider = "generic_http"
)

// ExportStats tracks SIEM export statistics.
type ExportStats struct {
	TotalExported int64     `json:"total_exported"`
	TotalErrors   int64     `json:"total_errors"`
	LastExportAt  time.Time `json:"last_export_at,omitempty"`
	LastErrorAt   time.Time `json:"last_error_at,omitempty"`
	LastError     string    `json:"last_error,omitempty"`
}

// NewSIEMExporter creates a SIEM exporter with the given configuration.
func NewSIEMExporter(cfg SIEMConfig) *SIEMExporter {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 100
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = 30 * time.Second
	}
	if cfg.Source == "" {
		cfg.Source = "workergraph"
	}
	if cfg.SourceType == "" {
		cfg.SourceType = "workergraph:audit"
	}
	return &SIEMExporter{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		buffer:     make([]domain.AuditEntry, 0, cfg.BatchSize),
	}
}

// Export adds audit entries to the export buffer.
func (se *SIEMExporter) Export(entries []domain.AuditEntry) {
	if !se.cfg.Enabled || len(entries) == 0 {
		return
	}
	se.mu.Lock()
	defer se.mu.Unlock()
	se.buffer = append(se.buffer, entries...)
}

// Flush sends all buffered entries to the SIEM endpoint.
func (se *SIEMExporter) Flush(ctx context.Context) error {
	se.mu.Lock()
	if len(se.buffer) == 0 {
		se.mu.Unlock()
		return nil
	}
	entries := make([]domain.AuditEntry, len(se.buffer))
	copy(entries, se.buffer)
	se.buffer = se.buffer[:0]
	se.mu.Unlock()

	var err error
	switch se.cfg.Provider {
	case SIEMSplunkHEC:
		err = se.flushToSplunk(ctx, entries)
	case SIEMElastic:
		err = se.flushToElastic(ctx, entries)
	case SIEMGenericHTTP:
		err = se.flushToGenericHTTP(ctx, entries)
	default:
		err = fmt.Errorf("siem: unknown provider %q", se.cfg.Provider)
	}

	se.mu.Lock()
	if err != nil {
		se.stats.TotalErrors++
		se.stats.LastErrorAt = time.Now().UTC()
		se.stats.LastError = err.Error()
	} else {
		se.stats.TotalExported += int64(len(entries))
		se.stats.LastExportAt = time.Now().UTC()
	}
	se.mu.Unlock()

	return err
}

// Run starts the periodic flush loop.
func (se *SIEMExporter) Run(ctx context.Context) {
	ticker := time.NewTicker(se.cfg.FlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			if err := se.Flush(context.Background()); err != nil {
				slog.Error("siem: final flush failed", "error", err)
			}
			return
		case <-ticker.C:
			if err := se.Flush(ctx); err != nil {
				slog.Error("siem: flush failed", "error", err)
			}
		}
	}
}

// Stats returns export statistics.
func (se *SIEMExporter) Stats() ExportStats {
	se.mu.Lock()
	defer se.mu.Unlock()
	return se.stats
}

func (se *SIEMExporter) flushToSplunk(ctx context.Context, entries []domain.AuditEntry) error {
	// Splunk HEC format: each event is a JSON object with event field
	var buf bytes.Buffer
	for _, entry := range entries {
		event := map[string]interface{}{
			"time":       entry.CreatedAt.Unix(),
			"source":     se.cfg.Source,
			"sourcetype": se.cfg.SourceType,
			"index":      se.cfg.Index,
			"event": map[string]interface{}{
				"id":           entry.ID,
				"workspace_id": entry.WorkspaceID,
				"action":       entry.Action,
				"actor":        entry.Actor,
				"target_type":  entry.TargetType,
				"target_id":    entry.TargetID,
				"detail":       entry.Detail,
				"timestamp":    entry.CreatedAt.Format(time.RFC3339),
			},
		}
		data, err := json.Marshal(event)
		if err != nil {
			continue
		}
		buf.Write(data)
		buf.WriteByte('\n')
	}

	return se.doPost(ctx, buf.Bytes(), "Splunk "+se.cfg.Token)
}

func (se *SIEMExporter) flushToElastic(ctx context.Context, entries []domain.AuditEntry) error {
	// Elasticsearch bulk format: action-metadata + source pairs
	var buf bytes.Buffer
	index := se.cfg.Index
	if index == "" {
		index = "workergraph-audit"
	}
	for _, entry := range entries {
		meta := fmt.Sprintf(`{"index":{"_index":"%s"}}`, index)
		buf.WriteString(meta)
		buf.WriteByte('\n')

		doc := map[string]interface{}{
			"@timestamp":   entry.CreatedAt.Format(time.RFC3339),
			"id":           entry.ID,
			"workspace_id": entry.WorkspaceID,
			"action":       entry.Action,
			"actor":        entry.Actor,
			"target_type":  entry.TargetType,
			"target_id":    entry.TargetID,
			"detail":       entry.Detail,
		}
		data, err := json.Marshal(doc)
		if err != nil {
			continue
		}
		buf.Write(data)
		buf.WriteByte('\n')
	}

	return se.doPost(ctx, buf.Bytes(), "Bearer "+se.cfg.Token)
}

func (se *SIEMExporter) flushToGenericHTTP(ctx context.Context, entries []domain.AuditEntry) error {
	payload := map[string]interface{}{
		"source":      se.cfg.Source,
		"entries":     entries,
		"exported_at": time.Now().UTC(),
		"count":       len(entries),
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("siem: marshal: %w", err)
	}
	return se.doPost(ctx, data, "Bearer "+se.cfg.Token)
}

func (se *SIEMExporter) doPost(ctx context.Context, body []byte, authHeader string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, se.cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("siem: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}

	resp, err := se.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("siem: POST to %s: %w", se.cfg.Endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("siem: endpoint returned %d", resp.StatusCode)
	}

	slog.Debug("siem: batch exported", "entries", len(body), "status", resp.StatusCode)
	return nil
}

// EvidenceCollector gathers compliance evidence from audit entries and system state.
type EvidenceCollector struct {
	auditStore store.AuditStore
	framework  ComplianceFramework
}

// Evidence represents a single piece of compliance evidence.
type Evidence struct {
	ControlID   string    `json:"control_id"`
	Description string    `json:"description"`
	Source      string    `json:"source"`
	Timestamp   time.Time `json:"timestamp"`
	Status      string    `json:"status"` // "pass", "fail", "na"
	Details     string    `json:"details"`
}

// NewEvidenceCollector creates an evidence collector.
func NewEvidenceCollector(auditStore store.AuditStore, framework ComplianceFramework) *EvidenceCollector {
	return &EvidenceCollector{
		auditStore: auditStore,
		framework:  framework,
	}
}

// CollectEvidence gathers evidence for all controls in the framework.
func (ec *EvidenceCollector) CollectEvidence(ctx context.Context) ([]Evidence, error) {
	entries, err := ec.auditStore.ListAuditEntries(ctx)
	if err != nil {
		return nil, fmt.Errorf("evidence: list audit entries: %w", err)
	}

	var evidence []Evidence
	now := time.Now().UTC()

	controlMappings := ec.getControlChecks()
	for controlID, check := range controlMappings {
		ev := Evidence{
			ControlID:   controlID,
			Description: check.description,
			Source:      "audit_log",
			Timestamp:   now,
		}

		matched := 0
		for _, entry := range entries {
			if check.matcher(entry) {
				matched++
			}
		}

		if matched > 0 {
			ev.Status = "pass"
			ev.Details = fmt.Sprintf("Found %d matching audit entries", matched)
		} else {
			ev.Status = check.defaultStatus
			ev.Details = "No matching audit entries found"
		}

		evidence = append(evidence, ev)
	}

	return evidence, nil
}

type controlCheck struct {
	description   string
	matcher       func(domain.AuditEntry) bool
	defaultStatus string
}

func (ec *EvidenceCollector) getControlChecks() map[string]controlCheck {
	checks := make(map[string]controlCheck)

	switch ec.framework {
	case FrameworkSOC2:
		checks["CC6.1"] = controlCheck{
			description:   "Logical and physical access controls",
			matcher:       func(e domain.AuditEntry) bool { return e.Action == "policy.created" || e.Action == "policy.updated" },
			defaultStatus: "fail",
		}
		checks["CC7.2"] = controlCheck{
			description:   "System monitoring and anomaly detection",
			matcher:       func(e domain.AuditEntry) bool { return e.TargetType == "incident" },
			defaultStatus: "fail",
		}
		checks["CC8.1"] = controlCheck{
			description:   "Change management",
			matcher:       func(e domain.AuditEntry) bool { return e.Action == "remediation.created" || e.Action == "remediation.approved" },
			defaultStatus: "fail",
		}
	case FrameworkHIPAA:
		checks["164.312(b)"] = controlCheck{
			description:   "Audit controls",
			matcher:       func(e domain.AuditEntry) bool { return true }, // any audit entry
			defaultStatus: "fail",
		}
		checks["164.312(a)(1)"] = controlCheck{
			description:   "Access control",
			matcher:       func(e domain.AuditEntry) bool { return e.Action == "policy.created" },
			defaultStatus: "fail",
		}
	case FrameworkPCI:
		checks["10.2"] = controlCheck{
			description:   "Audit trail implementation",
			matcher:       func(e domain.AuditEntry) bool { return true },
			defaultStatus: "fail",
		}
		checks["10.5"] = controlCheck{
			description:   "Secure audit trails",
			matcher:       func(e domain.AuditEntry) bool { return e.TargetType == "audit" },
			defaultStatus: "na",
		}
	}

	return checks
}
