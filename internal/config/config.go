package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Adapters AdaptersConfig `yaml:"adapters"`
	Log      LogConfig      `yaml:"log"`
}

type ServerConfig struct {
	HTTPAddr    string   `yaml:"http_addr"`
	MCPAddr     string   `yaml:"mcp_addr"`
	CORSOrigins []string `yaml:"cors_origins"`
}

type DatabaseConfig struct {
	Driver string `yaml:"driver"`
	DSN    string `yaml:"dsn"`
}

type AdaptersConfig struct {
	Sidekiq SidekiqAdapterConfig `yaml:"sidekiq"`
	Celery  CeleryAdapterConfig  `yaml:"celery"`
	BullMQ  BullMQAdapterConfig  `yaml:"bullmq"`
}

type LogConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

type SidekiqAdapterConfig struct {
	Enabled      bool   `yaml:"enabled"`
	RedisAddr    string `yaml:"redis_addr"`
	Namespace    string `yaml:"namespace"`
	PollInterval string `yaml:"poll_interval"`
	WorkspaceID  string `yaml:"workspace_id"`
}

type CeleryAdapterConfig struct {
	Enabled       bool   `yaml:"enabled"`
	BrokerURL     string `yaml:"broker_url"`
	ResultBackend string `yaml:"result_backend"`
	PollInterval  string `yaml:"poll_interval"`
	WorkspaceID   string `yaml:"workspace_id"`
}

type BullMQAdapterConfig struct {
	Enabled      bool   `yaml:"enabled"`
	RedisAddr    string `yaml:"redis_addr"`
	QueuePrefix  string `yaml:"queue_prefix"`
	PollInterval string `yaml:"poll_interval"`
	WorkspaceID  string `yaml:"workspace_id"`
}

func Default() *Config {
	return &Config{
		Server: ServerConfig{
			HTTPAddr:    ":8080",
			MCPAddr:     ":8080",
			CORSOrigins: []string{"*"},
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
			},
		},
		Log: LogConfig{
			Level:  "info",
			Format: "text",
		},
	}
}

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

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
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
