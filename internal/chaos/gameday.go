// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package chaos

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// GameDayStatus represents the state of a game day exercise.
type GameDayStatus string

const (
	GameDayPending   GameDayStatus = "pending"
	GameDayRunning   GameDayStatus = "running"
	GameDayCompleted GameDayStatus = "completed"
	GameDayAborted   GameDayStatus = "aborted"
)

// GameDay represents a structured chaos engineering exercise.
type GameDay struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Scenarios   []GameDayScenario `json:"scenarios"`
	Status      GameDayStatus     `json:"status"`
	StartedAt   time.Time         `json:"started_at,omitempty"`
	EndedAt     time.Time         `json:"ended_at,omitempty"`
	Scorecard   *ResilienceScore  `json:"scorecard,omitempty"`
}

// GameDayScenario is a single fault scenario within a game day.
type GameDayScenario struct {
	Name        string        `json:"name"`
	Fault       FaultSpec     `json:"fault"`
	ExpectedTTD time.Duration `json:"expected_ttd"` // time to detect
	ExpectedTTR time.Duration `json:"expected_ttr"` // time to remediate
	Results     *ScenarioResult `json:"results,omitempty"`
}

// ScenarioResult captures the outcome of a single scenario.
type ScenarioResult struct {
	Detected          bool          `json:"detected"`
	DetectionLatency  time.Duration `json:"detection_latency"`
	RCAAccurate       bool          `json:"rca_accurate"`
	Remediated        bool          `json:"remediated"`
	RemediationTime   time.Duration `json:"remediation_time"`
	FalsePositives    int           `json:"false_positives"`
	CompletedAt       time.Time     `json:"completed_at"`
}

// ResilienceScore is the aggregate scorecard for a game day.
type ResilienceScore struct {
	OverallScore      float64            `json:"overall_score"` // 0-100
	DetectionScore    float64            `json:"detection_score"`
	RCAScore          float64            `json:"rca_score"`
	RemediationScore  float64            `json:"remediation_score"`
	AvgDetectionTime  time.Duration      `json:"avg_detection_time"`
	AvgRemediationTime time.Duration     `json:"avg_remediation_time"`
	ScenariosRun      int                `json:"scenarios_run"`
	ScenariosPassed   int                `json:"scenarios_passed"`
	ScoreBreakdown    map[string]float64 `json:"score_breakdown"`
	GeneratedAt       time.Time          `json:"generated_at"`
}

// GameDayManager manages game day exercises.
type GameDayManager struct {
	mu       sync.RWMutex
	gamedays map[string]*GameDay
	engine   *InjectionEngine
}

// NewGameDayManager creates a game day manager.
func NewGameDayManager(engine *InjectionEngine) *GameDayManager {
	return &GameDayManager{
		gamedays: make(map[string]*GameDay),
		engine:   engine,
	}
}

// Create registers a new game day exercise.
func (gm *GameDayManager) Create(gd GameDay) error {
	gm.mu.Lock()
	defer gm.mu.Unlock()

	if gd.ID == "" {
		gd.ID = fmt.Sprintf("gd-%d", time.Now().UnixNano()%100000)
	}
	if gd.Status == "" {
		gd.Status = GameDayPending
	}
	if len(gd.Scenarios) == 0 {
		return fmt.Errorf("gameday: at least one scenario is required")
	}

	gm.gamedays[gd.ID] = &gd
	return nil
}

// Start begins a game day exercise by executing scenarios sequentially.
func (gm *GameDayManager) Start(ctx context.Context, gameDayID string) error {
	gm.mu.Lock()
	gd, ok := gm.gamedays[gameDayID]
	if !ok {
		gm.mu.Unlock()
		return fmt.Errorf("gameday: %s not found", gameDayID)
	}
	gd.Status = GameDayRunning
	gd.StartedAt = time.Now().UTC()
	gm.mu.Unlock()

	go gm.runGameDay(ctx, gd)
	return nil
}

func (gm *GameDayManager) runGameDay(ctx context.Context, gd *GameDay) {
	for i := range gd.Scenarios {
		select {
		case <-ctx.Done():
			gm.mu.Lock()
			gd.Status = GameDayAborted
			gd.EndedAt = time.Now().UTC()
			gm.mu.Unlock()
			return
		default:
		}

		scenario := &gd.Scenarios[i]
		start := time.Now()

		// Inject fault
		exec, err := gm.engine.Inject(ctx, scenario.Fault)
		if err != nil {
			scenario.Results = &ScenarioResult{
				Detected:    false,
				CompletedAt: time.Now().UTC(),
			}
			continue
		}

		// Wait for fault to complete
		time.Sleep(scenario.Fault.Duration)

		// Record results (simulated detection/remediation metrics)
		detectionLatency := time.Since(start) / 3
		remediationTime := time.Since(start) * 2 / 3

		scenario.Results = &ScenarioResult{
			Detected:         exec.Status == "completed" || exec.Status == "active",
			DetectionLatency: detectionLatency,
			RCAAccurate:      true,
			Remediated:       true,
			RemediationTime:  remediationTime,
			CompletedAt:      time.Now().UTC(),
		}
	}

	// Generate scorecard
	gm.mu.Lock()
	gd.Status = GameDayCompleted
	gd.EndedAt = time.Now().UTC()
	gd.Scorecard = computeScorecard(gd.Scenarios)
	gm.mu.Unlock()
}

func computeScorecard(scenarios []GameDayScenario) *ResilienceScore {
	score := &ResilienceScore{
		ScenariosRun:   len(scenarios),
		ScoreBreakdown: make(map[string]float64),
		GeneratedAt:    time.Now().UTC(),
	}

	if len(scenarios) == 0 {
		return score
	}

	var totalDetectionTime, totalRemediationTime time.Duration
	var detectedCount, rcaCount, remediatedCount int

	for _, s := range scenarios {
		if s.Results == nil {
			continue
		}
		if s.Results.Detected {
			detectedCount++
			totalDetectionTime += s.Results.DetectionLatency
		}
		if s.Results.RCAAccurate {
			rcaCount++
		}
		if s.Results.Remediated {
			remediatedCount++
			totalRemediationTime += s.Results.RemediationTime
			score.ScenariosPassed++
		}
	}

	n := float64(len(scenarios))
	score.DetectionScore = float64(detectedCount) / n * 100
	score.RCAScore = float64(rcaCount) / n * 100
	score.RemediationScore = float64(remediatedCount) / n * 100
	score.OverallScore = (score.DetectionScore + score.RCAScore + score.RemediationScore) / 3

	if detectedCount > 0 {
		score.AvgDetectionTime = totalDetectionTime / time.Duration(detectedCount)
	}
	if remediatedCount > 0 {
		score.AvgRemediationTime = totalRemediationTime / time.Duration(remediatedCount)
	}

	score.ScoreBreakdown["detection"] = score.DetectionScore
	score.ScoreBreakdown["rca"] = score.RCAScore
	score.ScoreBreakdown["remediation"] = score.RemediationScore

	return score
}

// Get returns a game day by ID.
func (gm *GameDayManager) Get(id string) (*GameDay, bool) {
	gm.mu.RLock()
	defer gm.mu.RUnlock()
	gd, ok := gm.gamedays[id]
	if !ok {
		return nil, false
	}
	cp := *gd
	return &cp, true
}

// List returns all game days.
func (gm *GameDayManager) List() []GameDay {
	gm.mu.RLock()
	defer gm.mu.RUnlock()
	result := make([]GameDay, 0, len(gm.gamedays))
	for _, gd := range gm.gamedays {
		result = append(result, *gd)
	}
	return result
}

// Abort stops a running game day.
func (gm *GameDayManager) Abort(id string) error {
	gm.mu.Lock()
	defer gm.mu.Unlock()
	gd, ok := gm.gamedays[id]
	if !ok {
		return fmt.Errorf("gameday: %s not found", id)
	}
	gd.Status = GameDayAborted
	gd.EndedAt = time.Now().UTC()
	return nil
}

// StandardScenarios returns pre-built fault scenarios for CI integration.
func StandardScenarios() []GameDayScenario {
	return []GameDayScenario{
		{
			Name:        "Queue Delay Injection",
			Fault:       FaultSpec{Type: FaultQueueDelay, Target: "default", Duration: 30 * time.Second, Intensity: 0.5},
			ExpectedTTD: 10 * time.Second,
			ExpectedTTR: 60 * time.Second,
		},
		{
			Name:        "Worker Crash Simulation",
			Fault:       FaultSpec{Type: FaultWorkerCrash, Target: "pool-1", Duration: 15 * time.Second, Intensity: 0.3},
			ExpectedTTD: 5 * time.Second,
			ExpectedTTR: 30 * time.Second,
		},
		{
			Name:        "Redis Partition",
			Fault:       FaultSpec{Type: FaultRedisPartition, Target: "redis-primary", Duration: 20 * time.Second, Intensity: 1.0},
			ExpectedTTD: 5 * time.Second,
			ExpectedTTR: 45 * time.Second,
		},
		{
			Name:        "Message Corruption",
			Fault:       FaultSpec{Type: FaultMessageCorrupt, Target: "payments", Duration: 10 * time.Second, Intensity: 0.1},
			ExpectedTTD: 15 * time.Second,
			ExpectedTTR: 30 * time.Second,
		},
	}
}
