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
	Log           LogConfig           `yaml:"log"`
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

// NotificationsConfig groups notification channel configurations.
type NotificationsConfig struct {
	Slack        SlackNotifyConfig     `yaml:"slack"`
	PagerDuty    PagerDutyNotifyConfig `yaml:"pagerduty"`
	Webhook      WebhookNotifyConfig   `yaml:"webhook"`
	Routing      []NotifyRoutingRule   `yaml:"routing"`
	AlertRouting AlertRoutingConfig    `yaml:"alert_routing"`
}

// AlertRoutingConfig configures the intelligent alert routing engine.
type AlertRoutingConfig struct {
	Enabled            bool   `yaml:"enabled"`
	FatigueWindow      string `yaml:"fatigue_window"`
	FatigueThreshold   int    `yaml:"fatigue_threshold"`
	FlappingThreshold  int    `yaml:"flapping_threshold"`
	AutoSnoozeDuration string `yaml:"auto_snooze_duration"`
	EscalationCheck    string `yaml:"escalation_check"`
}

// SlackNotifyConfig configures Slack notifications.
type SlackNotifyConfig struct {
	Enabled    bool   `yaml:"enabled"`
	WebhookURL string `yaml:"webhook_url"`
	Channel    string `yaml:"channel"`
	BotToken   string `yaml:"bot_token"`
}

// PagerDutyNotifyConfig configures PagerDuty notifications.
type PagerDutyNotifyConfig struct {
	Enabled    bool   `yaml:"enabled"`
	RoutingKey string `yaml:"routing_key"`
}

// WebhookNotifyConfig configures generic webhook notifications.
type WebhookNotifyConfig struct {
	Enabled bool              `yaml:"enabled"`
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers"`
}

// NotifyRoutingRule maps incident severity to notification channels.
type NotifyRoutingRule struct {
	Severity string   `yaml:"severity"`
	Channels []string `yaml:"channels"`
}

// SidekiqAdapterConfig configures the Sidekiq Redis-based job queue adapter.
type SidekiqAdapterConfig struct {
	Enabled      bool   `yaml:"enabled"`
	RedisAddr    string `yaml:"redis_addr"`
	RedisPassword string `yaml:"redis_password"`
	RedisDB      int    `yaml:"redis_db"`
	RedisTLS     bool   `yaml:"redis_tls"`
	Namespace    string `yaml:"namespace"`
	PollInterval string `yaml:"poll_interval"`
	WorkspaceID  string `yaml:"workspace_id"`
	DemoMode     bool   `yaml:"demo_mode"`
}

// CeleryAdapterConfig configures the Celery distributed task queue adapter.
type CeleryAdapterConfig struct {
	Enabled       bool   `yaml:"enabled"`
	BrokerURL     string `yaml:"broker_url"`
	ResultBackend string `yaml:"result_backend"`
	RedisAddr     string `yaml:"redis_addr"`
	RedisPassword string `yaml:"redis_password"`
	RedisDB       int    `yaml:"redis_db"`
	RedisTLS      bool   `yaml:"redis_tls"`
	PollInterval  string `yaml:"poll_interval"`
	WorkspaceID   string `yaml:"workspace_id"`
	DemoMode      bool   `yaml:"demo_mode"`
}

// BullMQAdapterConfig configures the BullMQ (Node.js) job queue adapter.
type BullMQAdapterConfig struct {
	Enabled       bool     `yaml:"enabled"`
	RedisAddr     string   `yaml:"redis_addr"`
	RedisPassword string   `yaml:"redis_password"`
	RedisDB       int      `yaml:"redis_db"`
	RedisTLS      bool     `yaml:"redis_tls"`
	QueuePrefix   string   `yaml:"queue_prefix"`
	QueueNames    []string `yaml:"queue_names"`
	PollInterval  string   `yaml:"poll_interval"`
	WorkspaceID   string   `yaml:"workspace_id"`
	DemoMode      bool     `yaml:"demo_mode"`
}

// KubernetesAdapterConfig configures the Kubernetes Job adapter.
type KubernetesAdapterConfig struct {
	Enabled      bool   `yaml:"enabled"`
	APIServer    string `yaml:"api_server"`
	BearerToken  string `yaml:"bearer_token"`
	Namespace    string `yaml:"namespace"`
	PollInterval string `yaml:"poll_interval"`
	WorkspaceID  string `yaml:"workspace_id"`
	Insecure     bool   `yaml:"insecure"`
}

// TemporalAdapterConfig configures the Temporal workflow adapter.
type TemporalAdapterConfig struct {
	Enabled      bool   `yaml:"enabled"`
	HostPort     string `yaml:"host_port"`
	Namespace    string `yaml:"namespace"`
	PollInterval string `yaml:"poll_interval"`
	WorkspaceID  string `yaml:"workspace_id"`
	DemoMode     bool   `yaml:"demo_mode"`
	APIURL       string `yaml:"api_url"`
}

// SQSAdapterConfig configures the AWS SQS adapter.
type SQSAdapterConfig struct {
	Enabled      bool     `yaml:"enabled"`
	Region       string   `yaml:"region"`
	QueueURLs    []string `yaml:"queue_urls"`
	PollInterval string   `yaml:"poll_interval"`
	WorkspaceID  string   `yaml:"workspace_id"`
	DemoMode     bool     `yaml:"demo_mode"`
	Endpoint     string   `yaml:"endpoint"`
}

// KafkaAdapterConfig configures the Kafka consumer group adapter.
type KafkaAdapterConfig struct {
	Enabled      bool     `yaml:"enabled"`
	Brokers      []string `yaml:"brokers"`
	GroupID      string   `yaml:"group_id"`
	Topics       []string `yaml:"topics"`
	PollInterval string   `yaml:"poll_interval"`
	WorkspaceID  string   `yaml:"workspace_id"`
	DemoMode     bool     `yaml:"demo_mode"`
	AdminURL     string   `yaml:"admin_url"`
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
