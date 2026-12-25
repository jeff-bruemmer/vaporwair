package comfort

import (
	"slices"
	"testing"
	"time"
)

// feels is one calm, dry hour per temperature.
func feels(temps ...float64) []Hour {
	hours := make([]Hour, len(temps))
	for i, f := range temps {
		hours[i] = Hour{Start: time.Unix(int64(i*3600), 0), FeelsLikeF: f}
	}
	return hours
}

func TestBest(t *testing.T) {
	gap := feels(50, 20, 50, 50)
	gap[3].Start = gap[3].Start.Add(time.Hour)
	tests := []struct {
		name       string
		hours      []Hour
		start, end int
	}{
		{"a comfortable stretch runs until it ends", feels(30, 45, 50, 55, 80), 1, 4},
		{"the least bad when none is comfortable", feels(10, 20, 30, 35, 20), 2, 4},
		{"the earliest of equals", feels(20, 20, 20), 0, 2},
		{"hours with a gap are not a stretch", gap, 0, 2},
		{"too few hours", feels(50), 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if start, end := Defaults().Best(tt.hours); start != tt.start || end != tt.end {
				t.Errorf("Best = [%d:%d], want [%d:%d]", start, end, tt.start, tt.end)
			}
		})
	}
}

func TestIssues(t *testing.T) {
	hours := feels(40, 50) // 40 is the limit, and within it
	hours[1].PrecipPct, hours[1].WindMph = 50, 25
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
