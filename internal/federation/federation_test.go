// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package federation

import (
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestRegisterCluster(t *testing.T) {
	hub := NewHub()

	t.Run("valid registration", func(t *testing.T) {
		err := hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "us-east", Endpoint: "http://east:8080"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info, ok := hub.GetCluster("c1")
		if !ok {
			t.Fatal("cluster should exist after registration")
		}
		if info.Status != "connected" {
			t.Errorf("status = %q, want connected", info.Status)
		}
	})

	t.Run("empty ID", func(t *testing.T) {
		err := hub.RegisterCluster(ClusterInfo{Name: "no-id"})
		if err == nil {
			t.Fatal("expected error for empty ID")
		}
	})

	t.Run("duplicate replaces", func(t *testing.T) {
		err := hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "us-east-v2"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info, _ := hub.GetCluster("c1")
		if info.Name != "us-east-v2" {
			t.Errorf("name = %q, want us-east-v2", info.Name)
		}
	})
}

func TestRemoveCluster(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "a"})

	t.Run("existing", func(t *testing.T) {
		if err := hub.RemoveCluster("c1"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, ok := hub.GetCluster("c1"); ok {
			t.Fatal("cluster should not exist after removal")
		}
	})

	t.Run("unknown", func(t *testing.T) {
		if err := hub.RemoveCluster("no-such"); err == nil {
			t.Fatal("expected error for unknown cluster")
		}
	})
}

func TestHeartbeat(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "a"})

	t.Run("valid", func(t *testing.T) {
		if err := hub.Heartbeat("c1"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info, _ := hub.GetCluster("c1")
		if info.Status != "connected" {
			t.Errorf("status = %q, want connected", info.Status)
		}
	})

	t.Run("unknown", func(t *testing.T) {
		if err := hub.Heartbeat("no-such"); err == nil {
			t.Fatal("expected error for unknown cluster")
		}
	})
}

func TestPushSnapshot(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "a"})

	t.Run("valid", func(t *testing.T) {
		snap := ClusterSnapshot{
			ClusterID:   "c1",
			Timestamp:   time.Now(),
			Queues:      []domain.Queue{{ID: "q1"}},
			VectorClock: map[string]int64{"c1": 1},
		}
		if err := hub.PushSnapshot(snap); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got, err := hub.PullSnapshot("c1")
		if err != nil {
			t.Fatalf("pull error: %v", err)
		}
		if len(got.Queues) != 1 {
			t.Errorf("queues count = %d, want 1", len(got.Queues))
		}
	})

	t.Run("unregistered cluster", func(t *testing.T) {
		err := hub.PushSnapshot(ClusterSnapshot{ClusterID: "unknown"})
		if err == nil {
			t.Fatal("expected error for unregistered cluster")
		}
	})

	t.Run("stale snapshot skipped", func(t *testing.T) {
		// Push a newer snapshot first
		hub.PushSnapshot(ClusterSnapshot{
			ClusterID:   "c1",
			Queues:      []domain.Queue{{ID: "q-new"}},
			VectorClock: map[string]int64{"c1": 10},
		})
		// Push stale snapshot (lower vector clock)
		hub.PushSnapshot(ClusterSnapshot{
			ClusterID:   "c1",
			Queues:      []domain.Queue{{ID: "q-stale"}},
			VectorClock: map[string]int64{"c1": 5},
		})
		got, _ := hub.PullSnapshot("c1")
		if got.Queues[0].ID != "q-new" {
			t.Errorf("expected newer snapshot to be kept, got queue %s", got.Queues[0].ID)
		}
	})

	t.Run("newer snapshot accepted", func(t *testing.T) {
		hub.PushSnapshot(ClusterSnapshot{
			ClusterID:   "c1",
			Queues:      []domain.Queue{{ID: "q-latest"}},
			VectorClock: map[string]int64{"c1": 20},
		})
		got, _ := hub.PullSnapshot("c1")
		if got.Queues[0].ID != "q-latest" {
			t.Errorf("expected latest snapshot, got queue %s", got.Queues[0].ID)
		}
	})
}

func TestPullSnapshot(t *testing.T) {
	hub := NewHub()

	t.Run("no snapshot", func(t *testing.T) {
		_, err := hub.PullSnapshot("c1")
		if err == nil {
			t.Fatal("expected error for no snapshot")
		}
	})
}

func TestListClusters(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "beta"})
	hub.RegisterCluster(ClusterInfo{ID: "c2", Name: "alpha"})

	clusters := hub.ListClusters()
	if len(clusters) != 2 {
		t.Fatalf("count = %d, want 2", len(clusters))
	}
	// sorted by name
	if clusters[0].Name != "alpha" {
		t.Errorf("first cluster = %q, want alpha", clusters[0].Name)
	}
}

func TestListClustersHeartbeatTTLExpired(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "a"})
	// Manually set heartbeat to past
	hub.mu.Lock()
	hub.clusters["c1"].LastHeartbeat = time.Now().Add(-time.Minute)
	hub.mu.Unlock()

	clusters := hub.ListClusters()
	if clusters[0].Status != "disconnected" {
		t.Errorf("status = %q, want disconnected", clusters[0].Status)
	}
}

func TestGetCluster(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "a"})

	t.Run("connected", func(t *testing.T) {
		info, ok := hub.GetCluster("c1")
		if !ok || info.Status != "connected" {
			t.Errorf("expected connected cluster")
		}
	})

	t.Run("disconnected", func(t *testing.T) {
		hub.mu.Lock()
		hub.clusters["c1"].LastHeartbeat = time.Now().Add(-time.Minute)
		hub.mu.Unlock()
		info, ok := hub.GetCluster("c1")
		if !ok || info.Status != "disconnected" {
			t.Errorf("expected disconnected cluster, got %q", info.Status)
		}
	})

	t.Run("not found", func(t *testing.T) {
		_, ok := hub.GetCluster("no-such")
		if ok {
			t.Fatal("should not find non-existent cluster")
		}
	})
}

func TestAggregatedQueues(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "a"})
	hub.RegisterCluster(ClusterInfo{ID: "c2", Name: "b"})
	hub.PushSnapshot(ClusterSnapshot{ClusterID: "c1", Queues: []domain.Queue{{ID: "q1"}, {ID: "q2"}}, VectorClock: map[string]int64{"c1": 1}})
	hub.PushSnapshot(ClusterSnapshot{ClusterID: "c2", Queues: []domain.Queue{{ID: "q3"}}, VectorClock: map[string]int64{"c2": 1}})

	queues := hub.AggregatedQueues()
	if len(queues) != 3 {
		t.Errorf("count = %d, want 3", len(queues))
	}
}

func TestAggregatedIncidents(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "cluster-1"})
	hub.RegisterCluster(ClusterInfo{ID: "c2", Name: "cluster-2"})

	now := time.Now()
	hub.PushSnapshot(ClusterSnapshot{
		ClusterID: "c1",
		Incidents: []domain.Incident{{ID: "i1", FirstSeenAt: now.Add(-time.Minute)}},
		VectorClock: map[string]int64{"c1": 1},
	})
	hub.PushSnapshot(ClusterSnapshot{
		ClusterID: "c2",
		Incidents: []domain.Incident{{ID: "i2", FirstSeenAt: now}},
		VectorClock: map[string]int64{"c2": 1},
	})

	incidents := hub.AggregatedIncidents()
	if len(incidents) != 2 {
		t.Fatalf("count = %d, want 2", len(incidents))
	}
	// sorted by FirstSeenAt descending
	if incidents[0].ClusterID != "c2" {
		t.Errorf("first incident cluster = %q, want c2", incidents[0].ClusterID)
	}
	if incidents[0].ClusterName != "cluster-2" {
		t.Errorf("cluster name = %q, want cluster-2", incidents[0].ClusterName)
	}
}

func TestGlobalHealth(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "a"})
	hub.RegisterCluster(ClusterInfo{ID: "c2", Name: "b"})
	hub.PushSnapshot(ClusterSnapshot{ClusterID: "c1", Queues: []domain.Queue{{ID: "q1"}}, VectorClock: map[string]int64{"c1": 1}})

	// Mark c2 as disconnected
	hub.mu.Lock()
	hub.clusters["c2"].LastHeartbeat = time.Now().Add(-time.Minute)
	hub.mu.Unlock()

	health := hub.GlobalHealth()
	if health["total_clusters"].(int) != 2 {
		t.Errorf("total = %v, want 2", health["total_clusters"])
	}
	if health["connected"].(int) != 1 {
		t.Errorf("connected = %v, want 1", health["connected"])
	}
	if health["disconnected"].(int) != 1 {
		t.Errorf("disconnected = %v, want 1", health["disconnected"])
	}
	if health["total_queues"].(int) != 1 {
		t.Errorf("queues = %v, want 1", health["total_queues"])
	}
}

func TestIsNewer(t *testing.T) {
	hub := NewHub()

	tests := []struct {
		name     string
		incoming map[string]int64
		existing map[string]int64
		want     bool
	}{
		{"newer", map[string]int64{"a": 2}, map[string]int64{"a": 1}, true},
		{"equal", map[string]int64{"a": 1}, map[string]int64{"a": 1}, false},
		{"older", map[string]int64{"a": 1}, map[string]int64{"a": 2}, false},
		{"new key", map[string]int64{"b": 1}, map[string]int64{"a": 1}, true},
		{"empty incoming", map[string]int64{}, map[string]int64{"a": 1}, true},
		{"both empty", map[string]int64{}, map[string]int64{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := hub.isNewer(tt.incoming, tt.existing)
			if got != tt.want {
				t.Errorf("isNewer(%v, %v) = %v, want %v", tt.incoming, tt.existing, got, tt.want)
			}
		})
	}
}

func TestMarshalUnmarshalSnapshot(t *testing.T) {
	t.Run("round trip", func(t *testing.T) {
		original := ClusterSnapshot{
			ClusterID:   "c1",
			Timestamp:   time.Now().Truncate(time.Second),
			Queues:      []domain.Queue{{ID: "q1", Name: "test"}},
			VectorClock: map[string]int64{"c1": 5},
		}
		data, err := MarshalSnapshot(original)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		got, err := UnmarshalSnapshot(data)
		if err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if got.ClusterID != original.ClusterID || len(got.Queues) != 1 {
			t.Errorf("round-trip mismatch: %+v", got)
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		_, err := UnmarshalSnapshot([]byte("not-json"))
		if err == nil {
			t.Fatal("expected error for invalid JSON")
		}
	})
}

func TestConcurrentAccess(t *testing.T) {
	hub := NewHub()
	hub.RegisterCluster(ClusterInfo{ID: "c1", Name: "a"})

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			hub.Heartbeat("c1")
			hub.ListClusters()
			hub.PushSnapshot(ClusterSnapshot{
				ClusterID:   "c1",
				VectorClock: map[string]int64{"c1": int64(n)},
			})
			hub.GlobalHealth()
		}(i)
	}
	wg.Wait()
}
