// This package contains the data structures and utilities for retrieving weather forecasts
// from the NOAA National Weather Service API.
package weather

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/dialer"
	"github.com/jeff-bruemmer/vaporwair/src/geolocation"
)

// DataPoint represents a weather data point for a specific time.
// Fields are populated from NOAA National Weather Service API data.
type DataPoint struct {
	Time                float64  `json:"time"`
	PeriodName          string   `json:"periodName"` // Human-readable period label: "This Afternoon", "Tonight", "Monday", etc.
	Summary             string   `json:"summary"`
	PrecipProbability   float64  `json:"precipProbability"`
	PrecipType          string   `json:"precipType"`
	Temperature         float64  `json:"temperature"`
	TemperatureMin      float64  `json:"temperatureMin"`
	TemperatureMax      float64  `json:"temperatureMax"`
	TemperatureTrend    string   `json:"temperatureTrend"`    // "rising", "falling", "steady"
	ApparentTemperature float64  `json:"apparentTemperature"` // Heat index or wind chill
	DewPoint            *float64 `json:"dewPoint,omitempty"`  // nil when not reported; 0F is a real reading
	WindSpeed           float64  `json:"windSpeed"`
	WindGust            float64  `json:"windGust"`
	WindBearing         float64  `json:"windBearing"`          // Degrees (0-360)
	Humidity            float64  `json:"humidity"`             // 0.0 to 1.0
	Pressure            float64  `json:"pressure"`             // Inches of mercury
	Visibility          *float64 `json:"visibility,omitempty"` // Miles; nil when not reported, 0 is dense fog
	DetailedForecast    string   `json:"detailedForecast"`
	// Night marks an overnight daily period (NOAA's isDaytime is false). It has no daytime high.
	Night bool `json:"night,omitempty"`
	// End is when a daily period is over, in Unix seconds, or 0 when unknown.
	End float64 `json:"end,omitempty"`
	// Overnight is the night that follows a daytime period, or nil when there is none.
	Overnight *DataPoint `json:"overnight,omitempty"`
}

// HasDaytimeHigh reports whether a daily period has a daytime high. A night period does
// not: NOAA's temperature for it is the overnight low. Forecasts cached before Night was
// recorded fall back to the period name ("Tonight", "Overnight", "Monday Night").
func (d DataPoint) HasDaytimeHigh() bool {
	name := d.PeriodName
	return !d.Night && name != "Tonight" && name != "Overnight" && !strings.HasSuffix(name, " Night")
}

// DayHigh returns the daytime high and true, or 0 and false for a night period.
func (d DataPoint) DayHigh() (float64, bool) {
	if !d.HasDaytimeHigh() {
		return 0, false
	}
	return d.TemperatureMax, true
}

type DataBlock struct {
	Data []DataPoint `json:"data"`
}

// Alert is one NWS alert. Time is its onset and Ends is when its event ends, both in
// Unix seconds, with 0 for a time NOAA did not give.
type Alert struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Time        float64 `json:"time"`
	Ends        float64 `json:"ends"`
}

// Forecast represents a complete weather forecast with current conditions,
// hourly and daily data, and any active weather alerts.
type Forecast struct {
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Timezone  string    `json:"timezone"`
	Currently DataPoint `json:"currently"`
	// Observed is the nearest station's latest reading, or nil when there is none.
	Observed *Observation `json:"observed,omitempty"`
	Hourly   DataBlock    `json:"hourly"`
	Daily    DataBlock    `json:"daily"`
	Alerts   []Alert      `json:"alerts"`
	// AlertsUnavailable marks a forecast whose alerts request failed, so no alerts
	// means "could not check" rather than "none active".
	AlertsUnavailable bool `json:"alertsUnavailable,omitempty"`
}

// NOAABaseURL is the NWS API root. It is a var so tests can point it at a fake server.
var NOAABaseURL = "https://api.weather.gov"

// noaaTimeout bounds each NOAA request the forecast needs.
const noaaTimeout = 10 * time.Second

// noaaOptionalTimeout bounds the alerts and observation requests, which a forecast can do
// without. The observation takes two in a row, so it still finishes within noaaTimeout.
const noaaOptionalTimeout = 5 * time.Second

// NOAA Alerts API structures
type NOAAAlertResponse struct {
	Features []NOAAAlertFeature `json:"features"`
}

type NOAAAlertFeature struct {
	Properties NOAAAlertProperties `json:"properties"`
}

type NOAAAlertProperties struct {
	Event       string `json:"event"`
	Description string `json:"description"`
	Onset       string `json:"onset"`
	// Expires is when the alert message lapses, which is often before the event is over.
	Expires string `json:"expires"`
	// Ends is when the event is over. NOAA leaves it null for some alerts.
	Ends string `json:"ends"`
}

// NOAA Observation Station structures
type NOAAStationsResponse struct {
	Features []NOAAStationFeature `json:"features"`
}

type NOAAStationFeature struct {
	Properties NOAAStationProperties `json:"properties"`
}

type NOAAStationProperties struct {
	StationIdentifier string `json:"stationIdentifier"`
}

type NOAAObservationResponse struct {
	Properties NOAAObservationProperties `json:"properties"`
}

type NOAAObservationProperties struct {
	StationID          string    `json:"stationId"`
	Timestamp          string    `json:"timestamp"`
	TextDescription    string    `json:"textDescription"`
	Temperature        NOAAValue `json:"temperature"`      // Celsius
	Dewpoint           NOAAValue `json:"dewpoint"`         // Celsius
	RelativeHumidity   NOAAValue `json:"relativeHumidity"` // percent
	WindSpeed          NOAAValue `json:"windSpeed"`        // km/h
	WindGust           NOAAValue `json:"windGust"`         // km/h
	WindDirection      NOAAValue `json:"windDirection"`    // degrees
	BarometricPressure NOAAValue `json:"barometricPressure"`
	Visibility         NOAAValue `json:"visibility"`
}

// NOAA API response structures
type NOAAPointsResponse struct {
	Properties NOAAPointsProperties `json:"properties"`
}

type NOAAPointsProperties struct {
	Forecast            string `json:"forecast"`
	ForecastHourly      string `json:"forecastHourly"`
	ObservationStations string `json:"observationStations"`
	TimeZone            string `json:"timeZone"` // IANA name, e.g. "America/Chicago"
}

type NOAAForecastResponse struct {
	Properties NOAAForecastProperties `json:"properties"`
}

type NOAAForecastProperties struct {
	Periods []NOAAPeriod `json:"periods"`
}

type NOAAPeriod struct {
	Name                       string    `json:"name"`
	StartTime                  string    `json:"startTime"`
	EndTime                    string    `json:"endTime"`
	IsDaytime                  bool      `json:"isDaytime"`
	Temperature                int       `json:"temperature"`
	TemperatureTrend           *string   `json:"temperatureTrend"` // Nullable
	WindSpeed                  string    `json:"windSpeed"`
	WindGust                   *string   `json:"windGust"` // Nullable
	WindDirection              string    `json:"windDirection"`
	ShortForecast              string    `json:"shortForecast"`
	DetailedForecast           string    `json:"detailedForecast"`
	ProbabilityOfPrecipitation NOAAValue `json:"probabilityOfPrecipitation"`
	Dewpoint                   NOAAValue `json:"dewpoint"`
	RelativeHumidity           NOAAValue `json:"relativeHumidity"`
}

type NOAAValue struct {
	Value *float64 `json:"value"` // Pointer to handle null values
}

// heatIndexMinTemp is the temperature (F) from which heat index replaces wind chill.
const heatIndexMinTemp = 80

// heatIndex is the NWS heat index for a temperature in F and a relative humidity in
// percent: https://www.wpc.ncep.noaa.gov/html/heatindex_equation.shtml
func heatIndex(t, rh float64) float64 {
	// The regression does not hold for mild heat, where NWS uses this simpler average.
	simple := (t + 0.5*(t+61+(t-68)*1.2+rh*0.094)) / 2
	if simple < heatIndexMinTemp {
		return simple
	}
	hi := -42.379 + 2.04901523*t + 10.14333127*rh -
		0.22475541*t*rh - 0.00683783*t*t - 0.05481717*rh*rh +
		0.00122874*t*t*rh + 0.00085282*t*rh*rh - 0.00000199*t*t*rh*rh
	switch {
	case rh < 13 && t <= 112:
		hi -= (13 - rh) / 4 * math.Sqrt((17-math.Abs(t-95))/17)
	case rh > 85 && t <= 87:
		hi += (rh - 85) / 10 * (87 - t) / 5
	}
	return hi
}

// calculateApparentTemperature calculates "feels like" temperature based on conditions.
// Uses heat index for hot conditions and wind chill for cold conditions.
func calculateApparentTemperature(temp, humidity, windSpeed float64) float64 {
	// A humidity of 0 means NOAA did not report one.
	if temp >= heatIndexMinTemp && humidity > 0 {
		return heatIndex(temp, humidity*100)
	}

	// For temperatures below 50°F with wind, use wind chill
	if temp <= 50 && windSpeed > 3 {
		// Wind chill formula (valid for temps ≤ 50°F and wind speeds > 3 mph)
		// Uses NWS formula: WC = 35.74 + 0.6215*T - 35.75*(V^0.16) + 0.4275*T*(V^0.16)
		// where T is temperature in °F and V is wind speed in mph
		windPower := math.Pow(windSpeed, 0.16)
		windChill := 35.74 +
			0.6215*temp -
			35.75*windPower +
			0.4275*temp*windPower
		return windChill
	}

	// For moderate conditions, return actual temperature
	return temp
}

// precipTypes maps words in a forecast to a precipitation type. The first row whose words
// all appear wins, so order is priority: ice is the most dangerous and is named even when
// the forecast also has snow, and mixtures come before the types they contain.
var precipTypes = []struct {
	words []string
	kind  string
}{
	{[]string{"freezing rain"}, "freezing rain"},
	{[]string{"freezing drizzle"}, "freezing drizzle"},
	{[]string{"rain", "snow"}, "rain/snow"},
	{[]string{"wintry mix"}, "mix"},
	{[]string{"sleet"}, "sleet"},
	{[]string{"ice pellets"}, "sleet"},
	{[]string{"hail"}, "sleet"},
	{[]string{"snow"}, "snow"},
	{[]string{"flurries"}, "snow"},
	{[]string{"rain"}, "rain"},
	{[]string{"showers"}, "rain"},
	{[]string{"drizzle"}, "rain"},
}

// extractPrecipType determines precipitation type from forecast description, or "" when
// it names none.
func extractPrecipType(forecast string) string {
	lowerForecast := strings.ToLower(forecast)
	missing := func(word string) bool { return !strings.Contains(lowerForecast, word) }
	for _, p := range precipTypes {
		if !slices.ContainsFunc(p.words, missing) {
			return p.kind
		}
	}
	return ""
}

// GetNOAAGridPoint gets the grid coordinates for a given lat/lon from NOAA API.
func GetNOAAGridPoint(c geolocation.Coordinates) (NOAAPointsResponse, error) {
	var points NOAAPointsResponse
	url := fmt.Sprintf("%s/points/%s,%s", NOAABaseURL, c.Latitude, c.Longitude)

	resp, err := dialer.Get(url, noaaTimeout)
	if err != nil {
		return points, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return points, fmt.Errorf("NOAA does not have weather data for coordinates %s, %s (location may be outside US coverage)", c.Latitude, c.Longitude)
	}
	if resp.StatusCode >= 500 {
		return points, fmt.Errorf("NOAA weather service is experiencing issues (status %d) - please try again later", resp.StatusCode)
	}
	if resp.StatusCode != 200 {
		return points, fmt.Errorf("NOAA weather service returned error status %d", resp.StatusCode)
	}

	err = json.NewDecoder(resp.Body).Decode(&points)
	if err != nil {
		return points, fmt.Errorf("failed to parse NOAA grid point response: %w", err)
	}

	return points, nil
}

// GetNOAAForecast retrieves forecast from NOAA API using the forecast URL.
func GetNOAAForecast(forecastURL string) (NOAAForecastResponse, error) {
	var forecast NOAAForecastResponse

	resp, err := dialer.Get(forecastURL, noaaTimeout)
	if err != nil {
		return forecast, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return forecast, fmt.Errorf("NOAA forecast endpoint not found (this may indicate a service change)")
	}
	if resp.StatusCode >= 500 {
		return forecast, fmt.Errorf("NOAA weather service is experiencing issues (status %d) - please try again later", resp.StatusCode)
	}
	if resp.StatusCode != 200 {
		return forecast, fmt.Errorf("NOAA weather service returned error status %d", resp.StatusCode)
	}

	err = json.NewDecoder(resp.Body).Decode(&forecast)
	if err != nil {
		return forecast, fmt.Errorf("failed to parse NOAA forecast response: %w", err)
	}

	if len(forecast.Properties.Periods) == 0 {
		return forecast, fmt.Errorf("NOAA returned empty forecast data")
	}

	return forecast, nil
}

// ConvertNOAAToForecast converts NOAA API response to our Forecast structure.
// The caller sets Timezone and Alerts, which come from other requests. now is the
// moment the forecast is for, so the caller's clock decides which hours remain.
func ConvertNOAAToForecast(dailyForecast NOAAForecastResponse, hourlyForecast NOAAForecastResponse, c geolocation.Coordinates, now time.Time) Forecast {
	var forecast Forecast

	forecast.Latitude = parseFloat(c.Latitude)
	forecast.Longitude = parseFloat(c.Longitude)

	if len(hourlyForecast.Properties.Periods) > 0 {
		forecast.Currently = convertNOAAPeriodToDataPoint(hourlyForecast.Properties.Periods[0])
	}

	forecast.Hourly = convertNOAAPeriodsToDataBlock(hourlyForecast.Properties.Periods)
	forecast.Daily = convertNOAADailyPeriodsToDataBlock(dailyForecast.Properties.Periods)

	// A "Tonight" entry has no daytime high; use the warmest hour of tonight not yet over.
	if periods := dailyForecast.Properties.Periods; len(periods) > 0 && !periods[0].IsDaytime {
		if end, err := time.Parse(time.RFC3339, periods[0].EndTime); err == nil {
			hourStart := float64(now.Add(-time.Hour).Unix())
			for _, h := range forecast.Hourly.Data {
				if h.Time > hourStart && h.Time < float64(end.Unix()) && h.Temperature > forecast.Daily.Data[0].TemperatureMax {
					forecast.Daily.Data[0].TemperatureMax = h.Temperature
				}
			}
		}
	}

	return forecast
}

// convertNOAAPeriodToDataPoint converts one NOAA period, hourly or daily, to a DataPoint.
func convertNOAAPeriodToDataPoint(period NOAAPeriod) DataPoint {
	var dp DataPoint

	dp.Time = unixSeconds(period.StartTime)
	dp.PeriodName = period.Name
	dp.Summary = period.ShortForecast
	dp.DetailedForecast = period.DetailedForecast
	dp.Temperature = float64(period.Temperature)
	dp.TemperatureTrend = getTemperatureTrend(period.TemperatureTrend)

	if period.ProbabilityOfPrecipitation.Value != nil {
		dp.PrecipProbability = *period.ProbabilityOfPrecipitation.Value / 100.0
	}
	dp.PrecipType = extractPrecipType(period.ShortForecast)
	if dp.PrecipType == "" {
		dp.PrecipType = extractPrecipType(period.DetailedForecast)
	}

	dp.WindSpeed = parseWindSpeed(period.WindSpeed)
	dp.WindGust = parseWindGust(period.WindGust)
	dp.WindBearing = parseWindDirection(period.WindDirection)

	// NOAA reports dewpoint in Celsius
	dp.DewPoint = convert(period.Dewpoint, celsiusToFahrenheit)
	if period.RelativeHumidity.Value != nil {
		dp.Humidity = *period.RelativeHumidity.Value / 100.0
	}

	dp.ApparentTemperature = calculateApparentTemperature(dp.Temperature, dp.Humidity, dp.WindSpeed)
	return dp
}

// parseWindSpeed reads "10 mph", or the top of a range such as "10 to 15 mph". Only daily
// periods have ranges, and the wind to plan a day around is the strongest one.
func parseWindSpeed(speed string) float64 {
	if _, top, ok := strings.Cut(speed, " to "); ok {
		return parseFloat(top)
	}
	return parseFloat(speed)
}

// parseWindGust extracts wind gust speed from NOAA wind gust string.
// Returns 0 if no gust data is available.
func parseWindGust(gust *string) float64 {
	if gust == nil {
		return 0
	}
	return parseFloat(*gust)
}

// getTemperatureTrend returns temperature trend string if available.
func getTemperatureTrend(trend *string) string {
	if trend == nil {
		return ""
	}
	return *trend
}

func convertNOAAPeriodsToDataBlock(periods []NOAAPeriod) DataBlock {
	data := make([]DataPoint, 0, len(periods))
	for _, period := range periods {
		data = append(data, convertNOAAPeriodToDataPoint(period))
	}
	return DataBlock{Data: data}
}

func convertNOAADailyPeriodsToDataBlock(periods []NOAAPeriod) DataBlock {
	// Group periods by day (day and night are separate periods).
	// In the evening NOAA's first period is "Tonight"; it becomes its own entry so that
	// Data[0] stays today rather than shifting every day forward by one.
	dailyData := make([]DataPoint, 0)
	start := 0
	if len(periods) > 0 && !periods[0].IsDaytime {
		dailyData = append(dailyData, nightDataPoint(periods[0]))
		start = 1
	}
	// A day whose night is past the end of the forecast has no low, and 0F is a real low,
	// so that day is left out; reports would show it once Tonight is over. A lone day is
	// kept, so Data[0] always exists.
	for i := start; i < len(periods); i += 2 {
		dp := dailyDataPoint(periods[i])
		if i+1 < len(periods) {
			night := nightDataPoint(periods[i+1])
			dp.TemperatureMin = night.TemperatureMin
			dp.Overnight = &night
		} else if len(dailyData) > 0 {
			break
		}
		dailyData = append(dailyData, dp)
	}
	return DataBlock{Data: dailyData}
}

// dailyDataPoint builds a daily DataPoint from one NOAA period. TemperatureMax is the
// period's temperature; the caller sets TemperatureMin from the following night.
func dailyDataPoint(p NOAAPeriod) DataPoint {
	dp := convertNOAAPeriodToDataPoint(p)
	dp.TemperatureMax = dp.Temperature
	dp.Night = !p.IsDaytime
	dp.End = unixSeconds(p.EndTime)
	return dp
}

// nightDataPoint builds a daily DataPoint from a night period, whose temperature is its low.
func nightDataPoint(p NOAAPeriod) DataPoint {
	dp := dailyDataPoint(p)
	dp.TemperatureMin = dp.Temperature
	return dp
}

// parseFloat reads the number at the start of s, or returns 0.
func parseFloat(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}

func parseWindDirection(dir string) float64 {
	directions := map[string]float64{
		"N": 0, "NNE": 22.5, "NE": 45, "ENE": 67.5,
		"E": 90, "ESE": 112.5, "SE": 135, "SSE": 157.5,
		"S": 180, "SSW": 202.5, "SW": 225, "WSW": 247.5,
		"W": 270, "WNW": 292.5, "NW": 315, "NNW": 337.5,
	}
	return directions[dir] // 0 (north) when unknown
}

func celsiusToFahrenheit(c float64) float64 {
	return (c * 9.0 / 5.0) + 32.0
}

// unixSeconds reads an RFC 3339 time as Unix seconds, or returns 0 when s is not one.
func unixSeconds(s string) float64 {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0
	}
	return float64(t.Unix())
}

// alertEnd is when an alert's event ends: NOAA's "ends", or its "expires" when "ends"
// is null. An alert is in effect until then, even after its message has expired.
func alertEnd(p NOAAAlertProperties) float64 {
	return cmp.Or(unixSeconds(p.Ends), unixSeconds(p.Expires))
}

// GetNOAAAlerts retrieves active weather alerts for coordinates. An error means the
// alerts could not be checked, which callers must not report as no alerts. It asks for
// actual alerts only, since NWS also sends test messages.
func GetNOAAAlerts(c geolocation.Coordinates) ([]Alert, error) {
	url := fmt.Sprintf("%s/alerts/active?status=actual&point=%s,%s", NOAABaseURL, c.Latitude, c.Longitude)

	resp, err := dialer.Get(url, noaaOptionalTimeout)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("NOAA alerts returned error status %d", resp.StatusCode)
	}
	var alertResp NOAAAlertResponse
	if err := json.NewDecoder(resp.Body).Decode(&alertResp); err != nil {
		return nil, fmt.Errorf("failed to parse NOAA alerts response: %w", err)
	}

	alerts := make([]Alert, 0)
	for _, feature := range alertResp.Features {
		props := feature.Properties

		alerts = append(alerts, Alert{
			Title:       props.Event,
			Description: props.Description,
			Time:        unixSeconds(props.Onset),
			Ends:        alertEnd(props),
		})
	}
	return alerts, nil
}

// GetNOAAObservation retrieves the nearest station's latest observation.
func GetNOAAObservation(stationsURL string) (NOAAObservationProperties, error) {
	var obsProps NOAAObservationProperties

	resp, err := dialer.Get(stationsURL, noaaOptionalTimeout)
	if err != nil {
		return obsProps, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return obsProps, fmt.Errorf("observation stations endpoint returned status %d", resp.StatusCode)
	}

	var stations NOAAStationsResponse
	err = json.NewDecoder(resp.Body).Decode(&stations)
	if err != nil {
		return obsProps, err
	}

	if len(stations.Features) == 0 {
		return obsProps, fmt.Errorf("no observation stations found")
	}

	// Get observations from the first (nearest) station
	stationID := stations.Features[0].Properties.StationIdentifier
	obsURL := fmt.Sprintf("%s/stations/%s/observations/latest", NOAABaseURL, stationID)

	resp, err = dialer.Get(obsURL, noaaOptionalTimeout)
	if err != nil {
		return obsProps, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return obsProps, fmt.Errorf("observation endpoint returned status %d", resp.StatusCode)
	}

	var observation NOAAObservationResponse
	err = json.NewDecoder(resp.Body).Decode(&observation)
	if err != nil {
		return obsProps, err
	}

	observation.Properties.StationID = stationID
	return observation.Properties, nil
}

// GetNOAAWeatherForecast is the main function to get weather forecast from NOAA API.
// now is the moment the forecast is for.
func GetNOAAWeatherForecast(c geolocation.Coordinates, now time.Time) (Forecast, error) {
	points, err := GetNOAAGridPoint(c)
	if err != nil {
		return Forecast{}, err
	}

	// The rest only need the grid point, so they run at once.
	var (
		wg                             sync.WaitGroup
		dailyForecast, hourlyForecast  NOAAForecastResponse
		dailyErr, hourlyErr, alertsErr error
		alerts                         []Alert
		observation                    NOAAObservationProperties
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		dailyForecast, dailyErr = GetNOAAForecast(points.Properties.Forecast)
	}()
	go func() {
		defer wg.Done()
		hourlyForecast, hourlyErr = GetNOAAForecast(points.Properties.ForecastHourly)
	}()
	go func() {
		// Alerts are optional: a failure is flagged on the forecast, not returned
		defer wg.Done()
		alerts, alertsErr = GetNOAAAlerts(c)
	}()
	go func() {
		// The observation is optional
		defer wg.Done()
		if points.Properties.ObservationStations != "" {
			observation, _ = GetNOAAObservation(points.Properties.ObservationStations)
		}
	}()
	wg.Wait()
	if err := cmp.Or(dailyErr, hourlyErr); err != nil {
		return Forecast{}, err
	}

	forecast := ConvertNOAAToForecast(dailyForecast, hourlyForecast, c, now)
	forecast.Timezone = points.Properties.TimeZone
	forecast.Alerts = alerts
	forecast.AlertsUnavailable = alertsErr != nil

	forecast.Observed = newObservation(observation)

	// The observation is live, so only today gets pressure and visibility, and only from
	// a recent reading.
	if len(forecast.Daily.Data) > 0 && recentReading(unixSeconds(observation.Timestamp), now) {
		today := &forecast.Daily.Data[0]
		if v := observation.BarometricPressure.Value; v != nil {
			today.Pressure = *v * inHgPerPa
		}
		if v := observation.Visibility.Value; v != nil {
			visibility := *v * milesPerMeter
			today.Visibility = &visibility
		}
	}

	return forecast, nil
}
