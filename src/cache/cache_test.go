package cache

import (
	"errors"
	"testing"
	"time"

	"github.com/jeff-bruemmer/vaporwair/src/air"
	"github.com/jeff-bruemmer/vaporwair/src/geolocation"
	"github.com/jeff-bruemmer/vaporwair/src/storage"
	"github.com/jeff-bruemmer/vaporwair/src/weather"
)

// memoryStore is a Store adapter that holds one entry in memory.
type memoryStore struct {
	entry Entry
	err   error
}

func (m memoryStore) Load() (Entry, error) { return m.entry, m.err }
func (m memoryStore) Save(Entry) error     { return nil }

// cachedEntry returns an entry saved age before now for a location.
func cachedEntry(now time.Time, age time.Duration, zip string, byIP bool) Entry {
	return Entry{
		Call: storage.APICallInfo{
			Time:        now.Add(-age),
			Coordinates: geolocation.Coordinates{City: "Burlington", Zip: zip},
			ByIP:        byIP,
		},
		Weather: weather.Forecast{Timezone: "America/New_York"},
		Air:     []air.Forecast{},
	}
}

// Policy.Lookup answers fresh, stale, and miss for the same rules the CLI used:
// five fresh minutes, a 24-hour stale limit, and a zip only serving its own cache.
func TestPolicyLookup(t *testing.T) {
	now := time.Date(2026, time.January, 2, 15, 0, 0, 0, time.UTC)
	const zip = "05401"
	tests := []struct {
		name       string
		age        time.Duration
		savedByIP  bool
		savedZip   string
		req        Request
		allowStale bool
		want       bool
	}{
		{"fresh entry is a hit", time.Minute, false, zip, Request{Zip: zip}, false, true},
		{"expired entry is a miss", 2 * time.Hour, false, zip, Request{Zip: zip}, false, false},
		{"stale within the limit is a hit", 2 * time.Hour, false, zip, Request{Zip: zip}, true, true},
		{"stale past the limit is a miss", 25 * time.Hour, false, zip, Request{Zip: zip}, true, false},
		{"a small clock adjustment is still a hit", -30 * time.Second, false, zip, Request{Zip: zip}, false, true},
		{"an entry from the future is a miss", -24 * time.Hour, false, zip, Request{Zip: zip}, false, false},
		{"an entry from the future is not stale either", -24 * time.Hour, false, zip, Request{Zip: zip}, true, false},
		{"refresh skips a fresh entry", time.Minute, false, zip, Request{Zip: zip, Refresh: true}, false, false},
		{"a zip mismatch is a miss", time.Minute, false, zip, Request{Zip: "10001"}, false, false},
		{"an IP entry is not used for a zip", time.Minute, true, "", Request{Zip: zip}, false, false},
		{"an IP request never uses the cache", time.Minute, false, zip, Request{ByIP: true}, true, false},
		{"a zip entry is not used for IP", time.Minute, false, zip, Request{}, false, false},
		{"an IP entry is used for IP", time.Minute, true, "", Request{}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := memoryStore{entry: cachedEntry(now, tt.age, tt.savedZip, tt.savedByIP)}
			p := Policy{Store: store}
			_, got, err := p.Lookup(tt.req, now, tt.allowStale)
			if err != nil {
				t.Fatalf("Lookup error: %v", err)
			}
			if got != tt.want {
				t.Errorf("Lookup = %v, want %v", got, tt.want)
			}
		})
	}
}

// A missing air forecast keeps the entry and reports the gap, so the run can note it.
func TestPolicyLookupMissingAir(t *testing.T) {
	now := time.Date(2026, time.January, 2, 15, 0, 0, 0, time.UTC)
	e := cachedEntry(now, time.Minute, "05401", false)
	p := Policy{Store: memoryStore{entry: e, err: ErrNoAir}}
	got, ok, err := p.Lookup(Request{Zip: "05401"}, now, false)
	if !ok || got.Weather.Timezone != e.Weather.Timezone {
		t.Errorf("Lookup = %+v, %v; want the entry without air", got, ok)
	}
	if !errors.Is(err, ErrNoAir) {
		t.Errorf("Lookup error = %v, want ErrNoAir", err)
	}
}

// A store that cannot read the cache is a miss, not a fatal error.
func TestPolicyLookupStoreError(t *testing.T) {
	now := time.Date(2026, time.January, 2, 15, 0, 0, 0, time.UTC)
	p := Policy{Store: memoryStore{err: errors.New("unreadable")}}
	if _, ok, err := p.Lookup(Request{Zip: "05401"}, now, false); ok || err != nil {
		t.Errorf("Lookup = %v, %v; want a plain miss", ok, err)
	}
}

// The disk store tells air that was never fetched from an empty answer.
func TestDiskStoreMissingAir(t *testing.T) {
	store := DiskStore{AppConfig: storage.AppConfig{CacheDir: t.TempDir()}}
	for _, tt := range []struct {
		name string
		air  []air.Forecast
		want error
	}{
		{"never fetched", nil, ErrNoAir},
		{"empty answer", []air.Forecast{}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := store.Save(Entry{Air: tt.air}); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Load(); !errors.Is(err, tt.want) {
				t.Errorf("Load error = %v, want %v", err, tt.want)
			}
		})
	}
}
