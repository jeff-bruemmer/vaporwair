package comfort

import (
	"slices"
	"testing"

	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// feels is one calm, dry hour per temperature.
func feels(temps ...float64) []weather.DataPoint {
	hours := make([]weather.DataPoint, len(temps))
	for i, f := range temps {
		hours[i] = weather.DataPoint{Time: float64(i * 3600), ApparentTemperature: f}
	}
	return hours
}

func TestBest(t *testing.T) {
	gap := feels(50, 20, 50, 50)
	gap[3].Time += 3600
	tests := []struct {
		name       string
		hours      []weather.DataPoint
		start, len int
	}{
		{"a comfortable stretch runs until it ends", feels(30, 45, 50, 55, 80), 1, 3},
		{"the least bad when none is comfortable", feels(10, 20, 30, 35, 20), 2, 2},
		{"the earliest of equals", feels(20, 20, 20), 0, 2},
		{"hours with a gap are not a stretch", gap, 0, 2},
		{"too few hours", feels(50), 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Defaults().Best(tt.hours)
			if len(got) != tt.len || (tt.len > 0 && got[0].Time != tt.hours[tt.start].Time) {
				t.Errorf("Best = %+v, want %d hours from %d", got, tt.len, tt.start)
			}
		})
	}
}

func TestIssues(t *testing.T) {
	hours := feels(39.6, 50) // 39.6 is shown as 40, which is within the limit
	hours[1].PrecipProbability, hours[1].WindSpeed = 0.5, 25
	if got := Defaults().Issues(hours); !slices.Equal(got, []string{"too wet", "too windy"}) {
		t.Errorf("Issues = %v", got)
	}
}

func TestValidate(t *testing.T) {
	if err := Defaults().Validate(); err != nil {
		t.Error(err)
	}
	upsideDown, noWindow := Defaults(), Defaults()
	upsideDown.FeelsLowF, noWindow.WindowHours = 90, 0
	if upsideDown.Validate() == nil || noWindow.Validate() == nil {
		t.Error("want an error for limits nothing can meet")
	}
}
