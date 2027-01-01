package report

import (
	"fmt"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/comfort"
	"github.com/jeff-bruemmer/vaporwair/src/sun"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// Settings are the choices a run makes about what its reports show.
type Settings struct {
	Hours   HourRange
	Comfort comfort.Limits
}

// DefaultSettings are the settings when the command line and config say nothing.
func DefaultSettings() Settings { return Settings{Comfort: comfort.Defaults()} }

// Model is one run's forecast resolved once: the hour in progress, the days and hours
// each report shows, the outfit window, air quality, and alerts. Text and JSON read the
// same values, so neither adapter chooses what a fact means.
type Model struct {
	Now     time.Time
	Today   *Day
	Days    []Day
	Current Hour
	// Observed is the station reading Current is based on, or nil when Current is the
	// forecast for this hour.
	Observed *Observed
	// Forecast is every hour from the one in progress.
	Forecast []Hour
	Next     []Hour
	// Hourly is what the hourly report shows. HourlyDay is the date it was asked for, or
	// nil when it was asked for a count of hours.
	Hourly    []Hour
	HourlyDay *time.Time

	Outfit           ClothingRecommendation
	OutfitLowF       float64
	OutfitHighF      float64
	OutfitHours      []Hour
	OutfitPrecip     float64
	OutfitPrecipType string

	// Comfort is what Outings are judged against.
	Comfort comfort.Limits
	Outings []Outing

	Air       []AirRow
	AQI       *AQI
	AirStatus string

	Alerts            []Alert
	AlertsUnavailable bool
}

// Alert is one active NWS alert. A zero Onset or Ends means NOAA gave none.
type Alert struct {
	Title, Description string
	Onset, Ends        time.Time
}

// Observed says which station measured the current conditions, and when.
type Observed struct {
	Station string
	At      time.Time
}

// Day is one daily period with the values both reports show. High is nil for a night
// period, which has no daytime high. Missing NOAA values stay nil.
type Day struct {
	Point        weather.DataPoint
	Start        time.Time
	Night        bool
	High         *float64
	Low          float64
	PrecipPct    float64
	HumidityPct  float64
	WindMph      float64
	GustMph      *float64
	WindDir      string
	DewpointF    *float64
	PressureInHg *float64
	VisibilityMi *float64
	// Overnight is the night after a daytime period, or nil when there is none.
	Overnight *Day
	// Sun is nil when the sun does not rise or set that date, or the place is unknown.
	Sun *Daylight
}

// Daylight is one date's sunrise and sunset.
type Daylight struct {
	Rise, Set time.Time
}

// String is the daylight hours, e.g. "06:55-18:24".
func (d Daylight) String() string { return clockRange(d.Rise, d.Set) }

// Hour is one hourly forecast with rounded temperatures and wind, and nil where NOAA
// reported no dewpoint or gust.
type Hour struct {
	Point       weather.DataPoint
	Start       time.Time
	TempF       float64
	FeelsLikeF  float64
	DewpointF   *float64
	PrecipPct   float64
	HumidityPct float64
	WindMph     float64
	GustMph     *float64
	WindDir     string
}

// AirRow is one pollutant forecast for one day. AQI is nil until AirNow publishes it.
type AirRow struct {
	Date      string
	Pollutant string
	AQI       *int
	Category  string
}

// AQI is today's highest numeric air quality forecast.
type AQI struct {
	Value     int
	Pollutant string
	Category  string
}

// Build is BuildWith the default settings.
func Build(w weather.Forecast, a []air.Forecast, fm Formatter) Model {
	return BuildWith(w, a, fm, DefaultSettings())
}

// BuildWith resolves a forecast into the model the text and JSON adapters both read. It
// asks the formatter for the time once and for the formatting it applies.
func BuildWith(w weather.Forecast, a []air.Forecast, fm Formatter, s Settings) Model {
	now := fm.Now()
	win := NewWindow(w, now)
	m := Model{Now: now, Comfort: s.Comfort}

	current := win.Current()
	if w.Observed.Current(now) {
		current = w.Observed.Over(current)
		m.Observed = &Observed{Station: w.Observed.Station, At: fm.Time(w.Observed.Time)}
	}
	m.Current = newHour(fm, current)
	for _, h := range win.FromCurrent() {
		m.Forecast = append(m.Forecast, newHour(fm, h))
	}
	m.Hourly, m.HourlyDay = s.Hours.resolve(m.Forecast, now)
	for _, h := range win.Upcoming(DefaultMaxHours) {
		m.Next = append(m.Next, newHour(fm, h))
	}
	for _, d := range Limit(w.Daily.Data, 7) {
		day := newDay(fm, d)
		day.Sun = daylightOn(w, day.Start)
		m.Days = append(m.Days, day)
	}
	if len(m.Days) > 0 {
		today := m.Days[0]
		m.Today = &today
	}

	// Dress for what the station measures now, then the forecast. The hourly report stays
	// the forecast throughout.
	outfitWin := win.withCurrent(current)
	m.Outfit = clothingRecommendation(fm, outfitWin, w, a)
	m.OutfitLowF = fm.Round(m.Outfit.Coldest)
	m.OutfitHighF = fm.Round(m.Outfit.Warmest)
	outfitRaw := outfitWin.Until(m.Outfit.Until)
	for _, h := range outfitRaw {
		m.OutfitHours = append(m.OutfitHours, newHour(fm, h))
	}
	m.OutfitPrecip, m.OutfitPrecipType = windowPrecip(fm, w, outfitRaw)

	m.Outings = outings(w, m.Forecast, s.Comfort)

	for _, f := range a {
		row := AirRow{Date: f.DateForecast, Pollutant: f.ParameterName, Category: f.Category.Name}
		if f.AQI >= 0 {
			aqi := f.AQI
			row.AQI = &aqi
		}
		m.Air = append(m.Air, row)
	}
	if aqi, pollutant, category := GetHighestAQIForToday(a, now); aqi >= 0 {
		m.AQI = &AQI{Value: aqi, Pollutant: pollutant, Category: category}
	}
	m.AirStatus = airQualityStatus(a, now)

	for _, a := range w.Alerts {
		m.Alerts = append(m.Alerts, Alert{
			Title:       a.Title,
			Description: a.Description,
			Onset:       unixOrZero(a.Time, now.Location()),
			Ends:        unixOrZero(a.Ends, now.Location()),
		})
	}
	m.AlertsUnavailable = w.AlertsUnavailable
	return m
}

// WindString formats the hour's wind from the model's rounded speed, direction, and gust.
func (h Hour) WindString(withFrom bool) string {
	return windString(h.WindMph, h.WindDir, h.GustMph, withFrom)
}

// WindString formats the day's wind from the model's rounded speed, direction, and gust.
func (d Day) WindString(withFrom bool) string {
	return windString(d.WindMph, d.WindDir, d.GustMph, withFrom)
}

func windString(speed float64, dir string, gust *float64, withFrom bool) string {
	if withFrom {
		dir = "from " + dir
	}
	s := fmt.Sprintf("%.0f %s %s", speed, windSpeedUnit, dir)
	if gust != nil {
		s += fmt.Sprintf(" (gusts %.0f)", *gust)
	}
	return s
}

// airQualityStatus explains a missing AQI: a category without a number yet, or no data.
func airQualityStatus(a []air.Forecast, now time.Time) string {
	if len(a) == 0 {
		return "unavailable"
	}
	for _, measurement := range airOn(a, now) {
		if measurement.Category.Name != "" {
			return AQICategory(measurement.Category.Name) + " (numeric forecast pending)"
		}
	}
	return "forecast not yet available"
}

// hasCoordinates reports whether the forecast says where it is for. 0, 0 is open ocean.
func hasCoordinates(w weather.Forecast) bool { return w.Latitude != 0 || w.Longitude != 0 }

// daylightOn returns the sunrise and sunset on date at the forecast's coordinates.
func daylightOn(w weather.Forecast, date time.Time) *Daylight {
	if !hasCoordinates(w) {
		return nil
	}
	rise, set, ok := sun.Times(w.Latitude, w.Longitude, date)
	if !ok {
		return nil
	}
	return &Daylight{Rise: rise, Set: set}
}

// hourInDaylight reports whether the hour from start is light at the forecast's
// coordinates. An hour is judged by its middle, so one that is mostly light counts. When
// the place is unknown it is true.
func hourInDaylight(w weather.Forecast, start time.Time) bool {
	return !hasCoordinates(w) || sun.IsUp(w.Latitude, w.Longitude, start.Add(30*time.Minute))
}

func newHour(f Formatter, p weather.DataPoint) Hour {
	return Hour{
		Point:       p,
		Start:       f.Time(p.Time),
		TempF:       f.Round(p.Temperature),
		FeelsLikeF:  f.Round(p.ApparentTemperature),
		DewpointF:   rounded(p.DewPoint, 0),
		PrecipPct:   f.Round(f.ToPercent(p.PrecipProbability)),
		HumidityPct: f.Round(f.ToPercent(p.Humidity)),
		WindMph:     f.Round(p.WindSpeed),
		GustMph:     reported(p.WindGust, 0),
		WindDir:     DegreesToCardinal(p.WindBearing),
	}
}

func newDay(f Formatter, p weather.DataPoint) Day {
	d := Day{
		Point:        p,
		Start:        f.Time(p.Time),
		Night:        !p.HasDaytimeHigh(),
		Low:          f.Round(p.TemperatureMin),
		PrecipPct:    f.Round(f.ToPercent(p.PrecipProbability)),
		HumidityPct:  f.Round(f.ToPercent(p.Humidity)),
		WindMph:      f.Round(p.WindSpeed),
		GustMph:      reported(p.WindGust, 0),
		WindDir:      DegreesToCardinal(p.WindBearing),
		DewpointF:    rounded(p.DewPoint, 0),
		PressureInHg: reported(p.Pressure, 2),
		VisibilityMi: rounded(p.Visibility, 1),
	}
	if high, ok := p.DayHigh(); ok {
		d.High = rounded(&high, 0)
	}
	if p.Overnight != nil {
		night := newDay(f, *p.Overnight)
		d.Overnight = &night
	}
	return d
}

// reported returns v rounded to places decimals, or nil for 0, which stands for "not
// reported" in fields where 0 is not a useful reading. Fields where zero is a real
// reading (dewpoint, visibility) use pointers and rounded instead.
func reported(v float64, places int) *float64 {
	if v == 0 {
		return nil
	}
	return rounded(&v, places)
}

// rounded returns v rounded to places decimals, keeping nil.
func rounded(v *float64, places int) *float64 {
	if v == nil {
		return nil
	}
	r := round(*v, places)
	return &r
}
