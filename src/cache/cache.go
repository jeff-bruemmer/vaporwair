// This package decides whether a saved forecast may serve a run.
package cache

import (
	"errors"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/storage"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

const (
	// FreshWindow is how long a saved forecast serves without a fetch.
	FreshWindow = storage.CacheTimeoutMinutes * time.Minute
	// StaleLimit is the oldest saved forecast shown when a fetch fails. Older than
	// this, most of the hourly forecast has already passed.
	StaleLimit = 24 * time.Hour
	// ClockSkew is how far in the future a save time may be, for small clock adjustments.
	// Past this the clock was wrong, so the forecast's real age is unknown.
	ClockSkew = time.Minute
)

// ErrNoAir reports that the saved air forecast is missing while the rest of the entry
// is usable.
var ErrNoAir = errors.New("no saved air forecast")

// Request is what a run asks of the cache: the zip to serve, whether the run asks for
// an IP location with -current, and whether -refresh asks to skip a fresh entry.
// An empty Zip with ByIP false asks for the IP location's saved entry.
type Request struct {
	Zip     string
	ByIP    bool
	Refresh bool
}

// Entry is one saved forecast set: the call info that vouches for it, the weather
// forecast, and the air quality forecast, which is nil when it could not be fetched.
type Entry struct {
	Call    storage.APICallInfo
	Weather weather.Forecast
	Air     []air.Forecast
}

// Store loads and saves cache entries. The disk adapter reads and writes the cache
// files, and a test can use an in-memory adapter.
type Store interface {
	Load() (Entry, error)
	Save(Entry) error
}

// Cache answers whether a saved entry may serve a request.
type Cache interface {
	Lookup(req Request, now time.Time, allowStale bool) (Entry, bool, error)
}

// Policy applies the cache rules to a Store.
type Policy struct {
	Store Store
}

// Lookup returns the saved entry when it is fresh and for the requested location.
// -refresh and -current skip it entirely. With allowStale (a fetch failed), an entry
// past FreshWindow is accepted up to StaleLimit old, even after -refresh; -current
// still never uses it, since the cache may be for elsewhere.
// A missing air forecast keeps the entry and reports ErrNoAir.
func (p Policy) Lookup(req Request, now time.Time, allowStale bool) (Entry, bool, error) {
	if req.ByIP || (req.Refresh && !allowStale) {
		return Entry{}, false, nil
	}

	entry, err := p.Store.Load()
	if err != nil && !errors.Is(err, ErrNoAir) {
		return Entry{}, false, nil
	}

	age := now.Sub(entry.Call.Time)
	if age < -ClockSkew {
		return Entry{}, false, nil
	}
	if age >= FreshWindow && (!allowStale || age > StaleLimit) {
		return Entry{}, false, nil
	}
	if !matches(req, entry.Call) {
		return Entry{}, false, nil
	}
	return entry, true, err
}

// matches reports whether the saved call info is for the requested location.
func matches(req Request, call storage.APICallInfo) bool {
	if req.Zip == "" {
		return call.ByIP
	}
	return call.ForZip(req.Zip)
}

// DiskStore is the Store adapter over the cache files in a storage.AppConfig.
type DiskStore struct {
	AppConfig storage.AppConfig
}

// Load reads the call info, weather, and air forecast. Missing air is reported with
// ErrNoAir so the caller can note it and still use the rest.
func (d DiskStore) Load() (Entry, error) {
	call, err := storage.LoadCallInfo(d.AppConfig.CacheFile(storage.SavedCallFileName))
	if err != nil {
		return Entry{}, err
	}
	wf, err := storage.LoadSavedWeather(d.AppConfig.CacheFile(storage.SavedWeatherFileName))
	if err != nil {
		return Entry{}, err
	}
	// Air is saved as null when it was never fetched, unlike an empty list from AirNow.
	af, err := storage.LoadSavedAir(d.AppConfig.CacheFile(storage.SavedAirFileName))
	if err != nil || af == nil {
		return Entry{Call: call, Weather: wf}, ErrNoAir
	}
	return Entry{Call: call, Weather: wf, Air: af}, nil
}

// Save writes the entry's forecasts and call info through the storage cache.
func (d DiskStore) Save(entry Entry) error {
	return storage.SaveForecasts(d.AppConfig, entry.Call.Coordinates, entry.Call.ByIP, entry.Weather, entry.Air, entry.Call.Time)
}
