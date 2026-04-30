// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package config

import "testing"

func TestSidekiqAdapterConfig_ZeroValue(t *testing.T) {
	t.Parallel()
	var cfg SidekiqAdapterConfig
	if cfg.Enabled {
		t.Error("expected Enabled to default to false")
	}
	if cfg.RedisAddr != "" {
		t.Error("expected RedisAddr to default to empty")
	}
}

func TestCeleryAdapterConfig_ZeroValue(t *testing.T) {
	t.Parallel()
	var cfg CeleryAdapterConfig
	if cfg.Enabled {
		t.Error("expected Enabled to default to false")
	}
	if cfg.BrokerURL != "" {
		t.Error("expected BrokerURL to default to empty")
	}
}

func TestBullMQAdapterConfig_ZeroValue(t *testing.T) {
	t.Parallel()
	var cfg BullMQAdapterConfig
	if cfg.Enabled {
		t.Error("expected Enabled to default to false")
	}
	if cfg.QueueNames != nil {
		t.Error("expected QueueNames to default to nil")
	}
}

func TestKubernetesAdapterConfig_ZeroValue(t *testing.T) {
	t.Parallel()
	var cfg KubernetesAdapterConfig
	if cfg.Enabled {
		t.Error("expected Enabled to default to false")
	}
}

func TestTemporalAdapterConfig_ZeroValue(t *testing.T) {
	t.Parallel()
	var cfg TemporalAdapterConfig
	if cfg.Enabled {
		t.Error("expected Enabled to default to false")
	}
}

func TestSQSAdapterConfig_ZeroValue(t *testing.T) {
	t.Parallel()
	var cfg SQSAdapterConfig
	if cfg.Enabled {
		t.Error("expected Enabled to default to false")
	}
	if cfg.QueueURLs != nil {
		t.Error("expected QueueURLs to default to nil")
	}
}

func TestKafkaAdapterConfig_ZeroValue(t *testing.T) {
	t.Parallel()
	var cfg KafkaAdapterConfig
	if cfg.Enabled {
		t.Error("expected Enabled to default to false")
	}
	if cfg.Brokers != nil {
		t.Error("expected Brokers to default to nil")
	}
}
