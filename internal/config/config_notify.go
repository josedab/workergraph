// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package config

// NotificationsConfig groups notification channel configurations.
type NotificationsConfig struct {
	Slack        SlackNotifyConfig     `yaml:"slack"`
	PagerDuty    PagerDutyNotifyConfig `yaml:"pagerduty"`
	OpsGenie     OpsGenieNotifyConfig  `yaml:"opsgenie"`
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
	Enabled    bool   `yaml:"enabled" env:"WG_NOTIFY_SLACK_ENABLED"`
	WebhookURL string `yaml:"webhook_url" env:"WG_NOTIFY_SLACK_WEBHOOK_URL"`
	Channel    string `yaml:"channel" env:"WG_NOTIFY_SLACK_CHANNEL"`
	BotToken   string `yaml:"bot_token" env:"WG_NOTIFY_SLACK_BOT_TOKEN"`
}

// PagerDutyNotifyConfig configures PagerDuty notifications.
type PagerDutyNotifyConfig struct {
	Enabled    bool   `yaml:"enabled" env:"WG_NOTIFY_PAGERDUTY_ENABLED"`
	RoutingKey string `yaml:"routing_key" env:"WG_NOTIFY_PAGERDUTY_ROUTING_KEY"`
}

// OpsGenieNotifyConfig configures OpsGenie notifications via Alerts API v2.
type OpsGenieNotifyConfig struct {
	Enabled bool   `yaml:"enabled" env:"WG_NOTIFY_OPSGENIE_ENABLED"`
	APIKey  string `yaml:"api_key" env:"WG_NOTIFY_OPSGENIE_API_KEY"`
	APIURL  string `yaml:"api_url" env:"WG_NOTIFY_OPSGENIE_API_URL"`
}

// WebhookNotifyConfig configures generic webhook notifications.
type WebhookNotifyConfig struct {
	Enabled bool              `yaml:"enabled" env:"WG_NOTIFY_WEBHOOK_ENABLED"`
	URL     string            `yaml:"url" env:"WG_NOTIFY_WEBHOOK_URL"`
	Headers map[string]string `yaml:"headers"`
}

// NotifyRoutingRule maps incident severity to notification channels.
type NotifyRoutingRule struct {
	Severity string   `yaml:"severity"`
	Channels []string `yaml:"channels"`
}
