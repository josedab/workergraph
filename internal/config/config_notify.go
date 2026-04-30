// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package config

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
