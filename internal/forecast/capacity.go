// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package forecast

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

// PatternCollector accumulates hourly/daily/weekly queue metrics for
// trend analysis and capacity planning.
type PatternCollector struct {
	mu       sync.RWMutex
	samples  map[string][]TimeSample // queueID -> samples
	maxAge   time.Duration
	maxSamples int
}

// TimeSample is a single metric observation.
type TimeSample struct {
	Timestamp     time.Time `json:"timestamp"`
	QueueDepth    float64   `json:"queue_depth"`
	ProcessingRate float64  `json:"processing_rate"`
	WorkerCount   int       `json:"worker_count"`
	Occupancy     float64   `json:"occupancy"`
	RetryRate     float64   `json:"retry_rate"`
}

// NewPatternCollector creates a collector that retains samples for the given duration.
func NewPatternCollector(maxAge time.Duration) *PatternCollector {
	if maxAge <= 0 {
		maxAge = 30 * 24 * time.Hour // 30 days
	}
	return &PatternCollector{
		samples:    make(map[string][]TimeSample),
		maxAge:     maxAge,
		maxSamples: 100000,
	}
}

// Record adds a sample for a queue.
func (pc *PatternCollector) Record(queueID string, sample TimeSample) {
	if sample.Timestamp.IsZero() {
		sample.Timestamp = time.Now().UTC()
	}

	pc.mu.Lock()
	defer pc.mu.Unlock()

	pc.samples[queueID] = append(pc.samples[queueID], sample)

	// Trim old samples
	cutoff := time.Now().Add(-pc.maxAge)
	samples := pc.samples[queueID]
	trimIdx := 0
	for trimIdx < len(samples) && samples[trimIdx].Timestamp.Before(cutoff) {
		trimIdx++
	}
	if trimIdx > 0 {
		pc.samples[queueID] = samples[trimIdx:]
	}
	if len(pc.samples[queueID]) > pc.maxSamples {
		pc.samples[queueID] = pc.samples[queueID][len(pc.samples[queueID])-pc.maxSamples:]
	}
}

// GetSamples returns all samples for a queue within the given time range.
func (pc *PatternCollector) GetSamples(queueID string, since, until time.Time) []TimeSample {
	pc.mu.RLock()
	defer pc.mu.RUnlock()

	samples := pc.samples[queueID]
	var result []TimeSample
	for _, s := range samples {
		if !s.Timestamp.Before(since) && (until.IsZero() || s.Timestamp.Before(until)) {
			result = append(result, s)
		}
	}
	return result
}

// HourlyPattern represents the average metrics for a specific hour of the day.
type HourlyPattern struct {
	Hour           int     `json:"hour"`
	AvgDepth       float64 `json:"avg_depth"`
	AvgRate        float64 `json:"avg_processing_rate"`
	AvgOccupancy   float64 `json:"avg_occupancy"`
	PeakDepth      float64 `json:"peak_depth"`
	SampleCount    int     `json:"sample_count"`
}

// WeeklyPattern represents the average metrics for a specific day of the week.
type WeeklyPattern struct {
	DayOfWeek      time.Weekday `json:"day_of_week"`
	AvgDepth       float64      `json:"avg_depth"`
	AvgRate        float64      `json:"avg_processing_rate"`
	PeakDepth      float64      `json:"peak_depth"`
	SampleCount    int          `json:"sample_count"`
}

// AnalyzeHourlyPatterns computes hourly averages for a queue.
func (pc *PatternCollector) AnalyzeHourlyPatterns(queueID string) []HourlyPattern {
	samples := pc.GetSamples(queueID, time.Now().Add(-7*24*time.Hour), time.Time{})
	if len(samples) == 0 {
		return nil
	}

	hourly := make(map[int]*struct {
		depths []float64
		rates  []float64
		occs   []float64
	})
	for h := 0; h < 24; h++ {
		hourly[h] = &struct {
			depths []float64
			rates  []float64
			occs   []float64
		}{}
	}

	for _, s := range samples {
		h := s.Timestamp.Hour()
		hourly[h].depths = append(hourly[h].depths, s.QueueDepth)
		hourly[h].rates = append(hourly[h].rates, s.ProcessingRate)
		hourly[h].occs = append(hourly[h].occs, s.Occupancy)
	}

	result := make([]HourlyPattern, 24)
	for h := 0; h < 24; h++ {
		d := hourly[h]
		result[h] = HourlyPattern{
			Hour:        h,
			AvgDepth:    mean(d.depths),
			AvgRate:     mean(d.rates),
			AvgOccupancy: mean(d.occs),
			PeakDepth:   maxFloat(d.depths),
			SampleCount: len(d.depths),
		}
	}
	return result
}

// AnalyzeWeeklyPatterns computes daily-of-week averages for a queue.
func (pc *PatternCollector) AnalyzeWeeklyPatterns(queueID string) []WeeklyPattern {
	samples := pc.GetSamples(queueID, time.Now().Add(-30*24*time.Hour), time.Time{})
	if len(samples) == 0 {
		return nil
	}

	daily := make(map[time.Weekday]*struct {
		depths []float64
		rates  []float64
	})
	for d := time.Sunday; d <= time.Saturday; d++ {
		daily[d] = &struct {
			depths []float64
			rates  []float64
		}{}
	}

	for _, s := range samples {
		d := s.Timestamp.Weekday()
		daily[d].depths = append(daily[d].depths, s.QueueDepth)
		daily[d].rates = append(daily[d].rates, s.ProcessingRate)
	}

	result := make([]WeeklyPattern, 7)
	for d := time.Sunday; d <= time.Saturday; d++ {
		data := daily[d]
		result[d] = WeeklyPattern{
			DayOfWeek:   d,
			AvgDepth:    mean(data.depths),
			AvgRate:     mean(data.rates),
			PeakDepth:   maxFloat(data.depths),
			SampleCount: len(data.depths),
		}
	}
	return result
}

// PeakWindow represents a predicted peak load window.
type PeakWindow struct {
	StartHour  int     `json:"start_hour"`
	EndHour    int     `json:"end_hour"`
	AvgDepth   float64 `json:"avg_depth"`
	PeakDepth  float64 `json:"peak_depth"`
	Confidence float64 `json:"confidence"`
	DayOfWeek  string  `json:"day_of_week,omitempty"`
}

// PredictPeakWindows identifies the top N peak load windows from hourly patterns.
func (pc *PatternCollector) PredictPeakWindows(queueID string, topN int) []PeakWindow {
	hourly := pc.AnalyzeHourlyPatterns(queueID)
	if len(hourly) == 0 {
		return nil
	}
	if topN <= 0 {
		topN = 3
	}

	// Find contiguous high-load windows
	overallAvg := 0.0
	for _, h := range hourly {
		overallAvg += h.AvgDepth
	}
	overallAvg /= 24.0
	if overallAvg == 0 {
		return nil
	}

	type window struct {
		start int
		end   int
		sum   float64
		peak  float64
		count int
	}

	var windows []window
	inWindow := false
	var cur window
	threshold := overallAvg * 1.5

	for h := 0; h < 24; h++ {
		if hourly[h].AvgDepth > threshold {
			if !inWindow {
				cur = window{start: h}
				inWindow = true
			}
			cur.end = h + 1
			cur.sum += hourly[h].AvgDepth
			cur.count++
			if hourly[h].PeakDepth > cur.peak {
				cur.peak = hourly[h].PeakDepth
			}
		} else if inWindow {
			windows = append(windows, cur)
			inWindow = false
		}
	}
	if inWindow {
		windows = append(windows, cur)
	}

	sort.Slice(windows, func(i, j int) bool {
		return windows[i].peak > windows[j].peak
	})

	if len(windows) > topN {
		windows = windows[:topN]
	}

	result := make([]PeakWindow, len(windows))
	for i, w := range windows {
		totalSamples := 0
		for h := w.start; h < w.end; h++ {
			totalSamples += hourly[h].SampleCount
		}
		confidence := math.Min(0.95, float64(totalSamples)/100.0)

		result[i] = PeakWindow{
			StartHour:  w.start,
			EndHour:    w.end,
			AvgDepth:   w.sum / float64(w.count),
			PeakDepth:  w.peak,
			Confidence: math.Round(confidence*100) / 100,
		}
	}
	return result
}

// AutoscalePolicy represents a recommended autoscaling configuration.
type AutoscalePolicy struct {
	QueueID       string  `json:"queue_id"`
	MinWorkers    int     `json:"min_workers"`
	MaxWorkers    int     `json:"max_workers"`
	ScaleUpAt     float64 `json:"scale_up_at_depth"`
	ScaleDownAt   float64 `json:"scale_down_at_depth"`
	CooldownSecs  int     `json:"cooldown_secs"`
	Reason        string  `json:"reason"`
}

// GenerateAutoscalePolicy creates an autoscaling policy recommendation
// based on historical patterns.
func (pc *PatternCollector) GenerateAutoscalePolicy(queueID string, currentWorkers int, throughputPerWorker float64) *AutoscalePolicy {
	hourly := pc.AnalyzeHourlyPatterns(queueID)
	if len(hourly) == 0 {
		return nil
	}
	if throughputPerWorker <= 0 {
		throughputPerWorker = 10
	}

	var allDepths []float64
	for _, h := range hourly {
		allDepths = append(allDepths, h.AvgDepth)
	}

	peakDepth := maxFloat(allDepths)
	avgDepth := mean(allDepths)
	minDepth := minFloat(allDepths)

	minWorkers := int(math.Max(1, math.Ceil(minDepth/throughputPerWorker)))
	maxWorkers := int(math.Ceil(peakDepth/throughputPerWorker)) + 2

	// Scale up at 80% of throughput per worker
	scaleUpAt := throughputPerWorker * float64(currentWorkers) * 0.8
	scaleDownAt := throughputPerWorker * float64(currentWorkers) * 0.3

	return &AutoscalePolicy{
		QueueID:      queueID,
		MinWorkers:   minWorkers,
		MaxWorkers:   maxWorkers,
		ScaleUpAt:    math.Round(scaleUpAt),
		ScaleDownAt:  math.Round(scaleDownAt),
		CooldownSecs: 300,
		Reason: fmt.Sprintf(
			"Based on 7-day analysis: avg depth %.0f, peak depth %.0f. Right-size from %d to %d-%d workers.",
			avgDepth, peakDepth, currentWorkers, minWorkers, maxWorkers,
		),
	}
}

func minFloat(data []float64) float64 {
	if len(data) == 0 {
		return 0
	}
	m := data[0]
	for _, v := range data[1:] {
		if v < m {
			m = v
		}
	}
	return m
}
