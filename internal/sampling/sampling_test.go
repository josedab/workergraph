// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package sampling

import (
	"testing"
)

func TestEngine_Configure(t *testing.T) {
	engine := NewEngine()
	engine.Configure(QueueSamplingConfig{QueueID: "q1", SampleRate: 1.0, ReservoirSize: 10})

	// With 100% sample rate, all samples should be captured
	for i := 0; i < 5; i++ {
		engine.Sample("q1", "job-"+string(rune('0'+i)), "order", map[string]interface{}{
			"order_id": 100 + i,
			"amount":   99.99,
		})
	}

	samples := engine.GetSamples("q1")
	if len(samples) != 5 {
		t.Fatalf("expected 5 samples, got %d", len(samples))
	}
}

func TestEngine_ReservoirSampling(t *testing.T) {
	engine := NewEngine()
	engine.Configure(QueueSamplingConfig{QueueID: "q1", SampleRate: 1.0, ReservoirSize: 5})

	for i := 0; i < 20; i++ {
		engine.Sample("q1", "job", "order", map[string]interface{}{"i": i})
	}

	samples := engine.GetSamples("q1")
	if len(samples) > 5 {
		t.Fatalf("reservoir should cap at 5, got %d", len(samples))
	}
}

func TestEngine_SizeDistribution(t *testing.T) {
	engine := NewEngine()
	engine.Configure(QueueSamplingConfig{QueueID: "q1", SampleRate: 1.0})

	for i := 0; i < 10; i++ {
		engine.Sample("q1", "job", "order", map[string]interface{}{
			"order_id": i,
			"data":     "some payload data",
		})
	}

	dist := engine.GetSizeDistribution("q1")
	if dist.TotalCount != 10 {
		t.Fatalf("expected 10 samples, got %d", dist.TotalCount)
	}
	if dist.Min <= 0 || dist.Max <= 0 || dist.Avg <= 0 {
		t.Fatal("expected positive size stats")
	}
	if dist.P50 <= 0 || dist.P95 <= 0 {
		t.Fatal("expected positive percentiles")
	}
}

func TestEngine_SchemaTracking(t *testing.T) {
	engine := NewEngine()
	engine.Configure(QueueSamplingConfig{QueueID: "q1", SampleRate: 1.0})

	// Schema v1
	engine.Sample("q1", "j1", "order", map[string]interface{}{"order_id": 1, "amount": 10})
	engine.Sample("q1", "j2", "order", map[string]interface{}{"order_id": 2, "amount": 20})

	// Schema v2 with new field
	engine.Sample("q1", "j3", "order", map[string]interface{}{"order_id": 3, "amount": 30, "currency": "USD"})

	schemas := engine.GetSchemas("q1")
	if len(schemas) != 2 {
		t.Fatalf("expected 2 schema versions, got %d", len(schemas))
	}
}

func TestPIIRedactor_FieldRedaction(t *testing.T) {
	redactor := NewPIIRedactor()

	payload := map[string]interface{}{
		"order_id": 123,
		"email":    "user@example.com",
		"password": "secret123",
		"phone":    "+1-555-0100",
		"amount":   99.99,
	}

	redacted := redactor.Redact(payload)

	if redacted["order_id"] != 123 {
		t.Fatal("order_id should not be redacted")
	}
	if redacted["email"] != "[REDACTED]" {
		t.Fatal("email should be redacted")
	}
	if redacted["password"] != "[REDACTED]" {
		t.Fatal("password should be redacted")
	}
	if redacted["phone"] != "[REDACTED]" {
		t.Fatal("phone should be redacted")
	}
	if redacted["amount"] != 99.99 {
		t.Fatal("amount should not be redacted")
	}
}

func TestPIIRedactor_ValueRedaction(t *testing.T) {
	redactor := NewPIIRedactor()

	payload := map[string]interface{}{
		"description": "Contact user@test.com for details",
		"reference":   "SSN: 123-45-6789",
		"note":        "Safe value here",
	}

	redacted := redactor.Redact(payload)

	if redacted["description"] != "[REDACTED]" {
		t.Fatal("email in value should be redacted")
	}
	if redacted["reference"] != "[REDACTED]" {
		t.Fatal("SSN in value should be redacted")
	}
	if redacted["note"] != "Safe value here" {
		t.Fatal("safe value should not be redacted")
	}
}

func TestPIIRedactor_NestedRedaction(t *testing.T) {
	redactor := NewPIIRedactor()

	payload := map[string]interface{}{
		"user": map[string]interface{}{
			"name":  "John Doe",
			"email": "john@example.com",
		},
		"order_id": 123,
	}

	redacted := redactor.Redact(payload)
	nested, ok := redacted["user"].(map[string]interface{})
	if !ok {
		t.Fatal("nested map should be preserved")
	}
	if nested["email"] != "[REDACTED]" {
		t.Fatal("nested email should be redacted")
	}
	if nested["name"] != "[REDACTED]" {
		t.Fatal("nested name should be redacted (field pattern match)")
	}
}

func TestPIIRedactor_NilPayload(t *testing.T) {
	redactor := NewPIIRedactor()
	result := redactor.Redact(nil)
	if result != nil {
		t.Fatal("nil input should return nil")
	}
}

func TestEmptySizeDistribution(t *testing.T) {
	engine := NewEngine()
	dist := engine.GetSizeDistribution("nonexistent")
	if dist.TotalCount != 0 {
		t.Fatal("empty queue should have 0 samples")
	}
}
