# Contributing

```
go build        # builds ./vaporwair
go test ./...
```

## Constraints

- Only the Go standard library.
- One report per run.
- Output is black and white, and ASCII only.

## Layout

`vaporwair.go` is the command: it parses flags, picks the location, fetches or loads forecasts, and calls a report. The packages in `src/`:

| Package | Job |
| --- | --- |
| `air` | Fetches air quality forecasts from AirNow |
| `weather` | Fetches forecasts, alerts, and observations from the NWS API |
| `geolocation` | Finds coordinates from an IP address or a US zip code, and validates zip codes |
| `dialer` | Sends every request, with a timeout. Its errors name the host, never the URL, which can carry an API key |
| `cache` | Decides whether a saved forecast may serve a run: fresh, stale, or a miss |
| `storage` | Reads and writes the config file and the forecast cache. Every write is atomic |
| `report` | Builds one model from the API data, and renders it as text or JSON |
| `comfort` | Finds the most comfortable stretch of hours, for the `outside` report |
| `sun` | Computes sunrise and sunset from coordinates and a date |
| `terminal` | Tells a terminal from a pipe, and measures its width |

## A fetch

1. A fresh cache entry for the location serves the run with no network call. `-current` always fetches, since you may have moved.
2. Otherwise vaporwair finds coordinates, reusing the ones saved for a zip code.
3. It asks NOAA for the forecast grid point, then fetches the daily forecast, hourly forecast, alerts, and observations concurrently, alongside AirNow for reports that show air quality.
4. Each request gets 10 seconds, and the weather forecast 30 seconds in all.
5. A failed alerts request does not fail the run; the report notes that alerts could not be checked.
6. If the fetch fails, a stale cache entry up to a day old serves the run.

## Golden files

`src/report/testdata/golden/` holds the exact text of each report, and `TestGoldenReports` compares every byte. When you change output on purpose, edit the golden file to match.

## Releases

The version is the `version` constant in `vaporwair.go`.
