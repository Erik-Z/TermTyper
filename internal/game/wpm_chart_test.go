package game

import (
	"strings"
	"testing"
)

func TestWPMChartFillsEveryColumn(t *testing.T) {
	long := make([]float64, 60)
	for i := range long {
		long[i] = float64(i % 50)
	}

	tests := []struct {
		name string
		data []float64
	}{
		{"short series", []float64{10, 20, 30, 40, 50}},
		{"single point", []float64{42}},
		{"series longer than the chart", long},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chart := NewWPMChartBubble(20, 5)
			chart.UpdateData(tt.data)

			if got := strings.Count(chart.View(), "●"); got != 20 {
				t.Errorf("plotted %d points, want 20 (one per column)", got)
			}
		})
	}
}
