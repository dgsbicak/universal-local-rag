package main

import "testing"

func TestAccuracySearchLimitCoversReportedMetrics(t *testing.T) {
	tests := []struct {
		requested int
		want      int
	}{
		{requested: 1, want: 5},
		{requested: 3, want: 5},
		{requested: 5, want: 5},
		{requested: 10, want: 10},
	}

	for _, tt := range tests {
		if got := accuracySearchLimit(tt.requested); got != tt.want {
			t.Errorf("accuracySearchLimit(%d) = %d, want %d", tt.requested, got, tt.want)
		}
	}
}
