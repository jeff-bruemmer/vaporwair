package weather

import (
	"encoding/json"
	"github.com/jeff-bruemmer/vaporwair/src/geolocation"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// Sample NOAA Daily Forecast response with day period first
func getSampleNOAADailyForecastDayFirst() NOAAForecastResponse {
	precipProb := 30.0
	dewpoint := 10.0
	humidity := 65.0

	return NOAAForecastResponse{
		Properties: NOAAForecastProperties{
			Periods: []NOAAPeriod{
				{
					Name:                       "Today",
					StartTime:                  "2025-10-24T06:00:00-04:00",
					EndTime:                    "2025-10-24T18:00:00-04:00",
					IsDaytime:                  true,
					Temperature:                75,
					WindSpeed:                  "10 to 15 mph",
					WindDirection:              "SW",
					ShortForecast:              "Partly Cloudy",
					DetailedForecast:           "Partly cloudy skies throughout the day.",
					ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
					Dewpoint:                   NOAAValue{Value: &dewpoint},
					RelativeHumidity:           NOAAValue{Value: &humidity},
				},
				{
					Name:                       "Tonight",
					StartTime:                  "2025-10-24T18:00:00-04:00",
					EndTime:                    "2025-10-25T06:00:00-04:00",
					IsDaytime:                  false,
					Temperature:                55,
					WindSpeed:                  "5 to 10 mph",
					WindDirection:              "S",
					ShortForecast:              "Mostly Clear",
					DetailedForecast:           "Mostly clear skies overnight.",
					ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
					Dewpoint:                   NOAAValue{Value: &dewpoint},
					RelativeHumidity:           NOAAValue{Value: &humidity},
				},
			},
		},
	}
}

// Sample NOAA Daily Forecast response with night period first (this happens when requesting in evening)
func getSampleNOAADailyForecastNightFirst() NOAAForecastResponse {
	precipProb := 20.0
	dewpoint := 8.0
	humidity := 70.0

	return NOAAForecastResponse{
		Properties: NOAAForecastProperties{
			Periods: []NOAAPeriod{
				{
					Name:                       "Tonight",
					StartTime:                  "2025-10-24T18:00:00-04:00",
					EndTime:                    "2025-10-25T06:00:00-04:00",
					IsDaytime:                  false,
					Temperature:                50,
					WindSpeed:                  "5 mph",
					WindDirection:              "NW",
					ShortForecast:              "Clear",
					DetailedForecast:           "Clear skies overnight.",
					ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
					Dewpoint:                   NOAAValue{Value: &dewpoint},
					RelativeHumidity:           NOAAValue{Value: &humidity},
				},
				{
					Name:                       "Tomorrow",
					StartTime:                  "2025-10-25T06:00:00-04:00",
					EndTime:                    "2025-10-25T18:00:00-04:00",
					IsDaytime:                  true,
					Temperature:                80,
					WindSpeed:                  "10 mph",
					WindDirection:              "W",
					ShortForecast:              "Sunny",
					DetailedForecast:           "Sunny skies throughout the day.",
					ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
					Dewpoint:                   NOAAValue{Value: &dewpoint},
					RelativeHumidity:           NOAAValue{Value: &humidity},
				},
				{
					Name:                       "Tomorrow Night",
					StartTime:                  "2025-10-25T18:00:00-04:00",
					EndTime:                    "2025-10-26T06:00:00-04:00",
					IsDaytime:                  false,
					Temperature:                60,
					WindSpeed:                  "5 mph",
					WindDirection:              "W",
					ShortForecast:              "Mostly Clear",
					DetailedForecast:           "Mostly clear.",
					ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
					Dewpoint:                   NOAAValue{Value: &dewpoint},
					RelativeHumidity:           NOAAValue{Value: &humidity},
				},
			},
		},
	}
}

// Sample NOAA Hourly Forecast response
func getSampleNOAAHourlyForecast() NOAAForecastResponse {
	precipProb := 10.0
	dewpoint := 12.0
	humidity := 60.0

	return NOAAForecastResponse{
		Properties: NOAAForecastProperties{
			Periods: []NOAAPeriod{
				{
					Name:                       "Now",
					StartTime:                  "2025-10-24T12:00:00-04:00",
					EndTime:                    "2025-10-24T13:00:00-04:00",
					IsDaytime:                  true,
					Temperature:                72,
					WindSpeed:                  "12 mph",
					WindDirection:              "SW",
					ShortForecast:              "Partly Cloudy",
					DetailedForecast:           "Partly cloudy conditions.",
					ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
					Dewpoint:                   NOAAValue{Value: &dewpoint},
					RelativeHumidity:           NOAAValue{Value: &humidity},
				},
				{
					Name:                       "1pm",
					StartTime:                  "2025-10-24T13:00:00-04:00",
					EndTime:                    "2025-10-24T14:00:00-04:00",
					IsDaytime:                  true,
					Temperature:                74,
					WindSpeed:                  "13 mph",
					WindDirection:              "SW",
					ShortForecast:              "Mostly Sunny",
					DetailedForecast:           "Mostly sunny conditions.",
					ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
					Dewpoint:                   NOAAValue{Value: &dewpoint},
					RelativeHumidity:           NOAAValue{Value: &humidity},
				},
			},
		},
	}
}

func TestConvertNOAAToForecast(t *testing.T) {
	daily := getSampleNOAADailyForecastDayFirst()
	hourly := getSampleNOAAHourlyForecast()
	coords := geolocation.Coordinates{
		Latitude:  "39.9526",
		Longitude: "-75.1652",
	}

	forecast := ConvertNOAAToForecast(daily, hourly, coords, time.Now())

	if forecast.Latitude != 39.9526 {
		t.Errorf("Expected latitude 39.9526, got %f", forecast.Latitude)
	}

	if forecast.Longitude != -75.1652 {
		t.Errorf("Expected longitude -75.1652, got %f", forecast.Longitude)
	}

	if forecast.Currently.Temperature != 72 {
		t.Errorf("Expected current temperature 72, got %f", forecast.Currently.Temperature)
	}

	if len(forecast.Hourly.Data) != 2 {
		t.Errorf("Expected 2 hourly data points, got %d", len(forecast.Hourly.Data))
	}

	if len(forecast.Daily.Data) != 1 {
		t.Errorf("Expected 1 daily data point, got %d", len(forecast.Daily.Data))
	}
}

// fakeNOAA points NOAABaseURL at a server answering every request GetNOAAWeatherForecast
// makes, except the path fail, which gets a 500.
func fakeNOAA(t *testing.T, fail string) {
	t.Helper()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		pressure, visibility := 101325.0, 16093.44 // Pa and meters, as NOAA reports them
		var body any
		switch r.URL.Path {
		case "/points/44.4759,-73.2121":
			body = NOAAPointsResponse{Properties: NOAAPointsProperties{
				Forecast:            server.URL + "/gridpoints/BTV/1,2/forecast",
				ForecastHourly:      server.URL + "/gridpoints/BTV/1,2/forecast/hourly",
				ObservationStations: server.URL + "/gridpoints/BTV/1,2/stations",
				TimeZone:            "America/Chicago",
			}}
		case "/gridpoints/BTV/1,2/forecast":
			body = getSampleNOAADailyForecastDayFirst()
		case "/gridpoints/BTV/1,2/forecast/hourly":
			body = getSampleNOAAHourlyForecast()
		case "/alerts/active":
			if got := r.URL.Query().Get("status"); got != "actual" {
				t.Errorf("alerts request has status %q, want actual alerts only", got)
			}
			body = NOAAAlertResponse{Features: []NOAAAlertFeature{{Properties: NOAAAlertProperties{
				Event:       "Frost Advisory",
				Description: "* WHAT...Frost.",
				Onset:       "2025-10-25T00:00:00-04:00",
				Expires:     "2025-10-25T07:00:00-04:00",
			}}}}
		case "/gridpoints/BTV/1,2/stations":
			body = NOAAStationsResponse{Features: []NOAAStationFeature{{Properties: NOAAStationProperties{StationIdentifier: "KBTV"}}}}
		case "/stations/KBTV/observations/latest":
			body = NOAAObservationResponse{Properties: NOAAObservationProperties{
				Timestamp:          time.Now().Format(time.RFC3339),
				BarometricPressure: NOAAValue{Value: &pressure},
				Visibility:         NOAAValue{Value: &visibility},
			}}
		default:
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(body)
	}))
	old := NOAABaseURL
	NOAABaseURL = server.URL
	t.Cleanup(func() {
		NOAABaseURL = old
		server.Close()
	})
}

func TestGetNOAAWeatherForecast(t *testing.T) {
	coords := geolocation.Coordinates{Latitude: "44.4759", Longitude: "-73.2121"}

	t.Run("all requests answered", func(t *testing.T) {
		fakeNOAA(t, "")
		f, err := GetNOAAWeatherForecast(coords, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if f.Timezone != "America/Chicago" {
			t.Errorf("Timezone = %q, want NOAA's America/Chicago", f.Timezone)
		}
		if len(f.Daily.Data) != 1 || len(f.Hourly.Data) != 2 {
			t.Fatalf("got %d days and %d hours, want 1 and 2", len(f.Daily.Data), len(f.Hourly.Data))
		}
		if today := f.Daily.Data[0]; math.Abs(today.Pressure-29.92) > 0.01 || today.Visibility == nil || math.Abs(*today.Visibility-10) > 0.01 {
			visibility := 0.0
			if today.Visibility != nil {
				visibility = *today.Visibility
			}
			t.Errorf("pressure %.3f inHg, visibility %.3f miles; want 29.92 and 10", today.Pressure, visibility)
		}
		if len(f.Alerts) != 1 || f.Alerts[0].Title != "Frost Advisory" || f.Alerts[0].Time == 0 || f.Alerts[0].Ends == 0 {
			t.Errorf("alerts = %+v, want the frost advisory with onset and expiry", f.Alerts)
		}
		if f.AlertsUnavailable {
			t.Error("AlertsUnavailable set though the alerts request succeeded")
		}
	})

	t.Run("an old observation is not today's", func(t *testing.T) {
		fakeNOAA(t, "")
		f, err := GetNOAAWeatherForecast(coords, time.Now().Add(2*ObservationMaxAge))
		if err != nil {
			t.Fatal(err)
		}
		if today := f.Daily.Data[0]; today.Pressure != 0 || today.Visibility != nil {
			t.Errorf("pressure %.2f, visibility %v; want neither", today.Pressure, today.Visibility)
		}
	})

	// Alerts are optional: the forecast still comes back, flagged so no alerts isn't read as none.
	t.Run("alerts fail", func(t *testing.T) {
		fakeNOAA(t, "/alerts/active")
		f, err := GetNOAAWeatherForecast(coords, time.Now())
		if err != nil {
			t.Fatalf("a failed alerts request failed the forecast: %v", err)
		}
		if !f.AlertsUnavailable || len(f.Alerts) != 0 {
			t.Errorf("AlertsUnavailable = %v with %d alerts; want true and none", f.AlertsUnavailable, len(f.Alerts))
		}
	})

	t.Run("forecast fails", func(t *testing.T) {
		fakeNOAA(t, "/gridpoints/BTV/1,2/forecast")
		if _, err := GetNOAAWeatherForecast(coords, time.Now()); err == nil {
			t.Error("want an error when the daily forecast fails")
		}
	})
}

func TestConvertNOAADailyPeriodsToDataBlock_DayFirst(t *testing.T) {
	daily := getSampleNOAADailyForecastDayFirst()
	block := convertNOAADailyPeriodsToDataBlock(daily.Properties.Periods)

	if len(block.Data) != 1 {
		t.Fatalf("Expected 1 daily data point, got %d", len(block.Data))
	}

	dp := block.Data[0]

	// When day period is first, max temp should be from day (75), min from night (55)
	if dp.TemperatureMax != 75 {
		t.Errorf("Expected max temperature 75, got %f", dp.TemperatureMax)
	}

	if dp.TemperatureMin != 55 {
		t.Errorf("Expected min temperature 55, got %f", dp.TemperatureMin)
	}

	expected := 0.30
	if dp.PrecipProbability != expected {
		t.Errorf("Expected precip probability %f, got %f", expected, dp.PrecipProbability)
	}

	expectedHumidity := 0.65
	if dp.Humidity != expectedHumidity {
		t.Errorf("Expected humidity %f, got %f", expectedHumidity, dp.Humidity)
	}
}

func TestConvertNOAADailyPeriodsToDataBlock_NightFirst(t *testing.T) {
	daily := getSampleNOAADailyForecastNightFirst()
	block := convertNOAADailyPeriodsToDataBlock(daily.Properties.Periods)

	// In the evening, "Tonight" must stay Data[0]; pairing it with tomorrow would
	// make every report's "today" describe tomorrow.
	if len(block.Data) != 2 {
		t.Fatalf("Expected 2 daily data points (Tonight, Tomorrow), got %d", len(block.Data))
	}

	tonight, tomorrow := block.Data[0], block.Data[1]

	if tonight.PeriodName != "Tonight" {
		t.Errorf("Expected first entry 'Tonight', got %q", tonight.PeriodName)
	}
	if tonight.TemperatureMin != 50 {
		t.Errorf("Expected tonight's low 50, got %f", tonight.TemperatureMin)
	}
	if tonight.Summary != "Clear" {
		t.Errorf("Expected tonight's summary 'Clear', got %q", tonight.Summary)
	}

	if tomorrow.PeriodName != "Tomorrow" {
		t.Errorf("Expected second entry 'Tomorrow', got %q", tomorrow.PeriodName)
	}
	if tomorrow.TemperatureMax != 80 {
		t.Errorf("Expected tomorrow's high 80, got %f", tomorrow.TemperatureMax)
	}
	if tomorrow.TemperatureMin != 60 {
		t.Errorf("Expected tomorrow's low 60, got %f", tomorrow.TemperatureMin)
	}
}

// NOAA sends 14 periods. Starting at night, the last is a day whose night isn't in the
// forecast; it has no low, so it is left out rather than shown with a low of 0F.
func TestDayWithoutNightLeftOut(t *testing.T) {
	var periods []NOAAPeriod
	for i := range 14 {
		periods = append(periods, NOAAPeriod{
			Name:        "Period " + strconv.Itoa(i),
			StartTime:   "2025-10-24T18:00:00-04:00",
			IsDaytime:   i%2 == 1,
			Temperature: 40 + i,
		})
	}

	block := convertNOAADailyPeriodsToDataBlock(periods)

	if len(block.Data) != 7 {
		t.Fatalf("Expected Tonight and 6 days, got %d entries", len(block.Data))
	}
	for _, d := range block.Data {
		if d.TemperatureMin == 0 {
			t.Errorf("%s has no low", d.PeriodName)
		}
	}
}

func TestTonightHighFromHourly(t *testing.T) {
	now := time.Now().Truncate(time.Hour)
	at := func(h int) string { return now.Add(time.Duration(h) * time.Hour).Format(time.RFC3339) }

	daily := getSampleNOAADailyForecastNightFirst()
	daily.Properties.Periods[0].StartTime = at(-2)
	daily.Properties.Periods[0].EndTime = at(10)
	hourly := NOAAForecastResponse{Properties: NOAAForecastProperties{Periods: []NOAAPeriod{
		{StartTime: at(-2), Temperature: 66}, // already over; NOAA's feed lags
		{StartTime: at(0), Temperature: 61},  // in progress
		{StartTime: at(1), Temperature: 58},
		{StartTime: at(11), Temperature: 70}, // after tonight ends
	}}}

	f := ConvertNOAAToForecast(daily, hourly, geolocation.Coordinates{}, now)

	if got := f.Daily.Data[0].TemperatureMax; got != 61 {
		t.Errorf("Expected tonight's high to be warmest remaining hour (61), got %f", got)
	}
	if got := f.Daily.Data[0].TemperatureMin; got != 50 {
		t.Errorf("Expected tonight's low 50, got %f", got)
	}
}

func TestConvertNOAAPeriodToDataPoint(t *testing.T) {
	precipProb := 25.0
	dewpoint := 15.0
	humidity := 75.0

	period := NOAAPeriod{
		Name:                       "Today",
		StartTime:                  "2025-10-24T12:00:00-04:00",
		IsDaytime:                  true,
		Temperature:                70,
		WindSpeed:                  "10 to 15 mph",
		WindDirection:              "NE",
		ShortForecast:              "Rain",
		ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
		Dewpoint:                   NOAAValue{Value: &dewpoint},
		RelativeHumidity:           NOAAValue{Value: &humidity},
	}

	dp := convertNOAAPeriodToDataPoint(period)

	if dp.Temperature != 70 {
		t.Errorf("Expected temperature 70, got %f", dp.Temperature)
	}

	if dp.WindSpeed != 15 {
		t.Errorf("Expected wind speed 15 (top of the range), got %f", dp.WindSpeed)
	}

	if dp.WindBearing != 45 {
		t.Errorf("Expected wind bearing 45 (NE), got %f", dp.WindBearing)
	}

	if dp.PrecipProbability != 0.25 {
		t.Errorf("Expected precip probability 0.25, got %f", dp.PrecipProbability)
	}

	expectedDewpoint := celsiusToFahrenheit(15.0)
	if dp.DewPoint == nil || *dp.DewPoint != expectedDewpoint {
		t.Errorf("Expected dewpoint %f, got %v", expectedDewpoint, dp.DewPoint)
	}

	if dp.Humidity != 0.75 {
		t.Errorf("Expected humidity 0.75, got %f", dp.Humidity)
	}

}

func TestParseWindSpeed(t *testing.T) {
	tests := []struct {
		input    string
		expected float64
	}{
		{"10 mph", 10.0},
		{"10 to 15 mph", 15.0},
		{"5 to 10 mph", 10.0},
		{"", 0},
		{"20 mph", 20.0},
	}

	for _, test := range tests {
		result := parseWindSpeed(test.input)
		if result != test.expected {
			t.Errorf("parseWindSpeed(%q) = %f, expected %f", test.input, result, test.expected)
		}
	}
}

func TestParseWindDirection(t *testing.T) {
	tests := []struct {
		input    string
		expected float64
	}{
		{"N", 0},
		{"NE", 45},
		{"E", 90},
		{"SE", 135},
		{"S", 180},
		{"SW", 225},
		{"W", 270},
		{"NW", 315},
		{"NNE", 22.5},
		{"ESE", 112.5},
		{"SSW", 202.5},
		{"WNW", 292.5},
		{"INVALID", 0}, // Unknown direction should return 0
	}

	for _, test := range tests {
		result := parseWindDirection(test.input)
		if result != test.expected {
			t.Errorf("parseWindDirection(%q) = %f, expected %f", test.input, result, test.expected)
		}
	}
}

func TestCelsiusToFahrenheit(t *testing.T) {
	tests := []struct {
		celsius    float64
		fahrenheit float64
	}{
		{0, 32},
		{10, 50},
		{20, 68},
		{100, 212},
		{-40, -40},
	}

	for _, test := range tests {
		result := celsiusToFahrenheit(test.celsius)
		if result != test.fahrenheit {
			t.Errorf("celsiusToFahrenheit(%f) = %f, expected %f", test.celsius, result, test.fahrenheit)
		}
	}
}

func TestNullValueHandling(t *testing.T) {
	period := NOAAPeriod{
		StartTime:                  "2025-10-24T12:00:00-04:00",
		Temperature:                70,
		WindSpeed:                  "10 mph",
		WindDirection:              "N",
		ShortForecast:              "Clear",
		ProbabilityOfPrecipitation: NOAAValue{Value: nil}, // Null value
		Dewpoint:                   NOAAValue{Value: nil}, // Null value
		RelativeHumidity:           NOAAValue{Value: nil}, // Null value
	}

	dp := convertNOAAPeriodToDataPoint(period)

	// Should not panic and should have zero values for null fields
	if dp.PrecipProbability != 0 {
		t.Errorf("Expected precip probability 0 for nil value, got %f", dp.PrecipProbability)
	}

	if dp.DewPoint != nil {
		t.Errorf("Expected no dewpoint for nil value, got %f", *dp.DewPoint)
	}

	if dp.Humidity != 0 {
		t.Errorf("Expected humidity 0 for nil value, got %f", dp.Humidity)
	}
}

func TestOddNumberOfPeriods(t *testing.T) {
	precipProb := 15.0
	dewpoint := 10.0
	humidity := 65.0

	periods := []NOAAPeriod{
		{
			Name:                       "Today",
			StartTime:                  "2025-10-24T06:00:00-04:00",
			IsDaytime:                  true,
			Temperature:                75,
			WindSpeed:                  "10 mph",
			WindDirection:              "S",
			ShortForecast:              "Sunny",
			ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
			Dewpoint:                   NOAAValue{Value: &dewpoint},
			RelativeHumidity:           NOAAValue{Value: &humidity},
		},
		// No night period
	}

	block := convertNOAADailyPeriodsToDataBlock(periods)

	if len(block.Data) != 1 {
		t.Fatalf("Expected 1 daily data point, got %d", len(block.Data))
	}

	dp := block.Data[0]

	// Should have max temp but min temp should be 0 (no night period)
	if dp.TemperatureMax != 75 {
		t.Errorf("Expected max temperature 75, got %f", dp.TemperatureMax)
	}

	if dp.TemperatureMin != 0 {
		t.Errorf("Expected min temperature 0 (no night period), got %f", dp.TemperatureMin)
	}
}

func TestApparentTemperatureCalculation(t *testing.T) {
	tests := []struct {
		name         string
		temp         float64
		humidity     float64
		windSpeed    float64
		expectedDiff float64 // Expected difference from actual temp
	}{
		{
			name:         "Hot and humid - feels hotter",
			temp:         90,
			humidity:     0.80,
			windSpeed:    5,
			expectedDiff: 5, // Should feel at least 5° hotter
		},
		{
			name:         "Cold and windy - wind chill",
			temp:         30,
			humidity:     0.50,
			windSpeed:    20,
			expectedDiff: -10, // Should feel at least 10° colder
		},
		{
			name:         "Mild conditions - minimal difference",
			temp:         70,
			humidity:     0.50,
			windSpeed:    10,
			expectedDiff: 0, // Should be close to actual temp
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			apparent := calculateApparentTemperature(test.temp, test.humidity, test.windSpeed)
			diff := apparent - test.temp

			// Check if the difference is in the expected direction
			if test.expectedDiff > 0 && diff < test.expectedDiff {
				t.Errorf("Expected feels like temp to be at least %.0f° warmer, got %.1f° difference",
					test.expectedDiff, diff)
			} else if test.expectedDiff < 0 && diff > test.expectedDiff {
				t.Errorf("Expected feels like temp to be at least %.0f° colder, got %.1f° difference",
					test.expectedDiff, diff)
			}
		})
	}
}

func TestPrecipitationTypeExtraction(t *testing.T) {
	tests := []struct {
		forecast     string
		expectedType string
	}{
		{"Light Rain", "rain"},
		{"Heavy Rain", "rain"},
		{"Rain Showers", "rain"},
		{"Showers", "rain"},
		{"Light Snow", "snow"},
		{"Heavy Snow", "snow"},
		{"Snow Showers", "snow"},
		{"Chance Rain And Snow", "rain/snow"},
		{"Wintry Mix", "mix"},
		{"Sleet", "sleet"},
		{"Freezing Rain", "freezing rain"},
		{"Freezing Rain then Snow", "freezing rain"},
		{"Snow And Freezing Rain", "freezing rain"},
		{"Freezing Drizzle And Snow", "freezing drizzle"},
		{"Sunny", ""},
		{"Partly Cloudy", ""},
		{"Cloudy", ""},
	}

	for _, test := range tests {
		result := extractPrecipType(test.forecast)
		if result != test.expectedType {
			t.Errorf("extractPrecipType(%q) = %q, expected %q",
				test.forecast, result, test.expectedType)
		}
	}
}

func TestPrecipitationTypeInDataPoint(t *testing.T) {
	precipProb := 80.0
	dewpoint := 10.0
	humidity := 70.0

	period := NOAAPeriod{
		Name:                       "Today",
		StartTime:                  "2025-10-24T12:00:00-04:00",
		IsDaytime:                  true,
		Temperature:                35,
		WindSpeed:                  "10 mph",
		WindDirection:              "N",
		ShortForecast:              "Heavy Snow",
		DetailedForecast:           "Heavy snow expected throughout the day.",
		ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
		Dewpoint:                   NOAAValue{Value: &dewpoint},
		RelativeHumidity:           NOAAValue{Value: &humidity},
	}

	dp := convertNOAAPeriodToDataPoint(period)

	// Should extract "snow" from "Heavy Snow"
	if dp.PrecipType != "snow" {
		t.Errorf("Expected precip type 'snow', got '%s'", dp.PrecipType)
	}

	period.ShortForecast = "Rain Showers"
	period.DetailedForecast = "Rain showers likely."
	dp = convertNOAAPeriodToDataPoint(period)

	if dp.PrecipType != "rain" {
		t.Errorf("Expected precip type 'rain', got '%s'", dp.PrecipType)
	}
}

func TestApparentTemperatureInConversion(t *testing.T) {
	precipProb := 25.0
	dewpoint := 15.0
	humidity := 80.0

	period := NOAAPeriod{
		Name:                       "Now",
		StartTime:                  "2025-10-24T14:00:00-04:00",
		Temperature:                90,
		WindSpeed:                  "5 mph",
		WindDirection:              "S",
		ShortForecast:              "Sunny",
		ProbabilityOfPrecipitation: NOAAValue{Value: &precipProb},
		Dewpoint:                   NOAAValue{Value: &dewpoint},
		RelativeHumidity:           NOAAValue{Value: &humidity},
	}

	dp := convertNOAAPeriodToDataPoint(period)

	// With 90°F and 80% humidity, feels like should be significantly higher
	if dp.ApparentTemperature <= dp.Temperature {
		t.Errorf("Expected apparent temp (%.1f) to be higher than actual temp (%.1f) in hot humid conditions",
			dp.ApparentTemperature, dp.Temperature)
	}

	if dp.ApparentTemperature == 0 {
		t.Error("Apparent temperature should not be zero when conditions are available")
	}
}

func TestWindGustParsing(t *testing.T) {
	tests := []struct {
		gustString   string
		expectedGust float64
	}{
		{"25 mph", 25.0},
		{"30 mph", 30.0},
		{"", 0.0},
	}

	for _, test := range tests {
		gustPtr := &test.gustString
		if test.gustString == "" {
			gustPtr = nil
		}
		result := parseWindGust(gustPtr)
		if result != test.expectedGust {
			t.Errorf("parseWindGust(%v) = %.1f, expected %.1f",
				test.gustString, result, test.expectedGust)
		}
	}
}

// TestWindChillFormula tests that wind chill is calculated correctly using NWS formula.
// This test will FAIL if the formula incorrectly uses multiplication instead of exponentiation.
func TestWindChillFormula(t *testing.T) {
	tests := []struct {
		name          string
		temp          float64
		windSpeed     float64
		expectedRange struct{ min, max float64 } // Allow small tolerance for floating point
	}{
		{
			name:      "NWS Example: 30°F, 20mph wind",
			temp:      30.0,
			windSpeed: 20.0,
			// Correct NWS formula: 35.74 + 0.6215*30 - 35.75*(20^0.16) + 0.4275*30*(20^0.16)
			// Using V^0.16 = 1.8171: 35.74 + 18.645 - 64.96 + 23.29 = 17.36°F
			expectedRange: struct{ min, max float64 }{17.0, 17.7},
		},
		{
			name:      "Cold and windy: 15°F, 25mph wind",
			temp:      15.0,
			windSpeed: 25.0,
			// Correct: 35.74 + 0.6215*15 - 35.75*(25^0.16) + 0.4275*15*(25^0.16)
			// Using V^0.16 = 1.8833: 35.74 + 9.32 - 67.33 + 12.08 = -4.04°F
			expectedRange: struct{ min, max float64 }{-4.5, -3.5},
		},
		{
			name:      "Light wind: 40°F, 5mph wind",
			temp:      40.0,
			windSpeed: 5.0,
			// Correct: 35.74 + 0.6215*40 - 35.75*(5^0.16) + 0.4275*40*(5^0.16)
			// Using V^0.16 = 1.4072: 35.74 + 24.86 - 50.31 + 24.04 = 36.47°F
			expectedRange: struct{ min, max float64 }{36.0, 37.0},
		},
		{
			name:      "Extreme cold: 0°F, 30mph wind",
			temp:      0.0,
			windSpeed: 30.0,
			// Correct: 35.74 + 0 - 35.75*(30^0.16) + 0
			// Using V^0.16 = 1.9476: 35.74 - 69.60 = -25.86°F
			expectedRange: struct{ min, max float64 }{-26.5, -25.5},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := calculateApparentTemperature(test.temp, 0.5, test.windSpeed)

			if result < test.expectedRange.min || result > test.expectedRange.max {
				t.Errorf("Wind chill for %s: got %.2f°F, expected between %.1f and %.1f°F",
					test.name, result, test.expectedRange.min, test.expectedRange.max)
				t.Errorf("This likely means the formula is using multiplication (windSpeed*0.16) instead of exponentiation (windSpeed^0.16)")
			}
		})
	}
}

// TestWindChillNotAppliedInWarmWeather ensures wind chill isn't calculated when it shouldn't be.
func TestWindChillNotAppliedInWarmWeather(t *testing.T) {
	// Wind chill should NOT apply above 50°F
	result := calculateApparentTemperature(60.0, 0.5, 20.0)
	if result != 60.0 {
		t.Errorf("Wind chill should not apply at 60°F, expected 60.0, got %.2f", result)
	}

	// Wind chill should NOT apply with very low wind speeds
	result = calculateApparentTemperature(30.0, 0.5, 2.0)
	if result != 30.0 {
		t.Errorf("Wind chill should not apply with 2mph wind, expected 30.0, got %.2f", result)
	}
}

// TestPrecipTypeAdditionalPatterns tests patterns we should handle but currently don't.
// These tests will FAIL, showing we need to add more patterns.
func TestPrecipTypeAdditionalPatterns(t *testing.T) {
	tests := []struct {
		forecast     string
		expectedType string
	}{
		{"Light Drizzle", "rain"},
		{"Drizzle", "rain"},
		{"Snow Flurries", "snow"},
		{"Flurries", "snow"},
		{"Ice Pellets", "sleet"},
		{"Hail", "sleet"},
	}

	for _, test := range tests {
		result := extractPrecipType(test.forecast)
		if result != test.expectedType {
			t.Errorf("extractPrecipType(%q) = %q, expected %q (pattern not yet implemented)",
				test.forecast, result, test.expectedType)
		}
	}
}

// BenchmarkPrecipTypeExtraction benchmarks the precipitation type extraction.
func BenchmarkPrecipTypeExtraction(b *testing.B) {
	forecast := "Heavy Rain Showers Expected Throughout The Day"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = extractPrecipType(forecast)
	}
}

// BenchmarkPrecipTypeLongString benchmarks with a longer string (worst case for O(n²) concatenation).
func BenchmarkPrecipTypeLongString(b *testing.B) {
	forecast := "Very Heavy Rain Showers With Thunderstorms Expected Throughout The Afternoon And Evening Hours With Possible Flooding"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = extractPrecipType(forecast)
	}
}

// A night period has no daytime high: the flag or the period-name fallback decides it.
func TestHasDaytimeHigh(t *testing.T) {
	tests := []struct {
		name string
		day  DataPoint
		want bool
	}{
		{"day period", DataPoint{PeriodName: "Monday", TemperatureMax: 80}, true},
		{"night flag", DataPoint{PeriodName: "Christmas Eve", Night: true}, false},
		{"tonight without flag", DataPoint{PeriodName: "Tonight"}, false},
		{"overnight without flag", DataPoint{PeriodName: "Overnight"}, false},
		{"named night without flag", DataPoint{PeriodName: "Monday Night"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.day.HasDaytimeHigh(); got != tt.want {
				t.Errorf("HasDaytimeHigh(%q, Night=%v) = %v, want %v", tt.day.PeriodName, tt.day.Night, got, tt.want)
			}
		})
	}
}

func TestDayHighAndLow(t *testing.T) {
	day := DataPoint{PeriodName: "Monday", TemperatureMax: 80, TemperatureMin: 55}
	if high, ok := day.DayHigh(); !ok || high != 80 {
		t.Errorf("DayHigh for a day period = %v, %v, want 80, true", high, ok)
	}
	if day.TemperatureMin != 55 {
		t.Errorf("TemperatureMin = %v, want 55", day.TemperatureMin)
	}

	night := DataPoint{PeriodName: "Tonight", TemperatureMax: 61, TemperatureMin: 50}
	if high, ok := night.DayHigh(); ok || high != 0 {
		t.Errorf("DayHigh for a night period = %v, %v, want 0, false", high, ok)
	}
	if night.TemperatureMin != 50 {
		t.Errorf("TemperatureMin for a night period = %v, want 50", night.TemperatureMin)
	}
}

// An alert is in effect until its event ends, which NOAA's "expires" does not say.
func TestAlertEnd(t *testing.T) {
	expiresAt := time.Date(2025, time.October, 25, 22, 0, 0, 0, time.UTC)
	endsAt := expiresAt.Add(20 * time.Hour)
	expires, ends := expiresAt.Format(time.RFC3339), endsAt.Format(time.RFC3339)
	tests := []struct {
		name  string
		props NOAAAlertProperties
		want  float64
	}{
		{"ends is after the message expires", NOAAAlertProperties{Expires: expires, Ends: ends}, float64(endsAt.Unix())},
		{"null ends falls back to expires", NOAAAlertProperties{Expires: expires}, float64(expiresAt.Unix())},
		{"neither given", NOAAAlertProperties{}, 0},
	}
	for _, tt := range tests {
		if got := alertEnd(tt.props); got != tt.want {
			t.Errorf("%s: alertEnd = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Values are from the NWS heat index chart where it has them, else its published equation.
func TestHeatIndex(t *testing.T) {
	tests := []struct {
		name           string
		temp, humidity float64
		want           float64
	}{
		{"humid", 90, 0.70, 106},
		{"dry but dangerous", 110, 0.35, 129},
		{"hot, from the chart", 110, 0.40, 136},
		{"below the old 40% cutoff", 105, 0.39, 119},
		{"very dry air feels cooler", 100, 0.10, 95},
		{"mild and very humid", 82, 0.90, 91},
		{"mild and dry", 80, 0.20, 79},
		{"humidity not reported", 95, 0, 95},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := calculateApparentTemperature(tt.temp, tt.humidity, 5); math.Abs(got-tt.want) > 1.5 {
				t.Errorf("feels like %.1f, want about %.0f", got, tt.want)
			}
		})
	}
}

func TestFreezingDrizzleIsNotRain(t *testing.T) {
	if got := extractPrecipType("Chance Freezing Drizzle"); got != "freezing drizzle" {
		t.Errorf("precipitation type = %q, want freezing drizzle", got)
	}
}

// A day keeps the whole forecast of the night after it, not just the low.
func TestDayKeepsItsNight(t *testing.T) {
	periods := getSampleNOAADailyForecastDayFirst().Properties.Periods
	day := convertNOAADailyPeriodsToDataBlock(periods).Data[0]
	if day.Overnight == nil {
		t.Fatal("the night was discarded")
	}
	if day.Overnight.PeriodName != periods[1].Name || !day.Overnight.Night || day.Overnight.TemperatureMin != day.TemperatureMin {
		t.Errorf("overnight = %+v, want %s with the day's low", day.Overnight, periods[1].Name)
	}
	if day.End != unixSeconds(periods[0].EndTime) {
		t.Errorf("end = %v, want the period's end", day.End)
	}
}

// 0F is a real dewpoint, not a missing one.
func TestZeroDewpointIsReported(t *testing.T) {
	zeroF := -17.77777777777778 // as NOAA gives a whole 0F
	dp := convertNOAAPeriodToDataPoint(NOAAPeriod{Dewpoint: NOAAValue{Value: &zeroF}})
	if dp.DewPoint == nil || *dp.DewPoint != 0 {
		t.Errorf("dewpoint = %v, want 0", dp.DewPoint)
	}
}
