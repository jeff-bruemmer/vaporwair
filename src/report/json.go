package report

import (
	"math"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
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
}

// AlertJSON is one active NWS alert.
type AlertJSON struct {
	Event       string  `json:"event"`
	Onset       *string `json:"onset"`
	Expires     *string `json:"expires"`
	Description string  `json:"description"`
}

// AirJSON is one pollutant's forecast for one day. AQI is null until AirNow publishes it.
type AirJSON struct {
	Date      string `json:"date"`
	Pollutant string `json:"pollutant"`
	AQI       *int   `json:"aqi"`
	Category  string `json:"category"`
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
func InsightsData(r *Renderer, w weather.Forecast, a []air.Forecast) map[string]any {
	return map[string]any{
		"now":       nowJSON(r, w),
		"today":     todayJSON(r, w),
		"outfit":    outfitJSON(r, w, a),
		"hours":     hoursJSON(r, NewWindow(w, r.Now()).Upcoming(DefaultMaxHours)),
		"alerts":    alertsJSON(w),
		"aqi_today": aqiTodayJSON(a),
	}
}

// SummaryData is the summary report's data for -json.
func SummaryData(r *Renderer, w weather.Forecast, a []air.Forecast) map[string]any {
	return map[string]any{
		"now":       nowJSON(r, w),
		"today":     todayJSON(r, w),
		"outfit":    outfitJSON(r, w, a),
		"alerts":    alertsJSON(w),
		"aqi_today": aqiTodayJSON(a),
	}
}

// HourlyData is the hourly report's data for -json.
func HourlyData(r *Renderer, w weather.Forecast, a []air.Forecast) map[string]any {
	return map[string]any{"hours": hoursJSON(r, r.LimitData(NewWindow(w, r.Now()).FromCurrent(), DefaultHourlyLimit))}
}

// DaysData is the week and daily reports' data for -json.
func DaysData(r *Renderer, w weather.Forecast, a []air.Forecast) map[string]any {
	days := []DayJSON{}
	for _, d := range r.LimitData(w.Daily.Data, 7) {
		days = append(days, dayJSON(r, d))
	}
	return map[string]any{"days": days}
}

// AlertsData is the alerts report's data for -json.
func AlertsData(r *Renderer, w weather.Forecast, a []air.Forecast) map[string]any {
	return map[string]any{"alerts": alertsJSON(w)}
}

// AirData is the air quality report's data for -json.
func AirData(r *Renderer, w weather.Forecast, a []air.Forecast) map[string]any {
	rows := []AirJSON{}
	for _, f := range a {
		row := AirJSON{Date: f.DateForecast, Pollutant: f.ParameterName, Category: f.Category.Name}
		if f.AQI >= 0 {
			row.AQI = &f.AQI
		}
		rows = append(rows, row)
	}
	return map[string]any{"air": rows}
}

// ClothingData is the clothing report's data for -json: the outfit and the hours it covers.
func ClothingData(r *Renderer, w weather.Forecast, a []air.Forecast) map[string]any {
	rec := GetClothingRecommendation(r, w, a)
	return map[string]any{
		"outfit": outfitFrom(r, rec),
		"hours":  hoursJSON(r, NewWindow(w, r.Now()).Until(rec.Until)),
	}
}

func nowJSON(r *Renderer, w weather.Forecast) HourJSON {
	return hourJSON(r, NewWindow(w, r.Now()).Current())
}

// todayJSON is the first daily period, or nil when there is none.
func todayJSON(r *Renderer, w weather.Forecast) *DayJSON {
	if len(w.Daily.Data) == 0 {
		return nil
	}
	d := dayJSON(r, w.Daily.Data[0])
	return &d
}

func hoursJSON(r *Renderer, hours []weather.DataPoint) []HourJSON {
	out := []HourJSON{}
	for _, h := range hours {
		out = append(out, hourJSON(r, h))
	}
	return out
}

func hourJSON(r *Renderer, h weather.DataPoint) HourJSON {
	return HourJSON{
		Time:        unixRFC3339(h.Time),
		TempF:       r.Round(h.Temperature),
		FeelsLikeF:  r.Round(h.ApparentTemperature),
		DewpointF:   reported(h.DewPoint, 0), // 0 means NOAA sent none; see dailyFields
		PrecipPct:   r.Round(r.ToPercent(h.PrecipProbability)),
		PrecipType:  h.PrecipType,
		HumidityPct: r.Round(r.ToPercent(h.Humidity)),
		WindMph:     r.Round(h.WindSpeed),
		GustMph:     reported(h.WindGust, 0),
		WindDir:     DegreesToCardinal(h.WindBearing),
		Conditions:  h.Summary,
	}
}

func dayJSON(r *Renderer, d weather.DataPoint) DayJSON {
	day := DayJSON{
		Name:         d.PeriodName,
		Start:        unixRFC3339(d.Time),
		Night:        !d.HasDaytimeHigh(),
		LowF:         r.Round(d.DayLow()),
		PrecipPct:    r.Round(r.ToPercent(d.PrecipProbability)),
		PrecipType:   d.PrecipType,
		WindMph:      r.Round(d.WindSpeed),
		GustMph:      reported(d.WindGust, 0),
		WindDir:      DegreesToCardinal(d.WindBearing),
		Conditions:   d.Summary,
		Forecast:     d.DetailedForecast,
		PressureInHg: reported(d.Pressure, 2),
		VisibilityMi: reported(d.Visibility, 1),
	}
	if high, ok := d.DayHigh(); ok {
		rounded := r.Round(high)
		day.HighF = &rounded
	}
	return day
}

// alertsJSON is null when the alerts request failed, so a script can tell "could not
// check" from none active, which is [].
func alertsJSON(w weather.Forecast) []AlertJSON {
	if w.AlertsUnavailable {
		return nil
	}
	out := []AlertJSON{}
	for _, a := range w.Alerts {
		out = append(out, AlertJSON{
			Event:       a.Title,
			Onset:       optionalTime(a.Time),
			Expires:     optionalTime(a.Expires),
			Description: a.Description,
		})
	}
	return out
}

// aqiTodayJSON is today's highest AQI, or nil when there is no numeric forecast yet.
func aqiTodayJSON(a []air.Forecast) *AQITodayJSON {
	aqi, pollutant, category := GetHighestAQIForToday(a)
	if aqi < 0 {
		return nil
	}
	return &AQITodayJSON{AQI: aqi, Pollutant: pollutant, Category: category}
}

func outfitJSON(r *Renderer, w weather.Forecast, a []air.Forecast) OutfitJSON {
	return outfitFrom(r, GetClothingRecommendation(r, w, a))
}

func outfitFrom(r *Renderer, rec ClothingRecommendation) OutfitJSON {
	out := OutfitJSON{
		Outfit:        rec.Outfit,
		FeelsLikeLowF: r.Round(rec.Coldest),
		FeelsLikeAt:   optionalTime(rec.ColdestAt),
		HighF:         r.Round(rec.Warmest),
		Until:         rec.Until.Format(time.RFC3339),
		Accessories:   append([]string{}, rec.Accessories...),
		Tips:          []string{},
	}
	for _, n := range rec.Notes {
		out.Tips = append(out.Tips, n.Text)
	}
	return out
}

func unixRFC3339(t float64) string {
	return time.Unix(int64(t), 0).Format(time.RFC3339)
}

// optionalTime formats a Unix time, or returns nil for 0 (missing).
func optionalTime(t float64) *string {
	if t <= 0 {
		return nil
	}
	s := unixRFC3339(t)
	return &s
}

// reported returns v rounded to places decimals, or nil for 0, which NOAA's data
// uses for "not reported".
func reported(v float64, places int) *float64 {
	if v == 0 {
		return nil
	}
	p := math.Pow10(places)
	r := math.Round(v*p) / p
	return &r
}
