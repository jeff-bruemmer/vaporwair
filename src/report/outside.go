package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/comfort"
	"github.com/jeff-bruemmer/vaporwair/src/sun"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// Outing is one day's best stretch to be outside. No Issues means it is comfortable.
type Outing struct {
	Start, End time.Time
	FeelsLowF  float64
	FeelsHighF float64
	PrecipPct  float64
	WindMph    float64
	Issues     []string
}

// outings finds each day's best stretch in hours. Days with none are left out: today
// once it is too late, or a day with too little daylight.
func outings(w weather.Forecast, hours []Hour, limits comfort.Limits) []Outing {
	var found []Outing
	for len(hours) > 0 {
		date := hours[0].Start
		var usable []Hour
		var judged []comfort.Hour
		i := 0
		for ; i < len(hours) && sameDate(hours[i].Start, date); i++ {
			h := hours[i]
			// Judge an hour by its middle, so one that is mostly light counts.
			middle := h.Start.Add(30 * time.Minute)
			if !limits.Daylight || !hasCoordinates(w) || sun.IsUp(w.Latitude, w.Longitude, middle) {
				usable = append(usable, h)
				judged = append(judged, comfort.Hour{Start: h.Start, FeelsLikeF: h.FeelsLikeF, PrecipPct: h.PrecipPct, WindMph: h.WindMph})
			}
		}
		hours = hours[i:]
		if start, end := limits.Best(judged); start < end {
			found = append(found, newOuting(usable[start:end], limits.Issues(judged[start:end])))
		}
	}
	return found
}

// newOuting sums up a stretch of at least one hour.
func newOuting(hours []Hour, issues []string) Outing {
	first, last := hours[0], hours[len(hours)-1]
	o := Outing{
		Start:      first.Start,
		End:        last.Start.Add(time.Hour),
		FeelsLowF:  first.FeelsLikeF,
		FeelsHighF: first.FeelsLikeF,
		Issues:     issues,
	}
	for _, h := range hours {
		o.FeelsLowF = min(o.FeelsLowF, h.FeelsLikeF)
		o.FeelsHighF = max(o.FeelsHighF, h.FeelsLikeF)
		o.PrecipPct = max(o.PrecipPct, h.PrecipPct)
		o.WindMph = max(o.WindMph, h.WindMph)
	}
	return o
}

// verdict is "Comfortable", or what is wrong: "Too cold, too windy".
func (o Outing) verdict() string {
	if len(o.Issues) == 0 {
		return "Comfortable"
	}
	return CapitalizeFirst(strings.Join(o.Issues, ", "))
}

// OutsideReport prints the best time to be outside on each day of the forecast.
func OutsideReport(r *Renderer, m Model) {
	fmt.Fprintln(r.Out, r.Title("Best Time Outside"))
	if len(m.Outings) == 0 {
		fmt.Fprintln(r.Out, "No stretch in the forecast is long enough.")
	} else {
		cols := []Column{{Name: "Day"}, {Name: "Best"}, {Name: "Feels", Unit: temperatureUnit}, {Name: "Precip", Unit: percentUnit}, {Name: "Wind", Unit: windSpeedUnit}, {Name: "Verdict"}}
		rows := make([][]string, 0, len(m.Outings))
		for _, o := range m.Outings {
			feels := fmt.Sprintf("%.0f", o.FeelsLowF)
			if o.FeelsHighF != o.FeelsLowF {
				feels += fmt.Sprintf(" to %.0f", o.FeelsHighF)
			}
			rows = append(rows, []string{
				o.Start.Format("Mon"),
				clockRange(o.Start, o.End),
				feels,
				fmt.Sprintf("%.0f", o.PrecipPct),
				fmt.Sprintf("%.0f", o.WindMph),
				o.verdict(),
			})
		}
		NewLayout(cols, rows, r.Width).Write(r.Out)
	}
	fmt.Fprintln(r.Out)
	fmt.Fprintln(r.Out, strings.Join(r.WrapText(limitsLine(m.Comfort), r.Width), "\n"))
}

// limitsLine says what the verdicts are judged against.
func limitsLine(l comfort.Limits) string {
	line := fmt.Sprintf("Comfortable: feels like %.0f to %.0f%s, wind up to %.0f %s, precip up to %.0f%s",
		l.FeelsLowF, l.FeelsHighF, temperatureUnit, l.WindMaxMph, windSpeedUnit, l.PrecipMax, percentUnit)
	if l.Daylight {
		line += ", in daylight"
	}
	return line + "."
}

// OutingJSON is one day's best stretch to be outside.
type OutingJSON struct {
	Start       string   `json:"start"`
	End         string   `json:"end"`
	Comfortable bool     `json:"comfortable"`
	Issues      []string `json:"issues"`
	FeelsLowF   float64  `json:"feels_like_low_f"`
	FeelsHighF  float64  `json:"feels_like_high_f"`
	PrecipPct   float64  `json:"precip_pct"`
	WindMph     float64  `json:"wind_mph"`
}

// OutsideData is the outside report's data for -json.
func OutsideData(m Model) map[string]any {
	windows := []OutingJSON{}
	for _, o := range m.Outings {
		windows = append(windows, OutingJSON{
			Start: o.Start.Format(time.RFC3339), End: o.End.Format(time.RFC3339),
			Comfortable: len(o.Issues) == 0, Issues: o.Issues,
			FeelsLowF: o.FeelsLowF, FeelsHighF: o.FeelsHighF, PrecipPct: o.PrecipPct, WindMph: o.WindMph,
		})
	}
	return map[string]any{"windows": windows}
}
