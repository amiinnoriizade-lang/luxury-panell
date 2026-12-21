package telemetry

import (
	"testing"
)

func TestPercentageClampsAndHandlesEmptyTotals(t *testing.T) {
	tests := []struct {
		name string
		used int64
		total int64
		want float64
	}{
		{name: "normal", used: 25, total: 100, want: 25},
		{name: "above total", used: 120, total: 100, want: 100},
		{name: "negative", used: -5, total: 100, want: 0},
		{name: "zero total", used: 10, total: 0, want: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := percentage(test.used, test.total); got != test.want {
				t.Fatalf("percentage(%d, %d) = %v, want %v", test.used, test.total, got, test.want)
			}
		})
	}
}

func TestLinuxHostMetricsAreReadable(t *testing.T) {
	idle, total, err := cpuTimes()
	if err != nil {
		t.Fatalf("cpuTimes() error = %v", err)
	}
	if total == 0 || idle > total {
		t.Fatalf("invalid CPU counters: idle=%d total=%d", idle, total)
	}
	memoryTotal, memoryUsed := memoryUsage()
	if memoryTotal <= 0 || memoryUsed < 0 || memoryUsed > memoryTotal {
		t.Fatalf("invalid memory metrics: used=%d total=%d", memoryUsed, memoryTotal)
	}
	diskTotal, diskUsed := diskUsage("/")
	if diskTotal <= 0 || diskUsed < 0 || diskUsed > diskTotal {
		t.Fatalf("invalid root disk metrics: used=%d total=%d", diskUsed, diskTotal)
	}
}
