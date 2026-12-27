package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/cache"
	"github.com/jeff-bruemmer/vaporwair/src/geolocation"
	"github.com/jeff-bruemmer/vaporwair/src/report"
	"github.com/jeff-bruemmer/vaporwair/src/storage"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// cacheAged writes a cache for zip 05401 saved age ago into a temp cache directory.
// byIP marks it as located by IP; defaultZip is the saved default in the returned config.
func cacheAged(t *testing.T, age time.Duration, byIP bool, defaultZip string) storage.AppConfig {
	t.Helper()
	a := storage.AppConfig{ConfigDir: t.TempDir(), CacheDir: t.TempDir()}
	a.Config.DefaultZipCode = defaultZip
	coords := geolocation.Coordinates{Latitude: "44.4759", Longitude: "-73.2121", City: "Burlington", Zip: "05401"}
	if err := storage.SaveForecasts(a, coords, byIP, weather.Forecast{Timezone: "America/New_York"}, []air.Forecast{}, time.Now()); err != nil {
		t.Fatal(err)
	}
	info := storage.APICallInfo{Time: time.Now().Add(-age), Coordinates: coords, ByIP: byIP}
	if err := storage.SaveCall(a.CacheFile(storage.SavedCallFileName), info); err != nil {
		t.Fatal(err)
	}
	return a
}

// resetOptions clears the option globals for one test and restores them afterwards.
func resetOptions(t *testing.T) {
	t.Helper()
	oldZip, oldDefault, oldClear, oldCurrent, oldRefresh := zipCode, defaultZip, clearDefault, useCurrentLocation, refresh
	oldJSON, oldVersion, oldNotes, oldSelected := jsonOutput, showVersion, notes, selected
	oldHours := hourRange
	zipCode, defaultZip, clearDefault, useCurrentLocation, refresh = "", "", false, false, false
	hourRange = report.HourRange{}
	jsonOutput, showVersion, notes, selected = false, false, nil, reports[0]
	t.Cleanup(func() {
		hourRange = oldHours
		zipCode, defaultZip, clearDefault, useCurrentLocation, refresh = oldZip, oldDefault, oldClear, oldCurrent, oldRefresh
		jsonOutput, showVersion, notes, selected = oldJSON, oldVersion, oldNotes, oldSelected
	})
}

// resolveRequest turns one set of flags and the config into the run's request.
func TestResolveRequest(t *testing.T) {
	tests := []struct {
		name         string
		zip          string
		current      bool
		refresh      bool
		savedDefault string
		want         cache.Request
		wantFallback bool
	}{
		{"no flags asks for the IP location", "", false, false, "", cache.Request{}, false},
		{"a zip flag is the request", "10001", false, false, "05401", cache.Request{Zip: "10001"}, false},
		{"the saved default is the request", "", false, false, "05401", cache.Request{Zip: "05401"}, true},
		{"-current asks for IP", "", true, false, "05401", cache.Request{ByIP: true}, false},
		{"-refresh rides along", "", false, true, "05401", cache.Request{Zip: "05401", Refresh: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetOptions(t)
			appConfig := storage.AppConfig{Config: storage.Config{DefaultZipCode: tt.savedDefault}}
			zipCode, useCurrentLocation, refresh = tt.zip, tt.current, tt.refresh
			if got := resolveRequest(appConfig); got.Request != tt.want || got.fallback != tt.wantFallback {
				t.Errorf("resolveRequest = %+v fallback %v, want %+v fallback %v", got.Request, got.fallback, tt.want, tt.wantFallback)
			}
		})
	}
}

// A hand-edited default is checked before it names a cache directory. A request from a
// flag was checked when the flag was read.
func TestCheckSavedDefault(t *testing.T) {
	tests := []struct {
		name    string
		req     request
		wantErr bool
	}{
		{"a saved zip code passes", request{Request: cache.Request{Zip: "05401"}, fallback: true}, false},
		{"a saved path is refused", request{Request: cache.Request{Zip: "../../x"}, fallback: true}, true},
		{"a saved ZIP+4 is refused", request{Request: cache.Request{Zip: "05401-1234"}, fallback: true}, true},
		{"a flag's zip is not checked again", request{Request: cache.Request{Zip: "../../x"}}, false},
		{"the IP location has no zip to check", request{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkSavedDefault(tt.req); (err != nil) != tt.wantErr {
				t.Errorf("checkSavedDefault(%+v) = %v, want error %v", tt.req, err, tt.wantErr)
			}
		})
	}
}

// A missing cache file is a cache miss, not a fatal error.
func TestLoadCachedForecastsMissingWeatherFile(t *testing.T) {
	appConfig := cacheAged(t, time.Minute, false, "05401")
	os.Remove(appConfig.CacheFile(storage.SavedWeatherFileName))
	policy := cache.Policy{Store: cache.DiskStore{AppConfig: appConfig}}
	if _, ok := loadCachedForecasts(policy, cache.Request{Zip: "05401"}, time.Now(), false); ok {
		t.Error("expected a cache miss when the weather file is missing")
	}
}

// A zip code's saved coordinates are reused, so most runs skip the zip lookup service,
// but never coordinates found by IP lookup.
func TestZipCoordinatesReusesCache(t *testing.T) {
	appConfig := cacheAged(t, 2*time.Hour, false, "05401")
	got, err := zipCoordinates(appConfig, "05401")
	if err != nil || got.Latitude != "44.4759" || got.City != "Burlington" {
		t.Errorf("zipCoordinates = %+v, %v; want the cached Burlington coordinates", got, err)
	}

	// An IP-located cache must not stand in for a zip lookup. "0540x" fails validation
	// before any request, so reaching the lookup shows the cache was skipped.
	ipConfig := storage.AppConfig{CacheDir: t.TempDir()}
	info := storage.APICallInfo{Time: time.Now(), Coordinates: geolocation.Coordinates{Latitude: "1", Longitude: "2", Zip: "0540x"}, ByIP: true}
	if err := storage.SaveCall(ipConfig.CacheFile(storage.SavedCallFileName), info); err != nil {
		t.Fatal(err)
	}
	if _, err := zipCoordinates(ipConfig, "0540x"); err == nil {
		t.Error("zipCoordinates reused IP-located coordinates for a zip code")
	}
}

func TestPrintHeaderMarksOfflineCache(t *testing.T) {
	now := time.Date(2026, time.October, 6, 19, 56, 0, 0, time.Local)
	c := geolocation.Coordinates{City: "Burlington", Zip: "05401"}
	tests := []struct {
		cachedAt time.Time
		stale    bool
		byIP     bool
		want     string
	}{
		{time.Time{}, false, false, "Burlington 05401 | Tue Oct 6, 19:56"},
		{time.Time{}, false, true, "Burlington 05401 (via IP) | Tue Oct 6, 19:56"},
		{now.Add(-3 * time.Minute), false, false, "| cached 3m ago\n"},
		{now.Add(-2 * time.Hour), true, false, "| cached 2h ago (offline)\n"},
	}
	for _, tt := range tests {
		var buf bytes.Buffer
		r := report.NewRenderer(&buf, report.MaxReportWidth, time.Now, false)
		PrintHeader(r, now, c, tt.cachedAt, tt.stale, tt.byIP)
		if out := buf.String(); !strings.Contains(out, tt.want) {
			t.Errorf("PrintHeader = %q, want it to contain %q", out, tt.want)
		}
	}
}

// Warnings go to stderr, so piped or redirected reports stay clean.
func TestNotesGoToStderr(t *testing.T) {
	resetOptions(t)
	notes = []string{"Air quality unavailable"}
	var stderr string
	stdout := captureOutput(t, &os.Stdout, func() {
		stderr = captureOutput(t, &os.Stderr, PrintNotes)
	})
	if stdout != "" {
		t.Errorf("notes on stdout: %q", stdout)
	}
	if !strings.Contains(stderr, "Note: Air quality unavailable") {
		t.Errorf("notes missing from stderr: %q", stderr)
	}
}

// captureOutput returns what run writes to *f (os.Stdout or os.Stderr).
func captureOutput(t *testing.T, f **os.File, run func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := *f
	*f = w
	done := make(chan string)
	go func() {
		var buf bytes.Buffer
		io.Copy(&buf, r)
		done <- buf.String()
	}()
	run()
	*f = old
	w.Close()
	return <-done
}

func TestSelectReport(t *testing.T) {
	cases := []struct {
		args    []string
		want    string
		wantZip string
		wantErr error // nil, flag.ErrHelp, or errAny
	}{
		{nil, "insights", "", nil},
		{[]string{"hourly"}, "hourly", "", nil},
		{[]string{"-zip=05401", "week"}, "week", "05401", nil},
		{[]string{"week", "-zip=05401"}, "week", "05401", nil},
		{[]string{"week", "--zip", "05401"}, "week", "05401", nil},
		{[]string{"-h"}, "", "", flag.ErrHelp},
		{[]string{"-help"}, "", "", flag.ErrHelp},
		{[]string{"hourly", "-h"}, "", "", flag.ErrHelp},
		{[]string{"help"}, "", "", flag.ErrHelp},
		{[]string{"-zip=05401", "help"}, "", "", flag.ErrHelp},
		{[]string{"-w"}, "", "", errAny}, // report flags are gone; reports are named
		{[]string{"hourly", "week"}, "", "", errAny},
		{[]string{"bogus"}, "", "", errAny},
		{[]string{"-zip=1234"}, "", "", errAny},
		{[]string{"-zip=0540a"}, "", "", errAny},
		{[]string{"-zip=05401-1234"}, "", "", errAny},
		{[]string{"-zip="}, "", "", errAny},
		{[]string{"-zip=ip"}, "", "", errAny},
		{[]string{"-zip=05401", "-current"}, "", "", errAny},
		{[]string{"-default=123"}, "", "", errAny},
		{[]string{"hourly", "-hours=48"}, "hourly", "", nil},
		{[]string{"hourly", "-day=Wed"}, "hourly", "", nil},
		{[]string{"hourly", "-hours=0"}, "", "", errAny},
		{[]string{"hourly", "-hours=999"}, "", "", errAny},
		{[]string{"hourly", "-day=someday"}, "", "", errAny},
		{[]string{"hourly", "-day=wed", "-hours=4"}, "", "", errAny},
		{[]string{"week", "-day=wed"}, "", "", errAny},
		{[]string{"-default=05401", "-zip=10001"}, "insights", "10001", nil},
	}
	for _, c := range cases {
		resetOptions(t)
		got, err := selectReport(newFlagSet(), c.args)
		switch {
		case c.wantErr == errAny && err != nil:
		case c.wantErr != nil && errors.Is(err, c.wantErr):
		case c.wantErr == nil && err == nil:
			if got.name != c.want || zipCode != c.wantZip {
				t.Errorf("%v: got %q zip %q, want %q zip %q", c.args, got.name, zipCode, c.want, c.wantZip)
			}
		default:
			t.Errorf("%v: err = %v, want %v", c.args, err, c.wantErr)
		}
	}
}

// errAny stands for "some error" in TestSelectReport.
var errAny = errors.New("any error")

// Errors that name a fix say so: -zip=ip points to the flags that do what it used to mean.
func TestSelectReportErrorHints(t *testing.T) {
	cases := map[string]string{
		"-zip=ip":         "-default=ip",
		"-zip=05401-1234": "use the 5-digit form",
		"weekly":          `did you mean "week"?`,
		"-s":              "vaporwair summary",
		"-alerts":         "vaporwair alerts",
		"--w":             "vaporwair week",
		"-c=true":         "vaporwair clothing",
	}
	for arg, want := range cases {
		resetOptions(t)
		_, err := selectReport(newFlagSet(), []string{arg})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want it to contain %q", arg, err, want)
		}
	}
}

// -default=ip clears the saved default and asks for the IP location's own cache, which
// still serves the run offline.
func TestDefaultIPClearsDefault(t *testing.T) {
	resetOptions(t)
	if _, err := selectReport(newFlagSet(), []string{"-default=IP"}); err != nil {
		t.Fatal(err)
	}
	if !clearDefault || defaultZip != "" {
		t.Fatalf("-default=IP: clear %v zip %q, want true \"\"", clearDefault, defaultZip)
	}
	a := storage.AppConfig{Config: storage.Config{DefaultZipCode: "05401"}}
	applyDefaultFlag(&a)
	if a.Config.DefaultZipCode != "" {
		t.Errorf("after -default=ip: default %q", a.Config.DefaultZipCode)
	}
	if got := resolveRequest(a); got.Request != (cache.Request{}) {
		t.Errorf("after -default=ip: request %+v, want the cacheable IP request", got.Request)
	}
}

// A default that changes is saved and announced; an unchanged one is left alone.
func TestSaveDefaultZip(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), storage.ConfigFileName)
	if err := storage.CreateConfig(configFile, "key"); err != nil {
		t.Fatal(err)
	}
	saved := func() string {
		c, err := storage.GetConfig(configFile)
		if err != nil {
			t.Fatal(err)
		}
		return c.DefaultZipCode
	}

	if out := captureOutput(t, &os.Stderr, func() { saveDefaultZip(configFile, "", "") }); out != "" || saved() != "" {
		t.Errorf("an unchanged default was saved as %q (stderr %q)", saved(), out)
	}

	out := captureOutput(t, &os.Stderr, func() { saveDefaultZip(configFile, "", "05401") })
	if saved() != "05401" || !strings.Contains(out, "05401 is now your default location") {
		t.Errorf("setting 05401: saved %q, stderr %q", saved(), out)
	}

	out = captureOutput(t, &os.Stderr, func() { saveDefaultZip(configFile, "05401", "") })
	if saved() != "" || !strings.Contains(out, "default location cleared") {
		t.Errorf("clearing: saved %q, stderr %q", saved(), out)
	}
}

func TestSuggestReport(t *testing.T) {
	cases := map[string]string{
		"hourl":    "hourly",
		"Hourly":   "hourly",
		"weekly":   "week",
		"alert":    "alerts",
		"clothes":  "clothing",
		"insight":  "insights",
		"bogus":    "",
		"forecast": "",
	}
	for in, want := range cases {
		if got := suggestReport(in); got != want {
			t.Errorf("suggestReport(%q) = %q, want %q", in, got, want)
		}
	}
}

// Requested help goes to stdout, lists every report and option, and fits 80 columns.
func TestUsage(t *testing.T) {
	var buf bytes.Buffer
	printUsage(&buf, newFlagSet())
	out := buf.String()
	var wants []string
	for _, r := range reports {
		wants = append(wants, "  "+r.name+" ")
	}
	for _, name := range options {
		wants = append(wants, "  -"+name)
	}
	wants = append(wants, "Examples:", docsURL, "Config: ")
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("usage missing %q:\n%s", want, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if len(line) > 80 {
			t.Errorf("usage line is %d columns: %q", len(line), line)
		}
	}
}

// Every report's -json output is valid JSON with the envelope and the report's keys.
func TestPrintJSON(t *testing.T) {
	now := time.Now().Truncate(time.Hour)
	var w weather.Forecast
	for i := range 24 {
		w.Hourly.Data = append(w.Hourly.Data, weather.DataPoint{Time: float64(now.Add(time.Duration(i) * time.Hour).Unix()), Temperature: 50})
	}
	w.Daily.Data = []weather.DataPoint{{Time: float64(now.Unix()), PeriodName: "Today", TemperatureMax: 60}}
	c := geolocation.Coordinates{Latitude: "44.4759", Longitude: "-73.2121", City: "Burlington", Zip: "05401"}

	reportKeys := map[string][]string{
		"insights": {"now", "observed", "today", "outfit", "hours", "alerts", "aqi_today"},
		"summary":  {"now", "observed", "today", "outfit", "alerts", "aqi_today"},
		"hourly":   {"hours"},
		"week":     {"days"},
		"daily":    {"days"},
		"alerts":   {"alerts"},
		"air":      {"air"},
		"clothing": {"outfit", "hours"},
		"outside":  {"windows"},
	}
	for _, spec := range reports {
		resetOptions(t)
		selected, jsonOutput = spec, true
		var buf bytes.Buffer
		r := report.NewRenderer(&buf, report.MaxReportWidth, time.Now, false)
		call := storage.APICallInfo{Time: now.Add(-time.Minute), Coordinates: c}
		render(r, now, loaded{Entry: cache.Entry{Call: call, Weather: w}, source: fromCache}, report.DefaultSettings())
		out := buf.String()

		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%s -json is not valid JSON: %v\n%s", spec.name, err, out)
		}
		want := append([]string{"report", "generated_at", "cached_at", "offline", "location"}, reportKeys[spec.name]...)
		var keys []string
		for k := range got {
			keys = append(keys, k)
		}
		slices.Sort(want)
		slices.Sort(keys)
		if !slices.Equal(keys, want) {
			t.Errorf("%s -json keys = %v, want %v", spec.name, keys, want)
		}
		if got["report"] != spec.name {
			t.Errorf("%s -json report = %v", spec.name, got["report"])
		}
		if loc, _ := got["location"].(map[string]any); loc["zip"] != "05401" || loc["latitude"] != 44.4759 {
			t.Errorf("%s -json location = %v", spec.name, got["location"])
		}
	}
}

// Falling back to the computer's time zone is never silent.
func TestRenderNotesUnknownTimezone(t *testing.T) {
	now := time.Now().Truncate(time.Hour)
	for zone, wantNotes := range map[string]int{"America/Los_Angeles": 0, "Nowhere/Land": 1, "": 1} {
		resetOptions(t)
		w := weather.Forecast{Timezone: zone}
		w.Hourly.Data = []weather.DataPoint{{Time: float64(now.Unix()), Temperature: 50}}
		w.Daily.Data = []weather.DataPoint{{Time: float64(now.Unix()), PeriodName: "Today", TemperatureMax: 60}}
		r := report.NewRenderer(io.Discard, report.MaxReportWidth, time.Now, false)
		captureOutput(t, &os.Stderr, func() {
			render(r, now, loaded{Entry: cache.Entry{Weather: w}, source: fetched}, report.DefaultSettings())
		})
		if len(notes) != wantNotes {
			t.Errorf("zone %q: notes = %q, want %d", zone, notes, wantNotes)
		}
	}
}

// Place names resolve to their zip codes, whatever their case; others name the fix.
func TestResolvePlaces(t *testing.T) {
	config := storage.Config{Places: map[string]string{"Home": "05401", "work": "10001", "bad": "123"}}
	resetOptions(t)
	if _, err := selectReport(newFlagSet(), []string{"-zip=home", "-default=work"}); err != nil {
		t.Fatal(err)
	}
	if err := resolvePlaces(config); err != nil || zipCode != "05401" || defaultZip != "10001" {
		t.Errorf("resolved zip %q default %q, %v", zipCode, defaultZip, err)
	}
	for location, want := range map[string]string{"hom": "Home, bad, work", "bad": "must be 5 digits"} {
		if _, err := resolvePlace(config, location); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("resolvePlace(%q) error = %v, want it to contain %q", location, err, want)
		}
	}
	if zip, err := resolvePlace(storage.Config{}, "90210"); err != nil || zip != "90210" {
		t.Errorf("a zip code should pass through: %q, %v", zip, err)
	}
}

// Each location keeps its own forecast, so switching places does not refetch.
func TestLoadServesEachLocation(t *testing.T) {
	resetOptions(t)
	appConfig := storage.AppConfig{CacheDir: t.TempDir()}
	now := time.Now()
	calls := []storage.APICallInfo{
		{Time: now, Coordinates: geolocation.Coordinates{City: "Burlington", Zip: "05401"}},
		{Time: now, Coordinates: geolocation.Coordinates{City: "New York", Zip: "10001"}},
		{Time: now, Coordinates: geolocation.Coordinates{City: "Beverly Hills", Zip: "10001"}, ByIP: true},
	}
	for _, call := range calls {
		if err := locationCache(appConfig, call).Save(cache.Entry{Call: call}); err != nil {
			t.Fatal(err)
		}
	}
	for zip, city := range map[string]string{"05401": "Burlington", "10001": "New York", "": "Beverly Hills"} {
		got, err := load(appConfig, request{Request: cache.Request{Zip: zip}}, now)
		if err != nil || got.source != fromCache || got.Call.Coordinates.City != city {
			t.Errorf("load(%q) = %+v, %v; want %s from the cache", zip, got.Call, err, city)
		}
	}
}

// "Could not check" must never look like "no alerts" to a script.
func TestAlertExitCode(t *testing.T) {
	active := report.Model{Alerts: []report.Alert{{Title: "Frost Advisory"}}}
	tests := []struct {
		name  string
		model report.Model
		stale bool
		want  int
	}{
		{"none", report.Model{}, false, 0},
		{"active", active, false, exitAlertActive},
		{"active offline", active, true, exitAlertActive},
		{"check failed", report.Model{AlertsUnavailable: true}, false, exitAlertsUnknown},
		{"none offline", report.Model{}, true, exitAlertsUnknown},
	}
	for _, tt := range tests {
		if got := alertExitCode(tt.model, tt.stale); got != tt.want {
			t.Errorf("%s: exit %d, want %d", tt.name, got, tt.want)
		}
	}
}

// A fresh cache without air quality fetches just that, keeps its age, and stays quiet
// when there is no key to fetch it with.
func TestLoadAddsMissingAir(t *testing.T) {
	status := http.StatusOK
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(status)
		io.WriteString(w, `[{"dateValid":"2026-10-06","parameterName":"OZONE","aqi":30}]`)
	}))
	defer server.Close()
	oldAddress := air.AirNowAddress
	air.AirNowAddress = server.URL + "/?"
	defer func() { air.AirNowAddress = oldAddress }()

	const zip = "05401"
	now := time.Now()
	savedAt := now.Add(-time.Minute)
	tests := []struct {
		name         string
		key          string
		status       int
		saved        []air.Forecast
		wantRequests int
		wantRows     int
		wantUnsaved  bool
		wantNotes    int
	}{
		{"missing air is fetched", "key", http.StatusOK, nil, 1, 1, true, 0},
		{"a failure is noted and retried next run", "key", http.StatusBadGateway, nil, 1, 0, false, 1},
		{"no key asks nothing and says nothing", "", http.StatusOK, nil, 0, 0, false, 0},
		{"an empty forecast is an answer", "key", http.StatusOK, []air.Forecast{}, 0, 0, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetOptions(t)
			requests, status = 0, tt.status
			appConfig := storage.AppConfig{CacheDir: t.TempDir(), Config: storage.Config{AirNowAPIKey: tt.key}}
			coords := geolocation.Coordinates{Latitude: "44.47", Longitude: "-73.21", Zip: zip}
			if err := storage.SaveForecasts(appConfig.ForLocation(zip), coords, false, weather.Forecast{}, tt.saved, savedAt); err != nil {
				t.Fatal(err)
			}
			got, err := load(appConfig, request{Request: cache.Request{Zip: zip}}, now)
			if err != nil {
				t.Fatal(err)
			}
			if requests != tt.wantRequests || len(got.Air) != tt.wantRows || got.unsaved != tt.wantUnsaved || len(notes) != tt.wantNotes {
				t.Errorf("requests %d, rows %d, unsaved %v, notes %q; want %+v", requests, len(got.Air), got.unsaved, notes, tt)
			}
			if got.source != fromCache || !got.Call.Time.Equal(savedAt) {
				t.Errorf("source %v saved %v; want the cache entry's own age", got.source, got.Call.Time)
			}
		})
	}
}

// Only reports that show air quality, or advice based on it, wait for AirNow.
func TestWantsAirByReport(t *testing.T) {
	resetOptions(t)
	config := storage.Config{AirNowAPIKey: "key"}
	coords := geolocation.Coordinates{Zip: "05401"}
	withAir := []string{"insights", "summary", "air", "clothing"}
	for _, spec := range reports {
		selected = spec
		if got, want := wantsAir(config, coords), slices.Contains(withAir, spec.name); got != want {
			t.Errorf("%s: wantsAir = %v, want %v", spec.name, got, want)
		}
	}
}
