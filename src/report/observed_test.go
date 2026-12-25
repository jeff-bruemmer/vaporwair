package report

import (
	"strings"
	"testing"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// Current conditions are measured when a recent reading exists, else forecast. The
// hourly table always stays the forecast.
func TestCurrentConditionsUseObservation(t *testing.T) {
	now := at(19, 11)
	w := eveningForecast()
	forecast := Build(w, nil, testFormatter(now))

	w.Observed = &weather.Observation{Station: "KBTV", Time: float64(now.Add(-17 * time.Minute).Unix()), Temperature: 63}
	m := Build(w, nil, testFormatter(now))
	if m.Current.TempF != 63 || m.Forecast[0].TempF != forecast.Forecast[0].TempF {
		t.Errorf("current %.0f, first hour %.0f; want 63 and the forecast", m.Current.TempF, m.Forecast[0].TempF)
	}
	out := captureAt(t, now, func(r *Renderer) { InsightsReport(r, m) })
	if !strings.Contains(out, "KBTV at 18:54") {
		t.Errorf("insights does not name the station:\n%s", out)
	}
	if got := SummaryData(m)["observed"].(*ObservedJSON); got == nil || got.Station != "KBTV" {
		t.Errorf("JSON observed = %+v", got)
	}

	w.Observed.Time = float64(now.Add(-3 * time.Hour).Unix())
	if m := Build(w, nil, testFormatter(now)); m.Observed != nil || m.Current.TempF != forecast.Current.TempF {
		t.Errorf("an old reading was used: %+v", m.Observed)
	}
}
