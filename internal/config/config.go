package config

import (
	"os"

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

	return cfg, nil
}
