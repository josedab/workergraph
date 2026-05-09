// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package config handles loading and validating WorkerGraph configuration from YAML and environment variables.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level configuration for a WorkerGraph server instance.
// It is loaded from workergraph.yaml and then overridden by WG_* environment
// variables via applyEnvOverrides.
type Config struct {
	Server        ServerConfig        `yaml:"server"`
	Database      DatabaseConfig      `yaml:"database"`
	Adapters      AdaptersConfig      `yaml:"adapters"`
	Notifications NotificationsConfig `yaml:"notifications"`
	OpenTelemetry OTelConfig          `yaml:"opentelemetry"`
	Remediation   RemediationConfig   `yaml:"remediation"`
	Log           LogConfig           `yaml:"log"`
}

// RemediationConfig controls the autonomous incident resolution loop, which
// walks active incidents through root-cause analysis, playbook matching,
// human approval (for higher severities), execution, and verification.
//
// It is disabled by default: enabling it lets WorkerGraph take real actions
// against production job systems (or, with dry_run, simulate them), so it
// must be opted into explicitly rather than turned on implicitly. Even when
// enabled, dry_run defaults to true so operators can observe the loop's
// decisions in logs and audit entries before trusting it with real changes.
type RemediationConfig struct {
	Enabled                bool   `yaml:"enabled"`
	DryRun                 bool   `yaml:"dry_run"`
	PollInterval           string `yaml:"poll_interval"`
	VerificationDelay      string `yaml:"verification_delay"`
	MaxRetries             int    `yaml:"max_retries"`
	AutoApproveMaxSeverity string `yaml:"auto_approve_max_severity"` // e.g. "sev4": sev1-3 always require human approval
	MaxAttemptsPerHour     int    `yaml:"max_attempts_per_hour"`     // circuit breaker: per incident type per hour
	TrustThreshold         int    `yaml:"trust_threshold"`           // consecutive successes before auto-promotion eligibility
	EnableLLMFallback      bool   `yaml:"enable_llm_fallback"`
}

// ServerConfig holds HTTP server settings including listen addresses, CORS
// policy, authentication, and rate limiting.
type ServerConfig struct {
	HTTPAddr    string   `yaml:"http_addr"`
	MCPAddr     string   `yaml:"mcp_addr"`
	CORSOrigins []string `yaml:"cors_origins"`
	DevMode     bool     `yaml:"dev_mode"`
	APIKey      string   `yaml:"api_key"`
	RateLimit   int      `yaml:"rate_limit"`
	Auth        AuthConfig `yaml:"auth"`
}

// AuthConfig configures authentication and authorization.
type AuthConfig struct {
	Enabled bool `yaml:"enabled"`
}

// OTelConfig configures OpenTelemetry integration.
type OTelConfig struct {
	Enabled     bool    `yaml:"enabled"`
	Endpoint    string  `yaml:"endpoint"`
	ServiceName string  `yaml:"service_name"`
	SampleRate  float64 `yaml:"sample_rate"`
}

// DatabaseConfig selects the persistence backend and its connection string.
type DatabaseConfig struct {
	Driver string `yaml:"driver"`
	DSN    string `yaml:"dsn"`
}

// AdaptersConfig groups the configuration for all supported job-system adapters.
type AdaptersConfig struct {
	Sidekiq    SidekiqAdapterConfig    `yaml:"sidekiq"`
	Celery     CeleryAdapterConfig     `yaml:"celery"`
	BullMQ     BullMQAdapterConfig     `yaml:"bullmq"`
	Kubernetes KubernetesAdapterConfig `yaml:"kubernetes"`
	Temporal   TemporalAdapterConfig   `yaml:"temporal"`
	SQS        SQSAdapterConfig        `yaml:"sqs"`
	Kafka      KafkaAdapterConfig      `yaml:"kafka"`
}

// LogConfig controls structured logging output level and format.
type LogConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

// Default returns a Config populated with sensible default values.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			HTTPAddr:    ":8080",
			MCPAddr:     ":8080",
			CORSOrigins: []string{"http://localhost:3000"},
		},
		Database: DatabaseConfig{
			Driver: "memory",
			DSN:    "",
		},
		Adapters: AdaptersConfig{
			Sidekiq: SidekiqAdapterConfig{
				Enabled:      true,
				RedisAddr:    "localhost:6379",
				Namespace:    "default",
				PollInterval: "15s",
				WorkspaceID:  "demo-sidekiq",
				DemoMode:     true,
			},
			Celery: CeleryAdapterConfig{
				Enabled:       true,
				BrokerURL:     "redis://localhost:6379/0",
				ResultBackend: "redis://localhost:6379/1",
				PollInterval:  "20s",
				WorkspaceID:   "demo-celery",
			},
			BullMQ: BullMQAdapterConfig{
				Enabled:      true,
				RedisAddr:    "localhost:6379",
				QueuePrefix:  "bull",
				PollInterval: "25s",
				WorkspaceID:  "demo-bullmq",
				DemoMode:     true,
			},
		},
		Remediation: RemediationConfig{
			Enabled:                false,
			DryRun:                 true,
			PollInterval:           "30s",
			VerificationDelay:      "60s",
			MaxRetries:             3,
			AutoApproveMaxSeverity: "sev4",
			MaxAttemptsPerHour:     3,
			TrustThreshold:         5,
			EnableLLMFallback:      true,
		},
		Log: LogConfig{
			Level:  "info",
			Format: "text",
		},
	}
}

// Load reads and parses a YAML configuration file from the given path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cfg := Default()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	if cfg.Server.HTTPAddr == "" {
		cfg.Server.HTTPAddr = Default().Server.HTTPAddr
	}
	if len(cfg.Server.CORSOrigins) == 0 {
		cfg.Server.CORSOrigins = Default().Server.CORSOrigins
	}
	if cfg.Log.Level == "" {
		cfg.Log.Level = Default().Log.Level
	}
	if cfg.Log.Format == "" {
		cfg.Log.Format = Default().Log.Format
	}

	applyEnvOverrides(cfg)

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// applyEnvOverrides overrides config fields with WG_ prefixed environment variables.
func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("WG_SERVER_HTTP_ADDR"); v != "" {
		cfg.Server.HTTPAddr = v
	}
	if v := os.Getenv("WG_SERVER_CORS_ORIGINS"); v != "" {
		cfg.Server.CORSOrigins = strings.Split(v, ",")
	}
	if v := os.Getenv("WG_DEV_MODE"); v != "" {
		cfg.Server.DevMode = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_API_KEY"); v != "" {
		cfg.Server.APIKey = v
	}
	if v := os.Getenv("WG_RATE_LIMIT"); v != "" {
		if n, err := fmt.Sscanf(v, "%d", &cfg.Server.RateLimit); n == 1 && err == nil && cfg.Server.RateLimit < 0 {
			cfg.Server.RateLimit = 0
		}
	}
	if v := os.Getenv("WG_DATABASE_DRIVER"); v != "" {
		cfg.Database.Driver = v
	}
	if v := os.Getenv("WG_DATABASE_DSN"); v != "" {
		cfg.Database.DSN = v
	}
	if v := os.Getenv("WG_LOG_LEVEL"); v != "" {
		cfg.Log.Level = v
	}
	if v := os.Getenv("WG_LOG_FORMAT"); v != "" {
		cfg.Log.Format = v
	}
	if v := os.Getenv("WG_ADAPTERS_SIDEKIQ_ENABLED"); v != "" {
		cfg.Adapters.Sidekiq.Enabled = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_SIDEKIQ_REDIS_ADDR"); v != "" {
		cfg.Adapters.Sidekiq.RedisAddr = v
	}
	if v := os.Getenv("WG_ADAPTERS_SIDEKIQ_NAMESPACE"); v != "" {
		cfg.Adapters.Sidekiq.Namespace = v
	}
	if v := os.Getenv("WG_ADAPTERS_SIDEKIQ_POLL_INTERVAL"); v != "" {
		cfg.Adapters.Sidekiq.PollInterval = v
	}
	if v := os.Getenv("WG_ADAPTERS_SIDEKIQ_WORKSPACE_ID"); v != "" {
		cfg.Adapters.Sidekiq.WorkspaceID = v
	}
	if v := os.Getenv("WG_ADAPTERS_CELERY_ENABLED"); v != "" {
		cfg.Adapters.Celery.Enabled = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_CELERY_BROKER_URL"); v != "" {
		cfg.Adapters.Celery.BrokerURL = v
	}
	if v := os.Getenv("WG_ADAPTERS_CELERY_RESULT_BACKEND"); v != "" {
		cfg.Adapters.Celery.ResultBackend = v
	}
	if v := os.Getenv("WG_ADAPTERS_CELERY_POLL_INTERVAL"); v != "" {
		cfg.Adapters.Celery.PollInterval = v
	}
	if v := os.Getenv("WG_ADAPTERS_CELERY_WORKSPACE_ID"); v != "" {
		cfg.Adapters.Celery.WorkspaceID = v
	}
	if v := os.Getenv("WG_ADAPTERS_BULLMQ_ENABLED"); v != "" {
		cfg.Adapters.BullMQ.Enabled = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_BULLMQ_REDIS_ADDR"); v != "" {
		cfg.Adapters.BullMQ.RedisAddr = v
	}
	if v := os.Getenv("WG_ADAPTERS_BULLMQ_QUEUE_PREFIX"); v != "" {
		cfg.Adapters.BullMQ.QueuePrefix = v
	}
	if v := os.Getenv("WG_ADAPTERS_BULLMQ_POLL_INTERVAL"); v != "" {
		cfg.Adapters.BullMQ.PollInterval = v
	}
	if v := os.Getenv("WG_ADAPTERS_BULLMQ_WORKSPACE_ID"); v != "" {
		cfg.Adapters.BullMQ.WorkspaceID = v
	}
	// Remediation (resolution loop) overrides
	if v := os.Getenv("WG_REMEDIATION_ENABLED"); v != "" {
		cfg.Remediation.Enabled = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_REMEDIATION_DRY_RUN"); v != "" {
		cfg.Remediation.DryRun = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_REMEDIATION_POLL_INTERVAL"); v != "" {
		cfg.Remediation.PollInterval = v
	}
	if v := os.Getenv("WG_REMEDIATION_VERIFICATION_DELAY"); v != "" {
		cfg.Remediation.VerificationDelay = v
	}
	if v := os.Getenv("WG_REMEDIATION_MAX_RETRIES"); v != "" {
		if n, err := fmt.Sscanf(v, "%d", &cfg.Remediation.MaxRetries); n != 1 || err != nil {
			cfg.Remediation.MaxRetries = Default().Remediation.MaxRetries
		}
	}
	if v := os.Getenv("WG_REMEDIATION_AUTO_APPROVE_MAX_SEVERITY"); v != "" {
		cfg.Remediation.AutoApproveMaxSeverity = strings.ToLower(v)
	}
	if v := os.Getenv("WG_REMEDIATION_MAX_ATTEMPTS_PER_HOUR"); v != "" {
		if n, err := fmt.Sscanf(v, "%d", &cfg.Remediation.MaxAttemptsPerHour); n != 1 || err != nil {
			cfg.Remediation.MaxAttemptsPerHour = Default().Remediation.MaxAttemptsPerHour
		}
	}
	if v := os.Getenv("WG_REMEDIATION_TRUST_THRESHOLD"); v != "" {
		if n, err := fmt.Sscanf(v, "%d", &cfg.Remediation.TrustThreshold); n != 1 || err != nil {
			cfg.Remediation.TrustThreshold = Default().Remediation.TrustThreshold
		}
	}
	if v := os.Getenv("WG_REMEDIATION_ENABLE_LLM_FALLBACK"); v != "" {
		cfg.Remediation.EnableLLMFallback = strings.EqualFold(v, "true")
	}
	// Kubernetes adapter overrides
	if v := os.Getenv("WG_ADAPTERS_KUBERNETES_ENABLED"); v != "" {
		cfg.Adapters.Kubernetes.Enabled = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_KUBERNETES_API_SERVER"); v != "" {
		cfg.Adapters.Kubernetes.APIServer = v
	}
	if v := os.Getenv("WG_ADAPTERS_KUBERNETES_BEARER_TOKEN"); v != "" {
		cfg.Adapters.Kubernetes.BearerToken = v
	}
	if v := os.Getenv("WG_ADAPTERS_KUBERNETES_NAMESPACE"); v != "" {
		cfg.Adapters.Kubernetes.Namespace = v
	}
	if v := os.Getenv("WG_ADAPTERS_KUBERNETES_POLL_INTERVAL"); v != "" {
		cfg.Adapters.Kubernetes.PollInterval = v
	}
	if v := os.Getenv("WG_ADAPTERS_KUBERNETES_WORKSPACE_ID"); v != "" {
		cfg.Adapters.Kubernetes.WorkspaceID = v
	}
	if v := os.Getenv("WG_ADAPTERS_KUBERNETES_INSECURE"); v != "" {
		cfg.Adapters.Kubernetes.Insecure = strings.EqualFold(v, "true")
	}
	// Temporal adapter overrides
	if v := os.Getenv("WG_ADAPTERS_TEMPORAL_ENABLED"); v != "" {
		cfg.Adapters.Temporal.Enabled = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_TEMPORAL_HOST_PORT"); v != "" {
		cfg.Adapters.Temporal.HostPort = v
	}
	if v := os.Getenv("WG_ADAPTERS_TEMPORAL_NAMESPACE"); v != "" {
		cfg.Adapters.Temporal.Namespace = v
	}
	if v := os.Getenv("WG_ADAPTERS_TEMPORAL_POLL_INTERVAL"); v != "" {
		cfg.Adapters.Temporal.PollInterval = v
	}
	if v := os.Getenv("WG_ADAPTERS_TEMPORAL_WORKSPACE_ID"); v != "" {
		cfg.Adapters.Temporal.WorkspaceID = v
	}
	if v := os.Getenv("WG_ADAPTERS_TEMPORAL_DEMO_MODE"); v != "" {
		cfg.Adapters.Temporal.DemoMode = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_TEMPORAL_API_URL"); v != "" {
		cfg.Adapters.Temporal.APIURL = v
	}
	// SQS adapter overrides
	if v := os.Getenv("WG_ADAPTERS_SQS_ENABLED"); v != "" {
		cfg.Adapters.SQS.Enabled = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_SQS_REGION"); v != "" {
		cfg.Adapters.SQS.Region = v
	}
	if v := os.Getenv("WG_ADAPTERS_SQS_QUEUE_URLS"); v != "" {
		cfg.Adapters.SQS.QueueURLs = strings.Split(v, ",")
	}
	if v := os.Getenv("WG_ADAPTERS_SQS_POLL_INTERVAL"); v != "" {
		cfg.Adapters.SQS.PollInterval = v
	}
	if v := os.Getenv("WG_ADAPTERS_SQS_WORKSPACE_ID"); v != "" {
		cfg.Adapters.SQS.WorkspaceID = v
	}
	if v := os.Getenv("WG_ADAPTERS_SQS_DEMO_MODE"); v != "" {
		cfg.Adapters.SQS.DemoMode = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_SQS_ENDPOINT"); v != "" {
		cfg.Adapters.SQS.Endpoint = v
	}
	// Kafka adapter overrides
	if v := os.Getenv("WG_ADAPTERS_KAFKA_ENABLED"); v != "" {
		cfg.Adapters.Kafka.Enabled = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_KAFKA_BROKERS"); v != "" {
		cfg.Adapters.Kafka.Brokers = strings.Split(v, ",")
	}
	if v := os.Getenv("WG_ADAPTERS_KAFKA_GROUP_ID"); v != "" {
		cfg.Adapters.Kafka.GroupID = v
	}
	if v := os.Getenv("WG_ADAPTERS_KAFKA_TOPICS"); v != "" {
		cfg.Adapters.Kafka.Topics = strings.Split(v, ",")
	}
	if v := os.Getenv("WG_ADAPTERS_KAFKA_POLL_INTERVAL"); v != "" {
		cfg.Adapters.Kafka.PollInterval = v
	}
	if v := os.Getenv("WG_ADAPTERS_KAFKA_WORKSPACE_ID"); v != "" {
		cfg.Adapters.Kafka.WorkspaceID = v
	}
	if v := os.Getenv("WG_ADAPTERS_KAFKA_DEMO_MODE"); v != "" {
		cfg.Adapters.Kafka.DemoMode = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_ADAPTERS_KAFKA_ADMIN_URL"); v != "" {
		cfg.Adapters.Kafka.AdminURL = v
	}
	if v := os.Getenv("WG_OTEL_ENABLED"); v != "" {
		cfg.OpenTelemetry.Enabled = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("WG_OTEL_ENDPOINT"); v != "" {
		cfg.OpenTelemetry.Endpoint = v
	}
	if v := os.Getenv("WG_OTEL_SERVICE_NAME"); v != "" {
		cfg.OpenTelemetry.ServiceName = v
	}
}

func (c *Config) Validate() error {
	var errs []string

	switch c.Database.Driver {
	case "memory", "postgres":
	default:
		errs = append(errs, fmt.Sprintf("invalid database.driver %q: must be one of [memory, postgres]", c.Database.Driver))
	}

	switch strings.ToLower(c.Log.Level) {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Sprintf("invalid log.level %q: must be one of [debug, info, warn, error]", c.Log.Level))
	}

	switch strings.ToLower(c.Log.Format) {
	case "text", "json":
	default:
		errs = append(errs, fmt.Sprintf("invalid log.format %q: must be one of [text, json]", c.Log.Format))
	}

	if c.Adapters.Sidekiq.Enabled {
		if _, err := parsePollInterval(c.Adapters.Sidekiq.PollInterval); err != nil {
			errs = append(errs, fmt.Sprintf("invalid adapters.sidekiq.poll_interval %q: %v", c.Adapters.Sidekiq.PollInterval, err))
		}
	}
	if c.Adapters.Celery.Enabled {
		if _, err := parsePollInterval(c.Adapters.Celery.PollInterval); err != nil {
			errs = append(errs, fmt.Sprintf("invalid adapters.celery.poll_interval %q: %v", c.Adapters.Celery.PollInterval, err))
		}
	}
	if c.Adapters.BullMQ.Enabled {
		if _, err := parsePollInterval(c.Adapters.BullMQ.PollInterval); err != nil {
			errs = append(errs, fmt.Sprintf("invalid adapters.bullmq.poll_interval %q: %v", c.Adapters.BullMQ.PollInterval, err))
		}
	}

	if c.Remediation.Enabled {
		if _, err := time.ParseDuration(c.Remediation.PollInterval); err != nil {
			errs = append(errs, fmt.Sprintf("invalid remediation.poll_interval %q: %v", c.Remediation.PollInterval, err))
		}
		if _, err := time.ParseDuration(c.Remediation.VerificationDelay); err != nil {
			errs = append(errs, fmt.Sprintf("invalid remediation.verification_delay %q: %v", c.Remediation.VerificationDelay, err))
		}
		switch strings.ToLower(c.Remediation.AutoApproveMaxSeverity) {
		case "sev1", "sev2", "sev3", "sev4", "sev5":
		default:
			errs = append(errs, fmt.Sprintf("invalid remediation.auto_approve_max_severity %q: must be one of [sev1, sev2, sev3, sev4, sev5]", c.Remediation.AutoApproveMaxSeverity))
		}
		if c.Remediation.MaxRetries < 0 {
			errs = append(errs, "remediation.max_retries must be >= 0")
		}
		if c.Remediation.MaxAttemptsPerHour <= 0 {
			errs = append(errs, "remediation.max_attempts_per_hour must be > 0")
		}
		if c.Remediation.TrustThreshold < 0 {
			errs = append(errs, "remediation.trust_threshold must be >= 0")
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("config validation failed:\n  %s", strings.Join(errs, "\n  "))
	}
	return nil
}

func parsePollInterval(raw string) (time.Duration, error) {
	if raw == "" {
		return 15 * time.Second, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, err
	}
	if d <= 0 {
		return 0, fmt.Errorf("must be positive")
	}
	return d, nil
}
