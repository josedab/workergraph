// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package workergraph re-exports the WorkerGraph Go SDK from pkg/sdk for
// standalone consumption. Import this package when using WorkerGraph as a
// library dependency in Go applications.
//
// Usage:
//
//	import wg "github.com/workergraph/workergraph/sdks/go"
//	client, _ := wg.NewClient(wg.Config{ServerURL: "http://localhost:8080"})
package workergraph

import "github.com/workergraph/workergraph/pkg/sdk"

// Re-export all public types and constructors from the core SDK.
type (
	Config               = sdk.Config
	Client               = sdk.Client
	Event                = sdk.Event
	QueueRegistration    = sdk.QueueRegistration
	RemediationCallback  = sdk.RemediationCallback
)

const Version = sdk.Version

var NewClient = sdk.NewClient
