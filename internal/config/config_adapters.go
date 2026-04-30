// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package config

// SidekiqAdapterConfig configures the Sidekiq Redis-based job queue adapter.
type SidekiqAdapterConfig struct {
	Enabled       bool   `yaml:"enabled"`
	RedisAddr     string `yaml:"redis_addr"`
	RedisPassword string `yaml:"redis_password"`
	RedisDB       int    `yaml:"redis_db"`
	RedisTLS      bool   `yaml:"redis_tls"`
	Namespace     string `yaml:"namespace"`
	PollInterval  string `yaml:"poll_interval"`
	WorkspaceID   string `yaml:"workspace_id"`
	DemoMode      bool   `yaml:"demo_mode"`
}

// CeleryAdapterConfig configures the Celery distributed task queue adapter.
type CeleryAdapterConfig struct {
	Enabled        bool     `yaml:"enabled"`
	BrokerURL      string   `yaml:"broker_url"`
	ResultBackend  string   `yaml:"result_backend"`
	RedisAddr      string   `yaml:"redis_addr"`
	RedisPassword  string   `yaml:"redis_password"`
	RedisDB        int      `yaml:"redis_db"`
	RedisTLS       bool     `yaml:"redis_tls"`
	SentinelAddrs  []string `yaml:"sentinel_addrs"`
	SentinelMaster string   `yaml:"sentinel_master"`
	PoolSize       int      `yaml:"pool_size"`
	PollInterval   string   `yaml:"poll_interval"`
	WorkspaceID    string   `yaml:"workspace_id"`
	DemoMode       bool     `yaml:"demo_mode"`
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
