package metrics

import (
	"fmt"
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
		p50 := durations[len(durations)*50/100]
		p95 := durations[len(durations)*95/100]
		p99 := durations[len(durations)*99/100]

		fmt.Printf("%-20s %-15v %-15v %-15v %-15v\n", name, mean, p50, p95, p99)
	}
}
