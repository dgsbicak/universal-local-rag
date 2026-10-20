package metrics

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Result represents a single measurement of an operation.
type Result struct {
	Name     string        // Name of the stage/operation
	Duration time.Duration // Time taken
}

// Report accumulates results and provides statistical summaries.
type Report struct {
	results []Result
}

// New creates a new Report instance.
func New() *Report {
	return &Report{
		results: make([]Result, 0),
	}
}

// Record adds a new measurement to the report.
func (r *Report) Record(name string, duration time.Duration) {
	r.results = append(r.results, Result{Name: name, Duration: duration})
}

// Summary computes and prints a summary of the collected results.
func (r *Report) Summary() {
	if len(r.results) == 0 {
		fmt.Println("No results recorded.")
		return
	}

	// Group by name
	grouped := make(map[string][]time.Duration)
	for _, res := range r.results {
		grouped[res.Name] = append(grouped[res.Name], res.Duration)
	}

	fmt.Printf("\n%-20s %-15s %-15s %-15s %-15s\n", "Operation", "Mean", "P50", "P95", "P99")
	fmt.Println(strings.Repeat("-", 80))

	// Get names and sort them for deterministic output
	names := make([]string, 0, len(grouped))
	for name := range grouped {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		durations := grouped[name]
		sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })

		var total time.Duration
		for _, d := range durations {
			total += d
		}
		mean := total / time.Duration(len(durations))
		p50 := percentileNearestRank(durations, 0.50)
		p95 := percentileNearestRank(durations, 0.95)
		p99 := percentileNearestRank(durations, 0.99)

		fmt.Printf("%-20s %-15v %-15v %-15v %-15v\n", name, mean, p50, p95, p99)
	}
}

// percentileNearestRank returns the nearest-rank percentile of sorted values.
func percentileNearestRank(sorted []time.Duration, percentile float64) time.Duration {
	rank := int(math.Ceil(percentile*float64(len(sorted)))) - 1
	if rank < 0 {
		rank = 0
	}
	return sorted[rank]
}
