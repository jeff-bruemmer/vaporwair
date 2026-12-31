package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/cache"
	"github.com/jeff-bruemmer/vaporwair/src/dialer"
	"github.com/jeff-bruemmer/vaporwair/src/geolocation"
	"github.com/jeff-bruemmer/vaporwair/src/report"
	"github.com/jeff-bruemmer/vaporwair/src/storage"
	"github.com/jeff-bruemmer/vaporwair/src/terminal"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
	"io"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // forecast time zones, for systems without a zone database
	"unicode"
)

// version is printed by -version and sent in the User-Agent.
const version = "3.0.0"

// docsURL is where the docs live and issues go.
const docsURL = "https://github.com/jeff-bruemmer/vaporwair"

// reportSpec is one report: its subcommand, a one-line description for usage,
// how it prints the model, and its data for -json. Both adapters read the same model.
type reportSpec struct {
	name, desc string
	run        func(*report.Renderer, report.Model)
	data       func(report.Model) map[string]any
	// air is whether the report shows air quality or advice based on it. The others
	// never wait for AirNow.
	air bool
}

// reports lists every report; the first is the default.
var reports = []reportSpec{
	{"insights", "Today's forecast, what to wear, and the next few hours", report.InsightsReport, report.InsightsData, true},
	{"summary", "A few lines: now, high and low, outfit, air, and alerts", report.Summary, report.SummaryData, true},
	{"hourly", "Hour by hour: the next 12 hours, or -hours or -day", report.WeatherHourly, report.HourlyData, false},
	{"week", "One line per day for the next 7 days", report.WeatherWeek, report.DaysData, false},
	{"daily", "Every NOAA field for each of the next 7 days", report.WeatherDaily, report.DaysData, false},
	{"alerts", "Active weather alerts and warnings", report.WeatherAlertsReport, report.AlertsData, false},
	{"air", "Air quality forecast by pollutant", report.AirQuality, report.AirData, true},
	{"clothing", "What to wair, with the full outfit scale", report.ClothingReport, report.ClothingData, true},
	{"outside", "Best time to be outside each day, within your comfort limits", report.OutsideReport, report.OutsideData, false},
}

// selected is the report this run prints.
var selected = reports[0]

// Location, cache, and output options
var zipCode string
var defaultZip string
var useCurrentLocation bool
var refresh bool
var jsonOutput bool
var showVersion bool

// alertStatus makes the exit status say whether alerts are active, for scripts.
var alertStatus bool

// Exit statuses for -exit-code. Others are 0 for success, 1 for a failure, 2 for a usage
// error, and 130 for Ctrl-C.
const (
	exitAlertActive   = 3
	exitAlertsUnknown = 4
)

// hourRange is which hours the hourly report shows.
var hourRange report.HourRange

// clearDefault is set by -default=ip: clear the saved default and use IP-based location.
var clearDefault bool

// ipZip is the -default value that clears the saved default.
const ipZip = "ip"

// options are the flags shown in usage, in order.
var options = []string{"zip", "default", "current", "refresh", "json", "hours", "day", "exit-code", "version"}

// optionArgs names the value each option takes in usage; the rest are switches.
var optionArgs = map[string]string{"zip": "CODE", "default": "CODE", "hours": "N", "day": "DAY"}

// notes collects non-fatal warnings raised while fetching.
// They're printed to stderr after the report so they don't garble the spinner line.
// Only the main goroutine appends to it.
var notes []string

// stopSpinner clears the spinner if one is running. It is safe to call more than once,
// from more than one goroutine.
var stopSpinner = func() {}

// hintError is an error with a suggestion printed on the line below it. The hint stays
// out of Error(), so a note that quotes the error stays on one line.
type hintError struct {
	error
	hint string
}

func (h hintError) Unwrap() error { return h.error }

// fatal stops the spinner, prints err (and any hint) to stderr, and exits.
func fatal(err error) {
	stopSpinner()
	fmt.Fprintf(os.Stderr, "vaporwair: %v\n", err)
	var h hintError
	if errors.As(err, &h) {
		fmt.Fprintln(os.Stderr, h.hint)
	}
	os.Exit(1)
}

// startSpinner shows an ASCII spinner and label on stderr until stopSpinner is called.
// It draws nothing when stderr isn't a terminal, so piped or redirected output stays clean.
func startSpinner(label string) {
	if !terminal.Is(os.Stderr) {
		return
	}
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		frames := `|/-\`
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for i := 0; ; i++ {
			fmt.Fprintf(os.Stderr, "\r%c %s", frames[i%len(frames)], label)
			select {
			case <-done:
				// A few extra spaces also cover the "^C" the terminal echoes on Ctrl-C.
				fmt.Fprintf(os.Stderr, "\r%s\r", strings.Repeat(" ", len(label)+4))
				return
			case <-tick.C:
			}
		}
	}()
	var once sync.Once
	stopSpinner = func() {
		once.Do(func() {
			close(done)
			<-finished
		})
	}
}

// spin shows a spinner that Ctrl-C clears, until the returned function is called.
func spin(label string) (stop func()) {
	startSpinner(label)
	restore := exitOnInterrupt(stopSpinner)
	return func() {
		stopSpinner()
		restore()
	}
}

// exitOnInterrupt makes Ctrl-C clear the spinner and exit at once, rather than leave a
// half-drawn spinner line behind. The returned function restores the default handling.
func exitOnInterrupt(stop func()) func() {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() {
		if _, ok := <-sig; ok {
			stop()
			os.Exit(130) // 128 + SIGINT, as a shell reports it
		}
	}()
	return func() {
		signal.Stop(sig)
		close(sig)
	}
}

// getIPGeoData retrieves geolocation data from IP address.
func getIPGeoData() (geolocation.Coordinates, error) {
	geoData, err := geolocation.GetGeoData(geolocation.IPAPIAddress)
	if err != nil {
		return geolocation.Coordinates{}, hintError{fmt.Errorf("locating by IP address: %w", err), "Try a zip code instead: vaporwair -zip CODE"}
	}
	return geolocation.FormatCoordinates(geoData), nil
}

// zipCoordinates returns a zip code's coordinates. When a forecast was already saved for
// the zip, it reuses the coordinates saved with it rather than looking them up again.
func zipCoordinates(appConfig storage.AppConfig, zip string) (geolocation.Coordinates, error) {
	pc, err := storage.LoadCallInfo(appConfig.CacheFile(storage.SavedCallFileName))
	if err == nil && pc.ForZip(zip) && pc.Coordinates.Latitude != "" && pc.Coordinates.Longitude != "" {
		return pc.Coordinates, nil
	}
	geoData, err := geolocation.GetGeoDataFromZip(geolocation.ZipCodeAPIAddress, zip)
	if err != nil {
		return geolocation.Coordinates{}, err
	}
	return geolocation.FormatCoordinates(geoData), nil
}

// request is a run's resolved asks: the zip to serve, whether -current asks for an IP
// location, whether -refresh skips a fresh cache, and whether a failed zip lookup may
// fall back to the IP location.
type request struct {
	cache.Request
	fallback bool
}

// resolveRequest reads the location and cache flags once and returns the request.
// An empty Zip with ByIP false asks for the IP location, as no flag or default does.
func resolveRequest(appConfig storage.AppConfig) request {
	r := request{Request: cache.Request{Refresh: refresh}}
	switch {
	case useCurrentLocation:
		r.ByIP = true
	case zipCode != "":
		r.Zip = zipCode
	case appConfig.Config.DefaultZipCode != "":
		r.Zip = appConfig.Config.DefaultZipCode
		// A saved default may fall back to IP; one just given with -default may not.
		r.fallback = defaultZip == ""
	}
	return r
}

// clearDefaultHint tells how to drop a saved default that cannot be used.
const clearDefaultHint = "Clear it with: vaporwair -default=ip"

// checkSavedDefault validates a request that came from the config file's default zip
// code. Flags and places are checked as they are read; the config file is edited by
// hand, and its zip code names a cache directory.
func checkSavedDefault(req request) error {
	if !req.fallback {
		return nil
	}
	if err := geolocation.ValidateZip(req.Zip); err != nil {
		return hintError{fmt.Errorf("default in the config file: %w", err), clearDefaultHint}
	}
	return nil
}

// GetCoordinates retrieves coordinates for the resolved request. The bool reports whether
// the coordinates came from an IP lookup rather than a zip code.
// Priority: 1) -current flag (IP), 2) -zip flag, 3) default zip (-default or config), 4) IP geolocation
func GetCoordinates(appConfig storage.AppConfig, req request) (geolocation.Coordinates, bool, error) {
	if req.ByIP {
		coords, err := getIPGeoData()
		return coords, true, err
	}

	if req.Zip != "" {
		return zipFromRequest(appConfig, req)
	}

	coords, err := getIPGeoData()
	return coords, true, err
}

// zipFromRequest returns a zip code's coordinates. A saved default that fails to look up
// falls back to IP. An explicit -zip or -default does not: a -default would be saved
// after a run that never used it.
func zipFromRequest(appConfig storage.AppConfig, req request) (geolocation.Coordinates, bool, error) {
	coords, err := zipCoordinates(appConfig, req.Zip)
	if err == nil || !req.fallback {
		return coords, false, err
	}
	coords, ipErr := getIPGeoData()
	if ipErr != nil {
		return coords, false, err
	}
	notes = append(notes, fmt.Sprintf("Could not use default zip code %s (%v); used IP-based location", req.Zip, err))
	return coords, true, nil
}

// printBanner prints the name banner that heads the usage text.
func printBanner(w io.Writer) {
	fmt.Fprint(w, "\nV A P O R W A I R\n\n")
}

// PrintHeader prints a one-line header: location, time, and cache age when served from cache.
// A zero cachedAt means the forecast was just fetched; stale marks an expired cache shown
// because fetching failed. byIP marks a location found from the IP address.
func PrintHeader(r *report.Renderer, t time.Time, c geolocation.Coordinates, cachedAt time.Time, stale, byIP bool) {
	parts := []string{}
	if place := strings.TrimSpace(c.City + " " + c.Zip); place != "" {
		if byIP {
			place += " (via IP)"
		}
		parts = append(parts, r.Bold(place))
	}
	parts = append(parts, t.Format("Mon Jan 2, 15:04 MST"))
	if !cachedAt.IsZero() {
		age := t.Sub(cachedAt)
		switch {
		case age < time.Minute:
			parts = append(parts, "cached just now")
		case age < time.Hour:
			parts = append(parts, fmt.Sprintf("cached %dm ago", int(age.Minutes())))
		default:
			parts = append(parts, fmt.Sprintf("cached %dh ago", int(age.Hours())))
		}
		if stale {
			parts[len(parts)-1] += " (offline)"
		}
	}
	fmt.Fprintln(r.Out, strings.Join(parts, " | "))
	fmt.Fprintln(r.Out)
}

// PrintNotes prints any warnings collected while fetching to stderr, after the report,
// so they never end up in piped or redirected output.
func PrintNotes() {
	if len(notes) > 0 && !jsonOutput {
		fmt.Fprintln(os.Stderr)
	}
	for _, n := range notes {
		fmt.Fprintln(os.Stderr, "Note: "+n)
	}
}

// newFlagSet defines the options. The flag package's own error and usage output is off:
// main prints a short error, or the full usage for -help.
func newFlagSet() *flag.FlagSet {
	fs := flag.NewFlagSet("vaporwair", flag.ContinueOnError)
	fs.StringVar(&zipCode, "zip", "", "Weather for a US zip code or saved place, this once")
	fs.StringVar(&defaultZip, "default", "", "Make a zip code or place your default (-default=ip clears it)")
	fs.BoolVar(&useCurrentLocation, "current", false, "Use IP-based location this once")
	fs.BoolVar(&refresh, "refresh", false, "Skip the 5-minute cache and fetch fresh forecasts")
	fs.BoolVar(&jsonOutput, "json", false, "Print the report's data as JSON")
	fs.IntVar(&hourRange.Count, "hours", 0, fmt.Sprintf("Hours the hourly report shows (1-%d; default %d)", report.MaxHours, report.DefaultHourlyLimit))
	fs.StringVar(&hourRange.Day, "day", "", "Day the hourly report shows: today, tomorrow, or a weekday")
	fs.BoolVar(&alertStatus, "exit-code", false, fmt.Sprintf("Exit %d if an alert is active, %d if alerts can't be checked", exitAlertActive, exitAlertsUnknown))
	fs.BoolVar(&showVersion, "version", false, "Print the version")
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	return fs
}

// printUsage prints the help text: what vaporwair is, examples, reports, and options.
func printUsage(w io.Writer, fs *flag.FlagSet) {
	printBanner(w)
	fmt.Fprintln(w, "Weather and air quality reports for US locations, from NOAA and EPA AirNow.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage: vaporwair [report] [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	for _, ex := range [][2]string{
		{"vaporwair", "Today's forecast for your location"},
		{"vaporwair hourly -zip=10001", "The next 12 hours in New York, this once"},
		{"vaporwair hourly -day=sat", "Saturday, hour by hour"},
		{"vaporwair -default=05401", "Make Burlington, VT your default location"},
		{"vaporwair summary -json", "The summary as JSON, for scripts"},
	} {
		fmt.Fprintf(w, "  %-28s %s\n", ex[0], ex[1])
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Reports:")
	for i, r := range reports {
		desc := r.desc
		if i == 0 {
			desc += " (default)"
		}
		fmt.Fprintf(w, "  %-10s %s\n", r.name, desc)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Options:")
	for _, name := range options {
		f := fs.Lookup(name)
		arg := ""
		if a, ok := optionArgs[name]; ok {
			arg = " " + a
		}
		fmt.Fprintf(w, "  %-14s %s\n", "-"+name+arg, f.Usage)
	}
	fmt.Fprintln(w)
	if dir, err := storage.ConfigDir(); err == nil {
		fmt.Fprintf(w, "Config: %s (API key, places, comfort limits)\n", storage.Tilde(filepath.Join(dir, storage.ConfigFileName)))
	}
	fmt.Fprintf(w, "Docs and issues: %s\n", docsURL)
}

// setupConfiguration initializes the configuration directory and loads API keys.
func setupConfiguration() (storage.AppConfig, error) {
	appConfig, err := storage.InitializeAppConfig()
	if err != nil {
		return appConfig, err
	}

	// Explain a missing AirNow key once, at setup. Later runs get a one-line note
	// only on reports with an air quality line to fill; insights and clothing leave air out.
	if appConfig.Config.AirNowAPIKey == "" {
		configFile := storage.Tilde(appConfig.ConfigFile())
		if appConfig.FirstRun {
			fmt.Fprintln(os.Stderr, "No AirNow API key: air quality data will not be available.")
			fmt.Fprintln(os.Stderr, "Get a free key at https://docs.airnowapi.org/account/request/")
			fmt.Fprintln(os.Stderr, "and add it to "+configFile)
			fmt.Fprintln(os.Stderr)
		} else if selected.name == "air" || selected.name == "summary" {
			notes = append(notes, "Air quality off: no AirNow API key in "+configFile)
		}
	}

	return appConfig, nil
}

// wantsAir reports whether to ask for air quality: the selected report shows it, and there
// is the key and zip code AirNow needs.
func wantsAir(config storage.Config, coords geolocation.Coordinates) bool {
	return selected.air && config.AirNowAPIKey != "" && coords.Zip != ""
}

// fetchAir retrieves the air quality forecast. It is nil when it was not fetched, which
// the cache keeps apart from an empty forecast.
func fetchAir(coords geolocation.Coordinates, config storage.Config) ([]air.Forecast, error) {
	if !wantsAir(config, coords) {
		return nil, nil
	}
	forecast, err := air.GetForecast(air.BuildAirNowURL(air.AirNowAddress, coords.Zip, config.AirNowAPIKey))
	if err != nil {
		return nil, err
	}
	return forecast, nil
}

// noteNoAir notes why a report has no air quality.
func noteNoAir(reason any) {
	notes = append(notes, fmt.Sprintf("Air quality unavailable: %v", reason))
}

// fetchForecasts retrieves weather and air quality forecasts for given coordinates at now.
func fetchForecasts(coords geolocation.Coordinates, config storage.Config, now time.Time) (weather.Forecast, []air.Forecast, error) {
	type airResult struct {
		forecast []air.Forecast
		err      error // reported in a note, not fatal
	}
	weatherChan := make(chan weather.Forecast, 1)
	airChan := make(chan airResult, 1)
	errChan := make(chan error, 2)

	go func() {
		forecast, err := weather.GetNOAAWeatherForecast(coords, now)
		if err != nil {
			errChan <- err
			return
		}
		weatherChan <- forecast
	}()

	go func() {
		forecast, err := fetchAir(coords, config)
		airChan <- airResult{forecast, err}
	}()

	select {
	case err := <-errChan:
		return weather.Forecast{}, nil, err
	case wf := <-weatherChan:
		ar := <-airChan
		if ar.err != nil {
			noteNoAir(ar.err)
		}
		return wf, ar.forecast, nil
	case <-time.After(30 * time.Second):
		return weather.Forecast{}, nil, errors.New("the weather service did not respond within 30 seconds")
	}
}

// loadCachedForecasts returns the saved entry when the cache policy accepts it for the
// request. allowStale is set when a fetch failed. An entry without an air forecast is
// still used; its Air is nil.
func loadCachedForecasts(p cache.Cache, req cache.Request, now time.Time, allowStale bool) (cache.Entry, bool) {
	entry, ok, _ := p.Lookup(req, now, allowStale) // the only error with ok is ErrNoAir
	return entry, ok
}

// source is where a loaded forecast came from.
type source int

const (
	fetched source = iota
	fromCache
	fromStaleCache // expired, but fetching failed
)

// loaded is the forecast a run shows and where it came from.
type loaded struct {
	cache.Entry
	source source
	// unsaved is true when the entry holds something the cache does not.
	unsaved bool
}

// cachedAt is when a cached forecast was saved, or the zero time for a fetched one.
func (l loaded) cachedAt() time.Time {
	if l.source == fetched {
		return time.Time{}
	}
	return l.Call.Time
}

// stale reports whether the forecast is an expired one, shown because fetching failed.
func (l loaded) stale() bool { return l.source == fromStaleCache }

// locationCache is the store for the location a forecast was fetched for, which is the IP
// location when a default zip code fell back to it.
func locationCache(appConfig storage.AppConfig, call storage.APICallInfo) cache.DiskStore {
	zip := call.Coordinates.Zip
	if call.ByIP {
		zip = ""
	}
	return cache.DiskStore{AppConfig: appConfig.ForLocation(zip)}
}

// load returns the forecast for a request: the cached one while it is fresh, else a
// fetched one, else, when fetching fails, the last one saved. An older forecast beats no
// forecast; the header marks it offline.
func load(appConfig storage.AppConfig, req request, now time.Time) (loaded, error) {
	appConfig = appConfig.ForLocation(req.Zip)
	policy := cache.Policy{Store: cache.DiskStore{AppConfig: appConfig}}
	if entry, ok := loadCachedForecasts(policy, req.Request, now, false); ok {
		return addMissingAir(loaded{Entry: entry, source: fromCache}, appConfig.Config), nil
	}

	entry, err := fetch(appConfig, req, now)
	if err == nil {
		return loaded{Entry: entry, source: fetched, unsaved: true}, nil
	}
	if entry, ok := loadCachedForecasts(policy, req.Request, now, true); ok {
		notes = append(notes, fmt.Sprintf("Showing the last saved forecast: %v", err))
		if entry.Air == nil && wantsAir(appConfig.Config, entry.Call.Coordinates) {
			noteNoAir("no cached air forecast")
		}
		return loaded{Entry: entry, source: fromStaleCache}, nil
	}
	return loaded{}, err
}

// addMissingAir fetches the air forecast a fresh cache entry lacks, because AirNow failed,
// there was no API key, or the report that saved it does not show air quality. The entry
// keeps its age.
func addMissingAir(f loaded, config storage.Config) loaded {
	coords := f.Call.Coordinates
	if f.Air != nil || !wantsAir(config, coords) {
		return f
	}
	defer spin("Fetching air quality...")()
	forecast, err := fetchAir(coords, config)
	if err != nil {
		noteNoAir(err)
		return f
	}
	f.Air, f.unsaved = forecast, true
	return f
}

// fetch locates the request and fetches its forecasts, with a spinner while it waits.
func fetch(appConfig storage.AppConfig, req request, now time.Time) (cache.Entry, error) {
	defer spin("Fetching forecast...")()

	coordinates, byIP, err := GetCoordinates(appConfig, req)
	if err != nil {
		return cache.Entry{}, err
	}
	wf, af, err := fetchForecasts(coordinates, appConfig.Config, now)
	if err != nil {
		return cache.Entry{}, err
	}
	call := storage.APICallInfo{Time: time.Now(), Coordinates: coordinates, ByIP: byIP}
	return cache.Entry{Call: call, Weather: wf, Air: af}, nil
}

// render prints the header, the selected report, and any notes; with -json, the report's
// data instead of its text. Every time shown is in the forecast's time zone.
// It returns the model it printed.
func render(r *report.Renderer, t time.Time, f loaded, settings report.Settings) report.Model {
	loc, err := report.Location(f.Weather, t.Location())
	if err != nil {
		notes = append(notes, fmt.Sprintf("Times are in this computer's time zone, not the forecast's: %v", err))
	}
	t = t.In(loc)
	r.Formatter = r.Formatter.In(loc)
	wf, af := report.DropPast(f.Weather, f.Air, t)
	m := report.BuildWith(wf, af, r.Formatter, settings)
	if jsonOutput {
		printJSON(r, t, f, m)
	} else {
		PrintHeader(r, t, f.Call.Coordinates, f.cachedAt(), f.stale(), f.Call.ByIP)
		selected.run(r, m)
	}
	r.Flush()
	PrintNotes()
	return m
}

// locationJSON is the "location" object in -json output.
type locationJSON struct {
	City      string  `json:"city"`
	Zip       string  `json:"zip"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	ByIP      bool    `json:"by_ip"`
}

// printJSON prints the selected report's data with what the header would say:
// where, when, and whether it came from the cache.
func printJSON(r *report.Renderer, t time.Time, f loaded, m report.Model) {
	data := selected.data(m)
	data["report"] = selected.name
	data["generated_at"] = t.Format(time.RFC3339)
	data["cached_at"] = nil
	if cachedAt := f.cachedAt(); !cachedAt.IsZero() {
		data["cached_at"] = cachedAt.In(t.Location()).Format(time.RFC3339)
	}
	data["offline"] = f.stale()
	c := f.Call.Coordinates
	lat, _ := strconv.ParseFloat(c.Latitude, 64)
	lon, _ := strconv.ParseFloat(c.Longitude, 64)
	data["location"] = locationJSON{City: c.City, Zip: c.Zip, Latitude: lat, Longitude: lon, ByIP: f.Call.ByIP}

	out, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		fatal(err)
	}
	r.Out.Write(append(out, '\n'))
}

// applyDefaultFlag puts -default into this run's config, so the location priority
// (-current, -zip, default, IP) treats it like a saved default.
func applyDefaultFlag(appConfig *storage.AppConfig) {
	switch {
	case clearDefault:
		appConfig.Config.DefaultZipCode = ""
	case defaultZip != "":
		appConfig.Config.DefaultZipCode = defaultZip
	}
}

// saveDefaultZip saves want as the default for later runs and says so, since a change to
// later runs should never be a surprise. saved is the default before this run, and an
// empty want clears it.
func saveDefaultZip(configFile, saved, want string) {
	if want == saved {
		return
	}
	if err := storage.UpdateDefaultZipCode(configFile, want); err != nil {
		fmt.Fprintf(os.Stderr, "Note: could not save the default zip code: %v\n", err)
		return
	}
	if want == "" {
		fmt.Fprintln(os.Stderr, "Note: default location cleared; vaporwair now uses IP location")
		return
	}
	fmt.Fprintf(os.Stderr, "Note: %s is now your default location (-default=ip clears it)\n", want)
}

// saveNewDefault saves a -default zip code once it is known to exist. A run that served
// it has already looked it up; otherwise it is looked up here, so a zip code that does
// not exist never becomes the default.
func saveNewDefault(appConfig storage.AppConfig, served storage.APICallInfo, saved, zip string) {
	if zip == "" || zip == saved {
		return
	}
	if !served.ForZip(zip) {
		if _, err := zipCoordinates(appConfig.ForLocation(zip), zip); err != nil {
			fmt.Fprintf(os.Stderr, "Note: your default location is unchanged; could not look up %s: %v\n", zip, err)
			return
		}
	}
	saveDefaultZip(appConfig.ConfigFile(), saved, zip)
}

// selectReport parses and checks args, and returns the chosen report. The report name may
// come before or after the options; with none, it is the default. "help" returns
// flag.ErrHelp, like -help.
func selectReport(fs *flag.FlagSet, args []string) (reportSpec, error) {
	if err := fs.Parse(args); err != nil {
		return reportSpec{}, reportFlagHint(args, err)
	}
	spec := reports[0]
	if fs.NArg() > 0 {
		name := fs.Arg(0)
		if name == "help" {
			return reportSpec{}, flag.ErrHelp
		}
		i := slices.IndexFunc(reports, func(r reportSpec) bool { return r.name == name })
		if i < 0 {
			if guess := suggestReport(name); guess != "" {
				return reportSpec{}, fmt.Errorf("unknown report %q; did you mean %q?", name, guess)
			}
			return reportSpec{}, fmt.Errorf("unknown report %q (reports: %s)", name, reportNames())
		}
		spec = reports[i]
		if err := fs.Parse(fs.Args()[1:]); err != nil {
			return reportSpec{}, reportFlagHint(args, err)
		}
		if fs.NArg() > 0 {
			return reportSpec{}, fmt.Errorf("choose one report; unexpected argument %q", fs.Arg(0))
		}
	}
	if err := checkHourFlags(fs, spec); err != nil {
		return reportSpec{}, err
	}
	return spec, checkLocationFlags(fs)
}

// hourlyReport is the only report -hours and -day apply to.
const hourlyReport = "hourly"

// checkHourFlags validates -hours and -day.
func checkHourFlags(fs *flag.FlagSet, spec reportSpec) error {
	given := givenFlags(fs)
	if !given["hours"] && !given["day"] {
		return nil
	}
	if spec.name != hourlyReport {
		return fmt.Errorf("-hours and -day are for the %s report: vaporwair %s -day=tomorrow", hourlyReport, hourlyReport)
	}
	if given["hours"] && given["day"] {
		return errors.New("choose one range: -hours or -day")
	}
	if given["hours"] && (hourRange.Count < 1 || hourRange.Count > report.MaxHours) {
		return fmt.Errorf("-hours must be from 1 to %d", report.MaxHours)
	}
	if given["day"] {
		if _, err := report.ParseDay(hourRange.Day, time.Now()); err != nil {
			return fmt.Errorf("-day: %w", err)
		}
	}
	return nil
}

// givenFlags is the set of flags on the command line.
func givenFlags(fs *flag.FlagSet) map[string]bool {
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	return given
}

// reportFlags maps report-like flags (-s, -w, -alerts) to the report of that name. Reports
// are chosen by name, so these are not options; -h is help.
var reportFlags = map[string]string{
	"d": "daily", "w": "week", "a": "air", "c": "clothing",
	"i": "insights", "s": "summary", "alerts": "alerts",
}

// reportFlagHint turns a parse error caused by a report-like flag in args into one that
// names the report to run instead. Any other error, and -help, is returned unchanged.
func reportFlagHint(args []string, err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return err
	}
	for _, arg := range args {
		if arg == "--" {
			break
		}
		name, ok := strings.CutPrefix(arg, "-")
		if !ok {
			continue
		}
		name, _, _ = strings.Cut(strings.TrimPrefix(name, "-"), "=")
		if r, ok := reportFlags[name]; ok {
			return fmt.Errorf("-%s is not an option; reports are chosen by name: vaporwair %s", name, r)
		}
	}
	return err
}

// isPlaceName reports whether a location is a saved place's name rather than a zip code.
func isPlaceName(location string) bool {
	return location != "" && unicode.IsLetter([]rune(location)[0])
}

// checkZipOrPlace validates a zip code. A place name passes: resolvePlace checks it once
// the config is loaded.
func checkZipOrPlace(location string) error {
	if isPlaceName(location) {
		return nil
	}
	return geolocation.ValidateZip(location)
}

// resolvePlace returns the zip code for a location: a saved place's, or the location
// itself when it is not a place name.
func resolvePlace(config storage.Config, location string) (string, error) {
	if !isPlaceName(location) {
		return location, nil
	}
	zip, ok := config.Place(location)
	if !ok {
		names := slices.Sorted(maps.Keys(config.Places))
		if len(names) == 0 {
			return "", hintError{fmt.Errorf("unknown place %q; no places are saved", location),
				`Add one to the config file: "places": {"` + location + `": "05401"}`}
		}
		return "", fmt.Errorf("unknown place %q (places: %s)", location, strings.Join(names, ", "))
	}
	if err := geolocation.ValidateZip(zip); err != nil {
		return "", fmt.Errorf("place %q in the config file: %w", location, err)
	}
	return zip, nil
}

// resolvePlaces replaces place names given to -zip and -default with their zip codes.
func resolvePlaces(config storage.Config) error {
	var zipErr, defaultErr error
	zipCode, zipErr = resolvePlace(config, zipCode)
	defaultZip, defaultErr = resolvePlace(config, defaultZip)
	return cmp.Or(zipErr, defaultErr)
}

// checkLocationFlags validates -zip and -default before anything is fetched or saved.
func checkLocationFlags(fs *flag.FlagSet) error {
	given := givenFlags(fs)
	if given["zip"] {
		if strings.EqualFold(zipCode, ipZip) {
			return errors.New("-zip takes a zip code; use -current for IP location, or -default=ip to clear your default")
		}
		if err := checkZipOrPlace(zipCode); err != nil {
			return fmt.Errorf("-zip: %w", err)
		}
		if useCurrentLocation {
			return errors.New("choose one location: -zip or -current")
		}
	}
	if given["default"] {
		if strings.EqualFold(defaultZip, ipZip) {
			defaultZip, clearDefault = "", true
		} else if err := checkZipOrPlace(defaultZip); err != nil {
			return fmt.Errorf("-default: %w", err)
		}
	}
	return nil
}

// suggestReport returns the report name most like name, or "" when none is close:
// one within two edits ("hourl", "weekly"), or else the only one sharing name's first
// four letters ("clothes"). The suggestion is shown, never run.
func suggestReport(name string) string {
	name = strings.ToLower(name)
	best, bestDist := "", 3
	for _, r := range reports {
		if d := editDistance(name, r.name); d < bestDist {
			best, bestDist = r.name, d
		}
	}
	if best != "" || len(name) < 4 {
		return best
	}
	var matches []string
	for _, r := range reports {
		if strings.HasPrefix(r.name, name[:4]) {
			matches = append(matches, r.name)
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}

// editDistance is the Levenshtein distance between a and b.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// reportNames lists the report names for error messages.
func reportNames() string {
	names := make([]string, len(reports))
	for i, r := range reports {
		names[i] = r.name
	}
	return strings.Join(names, ", ")
}

// alertExitCode is the exit status for -exit-code. A stale forecast can show that an alert
// is active, but not that none is, since one may have been issued after it was saved.
func alertExitCode(m report.Model, stale bool) int {
	switch {
	case len(m.Alerts) > 0:
		return exitAlertActive
	case m.AlertsUnavailable || stale:
		return exitAlertsUnknown
	default:
		return 0
	}
}

// main orchestrates the application flow: setup, caching, fetching, and reporting.
func main() {
	t := time.Now()
	r := report.NewRenderer(os.Stdout, report.GetTerminalWidth(), time.Now, report.DetectColor())
	dialer.UserAgent = "vaporwair/" + version + " (" + docsURL + ")"
	fs := newFlagSet()
	spec, err := selectReport(fs, os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		printUsage(os.Stdout, fs)
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "vaporwair: %v\nRun 'vaporwair help' for usage.\n", err)
		os.Exit(2)
	}
	if showVersion {
		fmt.Println("vaporwair " + version)
		return
	}
	selected = spec

	// Setup configuration first (may prompt for user input)
	appConfig, err := setupConfiguration()
	if err != nil {
		fatal(err)
	}
	if err := resolvePlaces(appConfig.Config); err != nil {
		fatal(err)
	}
	savedDefault := appConfig.Config.DefaultZipCode
	applyDefaultFlag(&appConfig)
	// Clearing needs nothing from the forecast, so it holds even when the run fails.
	if clearDefault {
		saveDefaultZip(appConfig.ConfigFile(), savedDefault, "")
	}

	req := resolveRequest(appConfig)
	if err := checkSavedDefault(req); err != nil {
		fatal(err)
	}
	f, err := load(appConfig, req, t)
	if err != nil {
		fatal(err)
	}
	m := render(r, t, f, report.Settings{Hours: hourRange, Comfort: appConfig.Config.Comfort})
	// Saved after printing, so the report never waits on the disk.
	if f.unsaved {
		if err := locationCache(appConfig, f.Call).Save(f.Entry); err != nil {
			fmt.Fprintf(os.Stderr, "Note: could not save the forecast cache: %v\n", err)
		}
	}
	saveNewDefault(appConfig, f.Call, savedDefault, defaultZip)
	if alertStatus {
		os.Exit(alertExitCode(m, f.stale()))
	}
}
