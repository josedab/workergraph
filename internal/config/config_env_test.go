// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package config

import (
	"testing"
)

func TestApplyEnvOverridesAdapterVars(t *testing.T) {
	cfg := Default()

	// Celery adapter vars
	t.Setenv("WG_ADAPTERS_CELERY_BROKER_URL", "redis://celery-host:6379/2")
	t.Setenv("WG_ADAPTERS_CELERY_RESULT_BACKEND", "redis://celery-host:6379/3")
	t.Setenv("WG_ADAPTERS_CELERY_ENABLED", "true")
	t.Setenv("WG_ADAPTERS_CELERY_POLL_INTERVAL", "30s")
	t.Setenv("WG_ADAPTERS_CELERY_WORKSPACE_ID", "celery-ws")

	// Kubernetes adapter vars
	t.Setenv("WG_ADAPTERS_KUBERNETES_ENABLED", "true")
	t.Setenv("WG_ADAPTERS_KUBERNETES_API_SERVER", "https://k8s.example.com")
	t.Setenv("WG_ADAPTERS_KUBERNETES_BEARER_TOKEN", "my-token")
	t.Setenv("WG_ADAPTERS_KUBERNETES_NAMESPACE", "production")
	t.Setenv("WG_ADAPTERS_KUBERNETES_POLL_INTERVAL", "60s")
	t.Setenv("WG_ADAPTERS_KUBERNETES_WORKSPACE_ID", "k8s-ws")
	t.Setenv("WG_ADAPTERS_KUBERNETES_INSECURE", "true")

	// Temporal adapter vars
	t.Setenv("WG_ADAPTERS_TEMPORAL_ENABLED", "true")
	t.Setenv("WG_ADAPTERS_TEMPORAL_HOST_PORT", "temporal.example.com:7233")
	t.Setenv("WG_ADAPTERS_TEMPORAL_NAMESPACE", "default")
	t.Setenv("WG_ADAPTERS_TEMPORAL_POLL_INTERVAL", "45s")
	t.Setenv("WG_ADAPTERS_TEMPORAL_WORKSPACE_ID", "temporal-ws")
	t.Setenv("WG_ADAPTERS_TEMPORAL_DEMO_MODE", "true")
	t.Setenv("WG_ADAPTERS_TEMPORAL_API_URL", "https://temporal.api.example.com")

	// SQS adapter vars
	t.Setenv("WG_ADAPTERS_SQS_ENABLED", "true")
	t.Setenv("WG_ADAPTERS_SQS_REGION", "eu-west-1")
	t.Setenv("WG_ADAPTERS_SQS_QUEUE_URLS", "https://sqs.eu-west-1.amazonaws.com/123/q1,https://sqs.eu-west-1.amazonaws.com/123/q2")
	t.Setenv("WG_ADAPTERS_SQS_POLL_INTERVAL", "10s")
	t.Setenv("WG_ADAPTERS_SQS_WORKSPACE_ID", "sqs-ws")
	t.Setenv("WG_ADAPTERS_SQS_DEMO_MODE", "true")
	t.Setenv("WG_ADAPTERS_SQS_ENDPOINT", "http://localhost:4566")

	// Kafka adapter vars
	t.Setenv("WG_ADAPTERS_KAFKA_ENABLED", "true")
	t.Setenv("WG_ADAPTERS_KAFKA_BROKERS", "broker1:9092,broker2:9092")
	t.Setenv("WG_ADAPTERS_KAFKA_GROUP_ID", "wg-consumer")
	t.Setenv("WG_ADAPTERS_KAFKA_TOPICS", "events,logs")
	t.Setenv("WG_ADAPTERS_KAFKA_POLL_INTERVAL", "5s")
	t.Setenv("WG_ADAPTERS_KAFKA_WORKSPACE_ID", "kafka-ws")
	t.Setenv("WG_ADAPTERS_KAFKA_DEMO_MODE", "true")
	t.Setenv("WG_ADAPTERS_KAFKA_ADMIN_URL", "http://kafka-admin:8083")

	// OTel vars
	t.Setenv("WG_OTEL_ENABLED", "true")
	t.Setenv("WG_OTEL_ENDPOINT", "otel-collector:4317")
	t.Setenv("WG_OTEL_SERVICE_NAME", "test-service")

	// BullMQ adapter vars
	t.Setenv("WG_ADAPTERS_BULLMQ_ENABLED", "true")
	t.Setenv("WG_ADAPTERS_BULLMQ_REDIS_ADDR", "bullmq-redis:6379")
	t.Setenv("WG_ADAPTERS_BULLMQ_QUEUE_PREFIX", "bull-custom")
	t.Setenv("WG_ADAPTERS_BULLMQ_POLL_INTERVAL", "15s")
	t.Setenv("WG_ADAPTERS_BULLMQ_WORKSPACE_ID", "bullmq-ws")

	// Sidekiq additional vars
	t.Setenv("WG_ADAPTERS_SIDEKIQ_REDIS_ADDR", "sidekiq-redis:6379")
	t.Setenv("WG_ADAPTERS_SIDEKIQ_NAMESPACE", "myapp")
	t.Setenv("WG_ADAPTERS_SIDEKIQ_POLL_INTERVAL", "10s")
	t.Setenv("WG_ADAPTERS_SIDEKIQ_WORKSPACE_ID", "sidekiq-ws")

	applyEnvOverrides(cfg)

	// Celery checks
	if cfg.Adapters.Celery.BrokerURL != "redis://celery-host:6379/2" {
		t.Errorf("Celery.BrokerURL = %q", cfg.Adapters.Celery.BrokerURL)
	}
	if cfg.Adapters.Celery.ResultBackend != "redis://celery-host:6379/3" {
		t.Errorf("Celery.ResultBackend = %q", cfg.Adapters.Celery.ResultBackend)
	}
	if !cfg.Adapters.Celery.Enabled {
		t.Error("Celery.Enabled should be true")
	}
	if cfg.Adapters.Celery.WorkspaceID != "celery-ws" {
		t.Errorf("Celery.WorkspaceID = %q", cfg.Adapters.Celery.WorkspaceID)
	}

	// Kubernetes checks
	if !cfg.Adapters.Kubernetes.Enabled {
		t.Error("Kubernetes.Enabled should be true")
	}
	if cfg.Adapters.Kubernetes.APIServer != "https://k8s.example.com" {
		t.Errorf("Kubernetes.APIServer = %q", cfg.Adapters.Kubernetes.APIServer)
	}
	if cfg.Adapters.Kubernetes.BearerToken != "my-token" {
		t.Errorf("Kubernetes.BearerToken = %q", cfg.Adapters.Kubernetes.BearerToken)
	}
	if cfg.Adapters.Kubernetes.Namespace != "production" {
		t.Errorf("Kubernetes.Namespace = %q", cfg.Adapters.Kubernetes.Namespace)
	}
	if !cfg.Adapters.Kubernetes.Insecure {
		t.Error("Kubernetes.Insecure should be true")
	}

	// Temporal checks
	if !cfg.Adapters.Temporal.Enabled {
		t.Error("Temporal.Enabled should be true")
	}
	if cfg.Adapters.Temporal.HostPort != "temporal.example.com:7233" {
		t.Errorf("Temporal.HostPort = %q", cfg.Adapters.Temporal.HostPort)
	}
	if cfg.Adapters.Temporal.APIURL != "https://temporal.api.example.com" {
		t.Errorf("Temporal.APIURL = %q", cfg.Adapters.Temporal.APIURL)
	}
	if !cfg.Adapters.Temporal.DemoMode {
		t.Error("Temporal.DemoMode should be true")
	}

	// SQS checks
	if !cfg.Adapters.SQS.Enabled {
		t.Error("SQS.Enabled should be true")
	}
	if cfg.Adapters.SQS.Region != "eu-west-1" {
		t.Errorf("SQS.Region = %q", cfg.Adapters.SQS.Region)
	}
	if len(cfg.Adapters.SQS.QueueURLs) != 2 {
		t.Errorf("SQS.QueueURLs = %v, want 2 items", cfg.Adapters.SQS.QueueURLs)
	}
	if cfg.Adapters.SQS.Endpoint != "http://localhost:4566" {
		t.Errorf("SQS.Endpoint = %q", cfg.Adapters.SQS.Endpoint)
	}
	if !cfg.Adapters.SQS.DemoMode {
		t.Error("SQS.DemoMode should be true")
	}

	// Kafka checks
	if !cfg.Adapters.Kafka.Enabled {
		t.Error("Kafka.Enabled should be true")
	}
	if len(cfg.Adapters.Kafka.Brokers) != 2 || cfg.Adapters.Kafka.Brokers[0] != "broker1:9092" {
		t.Errorf("Kafka.Brokers = %v", cfg.Adapters.Kafka.Brokers)
	}
	if cfg.Adapters.Kafka.GroupID != "wg-consumer" {
		t.Errorf("Kafka.GroupID = %q", cfg.Adapters.Kafka.GroupID)
	}
	if len(cfg.Adapters.Kafka.Topics) != 2 {
		t.Errorf("Kafka.Topics = %v", cfg.Adapters.Kafka.Topics)
	}
	if cfg.Adapters.Kafka.AdminURL != "http://kafka-admin:8083" {
		t.Errorf("Kafka.AdminURL = %q", cfg.Adapters.Kafka.AdminURL)
	}

	// OTel checks
	if !cfg.OpenTelemetry.Enabled {
		t.Error("OpenTelemetry.Enabled should be true")
	}
	if cfg.OpenTelemetry.Endpoint != "otel-collector:4317" {
		t.Errorf("OpenTelemetry.Endpoint = %q", cfg.OpenTelemetry.Endpoint)
	}
	if cfg.OpenTelemetry.ServiceName != "test-service" {
		t.Errorf("OpenTelemetry.ServiceName = %q", cfg.OpenTelemetry.ServiceName)
	}

	// BullMQ checks
	if !cfg.Adapters.BullMQ.Enabled {
		t.Error("BullMQ.Enabled should be true")
	}
	if cfg.Adapters.BullMQ.RedisAddr != "bullmq-redis:6379" {
		t.Errorf("BullMQ.RedisAddr = %q", cfg.Adapters.BullMQ.RedisAddr)
	}
	if cfg.Adapters.BullMQ.QueuePrefix != "bull-custom" {
		t.Errorf("BullMQ.QueuePrefix = %q", cfg.Adapters.BullMQ.QueuePrefix)
	}

	// Sidekiq additional checks
	if cfg.Adapters.Sidekiq.RedisAddr != "sidekiq-redis:6379" {
		t.Errorf("Sidekiq.RedisAddr = %q", cfg.Adapters.Sidekiq.RedisAddr)
	}
	if cfg.Adapters.Sidekiq.Namespace != "myapp" {
		t.Errorf("Sidekiq.Namespace = %q", cfg.Adapters.Sidekiq.Namespace)
	}
}

func TestApplyEnvOverridesRateLimit(t *testing.T) {
	t.Run("valid integer", func(t *testing.T) {
		cfg := Default()
		t.Setenv("WG_RATE_LIMIT", "100")
		applyEnvOverrides(cfg)
		if cfg.Server.RateLimit != 100 {
			t.Errorf("RateLimit = %d, want 100", cfg.Server.RateLimit)
		}
	})

	t.Run("invalid integer ignored", func(t *testing.T) {
		cfg := Default()
		original := cfg.Server.RateLimit
		t.Setenv("WG_RATE_LIMIT", "abc")
		applyEnvOverrides(cfg)
		if cfg.Server.RateLimit != original {
			t.Errorf("RateLimit changed to %d on invalid input", cfg.Server.RateLimit)
		}
	})

	t.Run("negative clamped to zero", func(t *testing.T) {
		cfg := Default()
		t.Setenv("WG_RATE_LIMIT", "-5")
		applyEnvOverrides(cfg)
		if cfg.Server.RateLimit != 0 {
			t.Errorf("RateLimit = %d, want 0 for negative", cfg.Server.RateLimit)
		}
	})
}

func TestApplyEnvOverridesOTelBoolParsing(t *testing.T) {
	cfg := Default()
	t.Setenv("WG_OTEL_ENABLED", "TRUE")
	applyEnvOverrides(cfg)
	if !cfg.OpenTelemetry.Enabled {
		t.Error("expected case-insensitive true parsing")
	}

	cfg2 := Default()
	t.Setenv("WG_OTEL_ENABLED", "false")
	applyEnvOverrides(cfg2)
	if cfg2.OpenTelemetry.Enabled {
		t.Error("expected false")
	}
}

func TestApplyEnvOverridesCORSWithSpaces(t *testing.T) {
	cfg := Default()
	t.Setenv("WG_SERVER_CORS_ORIGINS", "http://a.com, http://b.com , http://c.com")
	applyEnvOverrides(cfg)
	if len(cfg.Server.CORSOrigins) != 3 {
		t.Errorf("expected 3 origins, got %d: %v", len(cfg.Server.CORSOrigins), cfg.Server.CORSOrigins)
	}
	// Note: the implementation uses strings.Split without TrimSpace,
	// so origins may include leading spaces - this documents actual behavior
}

func TestApplyEnvOverridesEmptyString(t *testing.T) {
	cfg := Default()
	original := cfg.Adapters.Celery.BrokerURL
	t.Setenv("WG_ADAPTERS_CELERY_BROKER_URL", "")
	applyEnvOverrides(cfg)
	// Empty string should not override
	if cfg.Adapters.Celery.BrokerURL != original {
		t.Errorf("empty env var should not override, got %q", cfg.Adapters.Celery.BrokerURL)
	}
}

func TestApplyEnvOverridesAPIKey(t *testing.T) {
	cfg := Default()
	t.Setenv("WG_API_KEY", "secret-key-123")
	applyEnvOverrides(cfg)
	if cfg.Server.APIKey != "secret-key-123" {
		t.Errorf("APIKey = %q, want %q", cfg.Server.APIKey, "secret-key-123")
	}
}

func TestApplyEnvOverridesLogFormat(t *testing.T) {
	cfg := Default()
	t.Setenv("WG_LOG_FORMAT", "json")
	applyEnvOverrides(cfg)
	if cfg.Log.Format != "json" {
		t.Errorf("Log.Format = %q, want %q", cfg.Log.Format, "json")
	}
}
