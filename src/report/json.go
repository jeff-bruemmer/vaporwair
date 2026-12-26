package report

import (
	"time"
)

// JSON output for -json. Each report's data function returns the same objects its text
// shows, under keys shared by every report. Key names carry their units, so a number's
// meaning is never a guess. Scripts depend on these shapes: add keys, never rename them.

// HourJSON is one hour of the hourly forecast.
type HourJSON struct {
	Time        string   `json:"time"`
	TempF       float64  `json:"temp_f"`
	FeelsLikeF  float64  `json:"feels_like_f"`
	DewpointF   *float64 `json:"dewpoint_f"`
	PrecipPct   float64  `json:"precip_pct"`
	PrecipType  string   `json:"precip_type"`
	HumidityPct float64  `json:"humidity_pct"`
	WindMph     float64  `json:"wind_mph"`
	GustMph     *float64 `json:"gust_mph"`
	WindDir     string   `json:"wind_dir"`
	Conditions  string   `json:"conditions"`
}

// DayJSON is one daily period. A night period has no daytime high.
type DayJSON struct {
	Name         string   `json:"name"`
	Start        string   `json:"start"`
	Night        bool     `json:"night"`
	LowF         float64  `json:"low_f"`
	HighF        *float64 `json:"high_f"`
	PrecipPct    float64  `json:"precip_pct"`
	PrecipType   string   `json:"precip_type"`
	WindMph      float64  `json:"wind_mph"`
	GustMph      *float64 `json:"gust_mph"`
	WindDir      string   `json:"wind_dir"`
	Conditions   string   `json:"conditions"`
	Forecast     string   `json:"forecast"`
	PressureInHg *float64 `json:"pressure_inhg"`
	VisibilityMi *float64 `json:"visibility_mi"`
	Sunrise      *string  `json:"sunrise"`
	Sunset       *string  `json:"sunset"`
	// Overnight is the night after a daytime period; the fields above are the day's alone,
	// except low_f, which is the night's.
	Overnight *OvernightJSON `json:"overnight"`
}

// OvernightJSON is the night that follows a daytime period.
type OvernightJSON struct {
	Name       string   `json:"name"`
	PrecipPct  float64  `json:"precip_pct"`
	PrecipType string   `json:"precip_type"`
	WindMph    float64  `json:"wind_mph"`
	GustMph    *float64 `json:"gust_mph"`
	WindDir    string   `json:"wind_dir"`
	Conditions string   `json:"conditions"`
	Forecast   string   `json:"forecast"`
}

// AlertJSON is one active NWS alert.
type AlertJSON struct {
	Event       string  `json:"event"`
	Onset       *string `json:"onset"`
	Ends        *string `json:"ends"`
	Description string  `json:"description"`
}

// AirJSON is one pollutant's forecast for one day. AQI is null until AirNow publishes it.
type AirJSON struct {
	Date      string `json:"date"`
	Pollutant string `json:"pollutant"`
	AQI       *int   `json:"aqi"`
	Category  string `json:"category"`
}

// ObservedJSON is the station reading "now" is based on. It is null when "now" is the
// forecast for this hour.
type ObservedJSON struct {
	Station string `json:"station"`
	Time    string `json:"time"`
}

// AQITodayJSON is today's highest AQI.
type AQITodayJSON struct {
	AQI       int    `json:"aqi"`
	Pollutant string `json:"pollutant"`
	Category  string `json:"category"`
}

// OutfitJSON is the clothing recommendation: the outfit is for the coldest it will feel
// before Until.
type OutfitJSON struct {
	Outfit        string   `json:"outfit"`
	FeelsLikeLowF float64  `json:"feels_like_low_f"`
	FeelsLikeAt   *string  `json:"feels_like_low_at"`
	HighF         float64  `json:"high_f"`
	Until         string   `json:"until"`
	Accessories   []string `json:"accessories"`
	Tips          []string `json:"tips"`
}

// InsightsData is the insights report's data for -json.
func InsightsData(m Model) map[string]any {
	return map[string]any{
		"now":       hourJSON(m.Current),
		"observed":  observedJSON(m),
		"today":     todayJSON(m),
		"outfit":    outfitFrom(m),
		"hours":     hoursJSON(m.Next),
		"alerts":    alertsJSON(m),
		"aqi_today": aqiTodayJSON(m),
	}
}

// SummaryData is the summary report's data for -json.
func SummaryData(m Model) map[string]any {
	return map[string]any{
		"now":       hourJSON(m.Current),
		"observed":  observedJSON(m),
		"today":     todayJSON(m),
		"outfit":    outfitFrom(m),
		"alerts":    alertsJSON(m),
		"aqi_today": aqiTodayJSON(m),
	}
}

// HourlyData is the hourly report's data for -json.
func HourlyData(m Model) map[string]any {
	return map[string]any{"hours": hoursJSON(m.Hourly)}
}

// DaysData is the week and daily reports' data for -json.
func DaysData(m Model) map[string]any {
	days := []DayJSON{}
	for _, d := range m.Days {
		days = append(days, dayJSON(d))
	}
	return map[string]any{"days": days}
}

// AlertsData is the alerts report's data for -json.
func AlertsData(m Model) map[string]any {
	return map[string]any{"alerts": alertsJSON(m)}
}

// AirData is the air quality report's data for -json.
func AirData(m Model) map[string]any {
	rows := []AirJSON{}
	for _, f := range m.Air {
		rows = append(rows, AirJSON{Date: f.Date, Pollutant: f.Pollutant, AQI: f.AQI, Category: f.Category})
	}
	return map[string]any{"air": rows}
}

// ClothingData is the clothing report's data for -json: the outfit and the hours it covers.
func ClothingData(m Model) map[string]any {
	return map[string]any{
		"outfit": outfitFrom(m),
		"hours":  hoursJSON(m.OutfitHours),
	}
}

func observedJSON(m Model) *ObservedJSON {
	if m.Observed == nil {
		return nil
	}
	return &ObservedJSON{Station: m.Observed.Station, Time: m.Observed.At.Format(time.RFC3339)}
}

// todayJSON is the first daily period, or nil when there is none.
func todayJSON(m Model) *DayJSON {
	if m.Today == nil {
		return nil
	}
	d := dayJSON(*m.Today)
	return &d
}

func hoursJSON(hours []Hour) []HourJSON {
	out := []HourJSON{}
	for _, h := range hours {
		out = append(out, hourJSON(h))
	}
	return out
}

func hourJSON(h Hour) HourJSON {
	return HourJSON{
		Time:        h.Start.Format(time.RFC3339),
		TempF:       h.TempF,
		FeelsLikeF:  h.FeelsLikeF,
		DewpointF:   h.DewpointF,
		PrecipPct:   h.PrecipPct,
		PrecipType:  h.Point.PrecipType,
		HumidityPct: h.HumidityPct,
		WindMph:     h.WindMph,
		GustMph:     h.GustMph,
		WindDir:     h.WindDir,
		Conditions:  h.Point.Summary,
	}
}

func dayJSON(d Day) DayJSON {
	out := DayJSON{
		Name:         d.Point.PeriodName,
		Start:        d.Start.Format(time.RFC3339),
		Night:        d.Night,
		LowF:         d.Low,
		HighF:        d.High,
		PrecipPct:    d.PrecipPct,
		PrecipType:   d.Point.PrecipType,
		WindMph:      d.WindMph,
		GustMph:      d.GustMph,
		WindDir:      d.WindDir,
		Conditions:   d.Point.Summary,
		Forecast:     d.Point.DetailedForecast,
		PressureInHg: d.PressureInHg,
		VisibilityMi: d.VisibilityMi,
	}
	if d.Sun != nil {
		rise, set := d.Sun.Rise.Format(time.RFC3339), d.Sun.Set.Format(time.RFC3339)
		out.Sunrise, out.Sunset = &rise, &set
	}
	if n := d.Overnight; n != nil {
		out.Overnight = &OvernightJSON{
			Name:       n.Point.PeriodName,
			PrecipPct:  n.PrecipPct,
			PrecipType: n.Point.PrecipType,
			WindMph:    n.WindMph,
			GustMph:    n.GustMph,
			WindDir:    n.WindDir,
			Conditions: n.Point.Summary,
			Forecast:   n.Point.DetailedForecast,
		}
	}
	return out
}

// alertsJSON is null when the alerts request failed, so a script can tell "could not
// check" from none active, which is [].
func alertsJSON(m Model) []AlertJSON {
	if m.AlertsUnavailable {
		return nil
	}
	out := []AlertJSON{}
	for _, a := range m.Alerts {
		out = append(out, AlertJSON{
			Event:       a.Title,
			Onset:       optionalTime(a.Onset),
			Ends:        optionalTime(a.Ends),
			Description: a.Description,
		})
	}
	return out
}

// aqiTodayJSON is today's highest AQI, or nil when there is no numeric forecast yet.
func aqiTodayJSON(m Model) *AQITodayJSON {
	if m.AQI == nil {
		return nil
	}
	return &AQITodayJSON{AQI: m.AQI.Value, Pollutant: m.AQI.Pollutant, Category: m.AQI.Category}
}

func outfitFrom(m Model) OutfitJSON {
	out := OutfitJSON{
		Outfit:        m.Outfit.Outfit,
		FeelsLikeLowF: m.OutfitLowF,
		FeelsLikeAt:   optionalTime(unixOrZero(m.Outfit.ColdestAt, m.Now.Location())),
		HighF:         m.OutfitHighF,
		Until:         m.Outfit.Until.Format(time.RFC3339),
		Accessories:   append([]string{}, m.Outfit.Accessories...),
		Tips:          []string{},
	}
	for _, n := range m.Outfit.Notes {
		out.Tips = append(out.Tips, n.Text)
	}
	return out
}

// optionalTime formats a time, or returns nil for the zero time (missing).
func optionalTime(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.Format(time.RFC3339)
	return &s
}
