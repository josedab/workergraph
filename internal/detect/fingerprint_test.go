// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"fmt"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestFingerprintLibrary_RecordAndMatch(t *testing.T) {
	lib := NewFingerprintLibrary(0.7)

	// Record a fingerprint with a playbook
	inc := domain.Incident{
		ID:       "inc-1",
		IncType:  domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV2,
		QueueIDs: []string{"q-1", "q-2"},
		Fingerprint: "fp123",
	}
	shape := []float64{1.0, 2.0, 5.0, 10.0, 15.0}
	fpID := lib.Record(inc, shape, "pb-1", "Scale Up Workers")

	if fpID == "" {
		t.Fatal("expected fingerprint ID")
	}

	// Try to match a similar incident
	similar := domain.Incident{
		ID:       "inc-2",
		IncType:  domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV2,
		QueueIDs: []string{"q-1", "q-2"},
	}
	similarShape := []float64{1.2, 2.1, 4.8, 9.5, 14.0}

	suggestions := lib.Match(similar, similarShape)
	if len(suggestions) == 0 {
		t.Fatal("expected at least one suggestion")
	}
	if suggestions[0].PlaybookID != "pb-1" {
		t.Fatalf("expected playbook pb-1, got %s", suggestions[0].PlaybookID)
	}
	if suggestions[0].Confidence < 0.7 {
		t.Fatalf("expected confidence >= 0.7, got %.2f", suggestions[0].Confidence)
	}
}

func TestFingerprintLibrary_NoMatchDifferentType(t *testing.T) {
	lib := NewFingerprintLibrary(0.7)

	inc := domain.Incident{
		IncType:     domain.IncidentTypeBacklogGrowth,
		Severity:    domain.IncidentSeveritySEV1,
		QueueIDs:    []string{"q-1"},
		Fingerprint: "fp456",
	}
	lib.Record(inc, []float64{1, 2, 3}, "pb-2", "Restart Workers")

	// Different type should have lower confidence
	different := domain.Incident{
		IncType:  domain.IncidentTypeHeartbeatGap,
		Severity: domain.IncidentSeveritySEV5,
		QueueIDs: []string{"q-99"},
	}
	suggestions := lib.Match(different, []float64{100, 200, 300})
	if len(suggestions) > 0 {
		t.Fatalf("expected no suggestions for different incident type, got %d", len(suggestions))
	}
}

func TestFingerprintLibrary_RecordFailure(t *testing.T) {
	lib := NewFingerprintLibrary(0.7)

	inc := domain.Incident{
		IncType:     domain.IncidentTypeRetryStorm,
		Severity:    domain.IncidentSeveritySEV3,
		QueueIDs:    []string{"q-1"},
		Fingerprint: "fp789",
	}
	fpID := lib.Record(inc, []float64{1, 2, 3}, "pb-3", "Throttle Queue")

	// Record failures to reduce confidence
	for i := 0; i < 5; i++ {
		lib.RecordFailure(fpID)
	}

	fp, ok := lib.GetFingerprint(fpID)
	if !ok {
		t.Fatal("fingerprint not found")
	}
	if fp.FailureCount != 5 {
		t.Fatalf("expected 5 failures, got %d", fp.FailureCount)
	}
}

func TestFingerprintLibrary_ListFingerprints(t *testing.T) {
	lib := NewFingerprintLibrary(0.7)

	for i := 0; i < 3; i++ {
		inc := domain.Incident{
			IncType:     domain.IncidentTypeBacklogGrowth,
			Severity:    domain.IncidentSeveritySEV3,
			QueueIDs:    []string{"q-1"},
			Fingerprint: fmt.Sprintf("fp%d", i),
		}
		lib.Record(inc, nil, "", "")
	}

	list := lib.ListFingerprints()
	if len(list) != 3 {
		t.Fatalf("expected 3 fingerprints, got %d", len(list))
	}
}

func TestCosineSimilarity(t *testing.T) {
	// Identical vectors
	a := []float64{1, 2, 3}
	b := []float64{1, 2, 3}
	cs := cosineSimilarity(a, b)
	if cs < 0.99 {
		t.Fatalf("expected ~1.0 for identical vectors, got %f", cs)
	}

	// Orthogonal vectors
	c := []float64{1, 0}
	d := []float64{0, 1}
	cs = cosineSimilarity(c, d)
	if cs > 0.01 {
		t.Fatalf("expected ~0 for orthogonal vectors, got %f", cs)
	}

	// Empty vectors
	cs = cosineSimilarity(nil, nil)
	if cs != 0 {
		t.Fatalf("expected 0 for empty vectors, got %f", cs)
	}
}

func TestQueueOverlap(t *testing.T) {
	a := []string{"q-1", "q-2", "q-3"}
	b := []string{"q-2", "q-3", "q-4"}
	overlap := queueOverlap(a, b)
	// intersection=2, union=4
	expected := 0.5
	if overlap != expected {
		t.Fatalf("expected overlap %.2f, got %.2f", expected, overlap)
	}
}
