# V A P O R W A I R

Weather and air quality reports in your terminal, fast. Weather comes from the free [National Weather Service API](https://www.weather.gov/documentation/services-web-api), air quality from [EPA AirNow](https://airnow.gov/).

```
$ vaporwair
Burlington 05401 | Tue Oct 6, 19:11 EDT

== WEATHER ALERTS ==============================================================
Alert:    ! FROST ADVISORY | Wed 00:00-05:00 (starts in 4h)
What:     Temperatures as low as 33 will result in frost formation.
Details:  vaporwair alerts

== TONIGHT =====================================================================
Mostly clear, with a low around 37. Southwest wind 3 to 9 mph.

== CURRENT CONDITIONS ==========================================================
Temperature:         51F
Low Tonight:         37F
High Wednesday:      61F
Daylight Wednesday:  06:57-18:23
Humidity:            44%
Dewpoint:            30F
Wind:                7 mph from NW
Air Quality:         30 AQI (OZONE) - Good
Observed:            KBTV at 18:54

== WHAT TO WAIR ================================================================
Outfit:   Heavy jacket or coat with layers underneath

== NEXT FEW HOURS ==============================================================
Time   Temp  Feels  Wind  Conditions
       F     F      mph
20:00  48    46     5 NW  Clear
21:00  45    45     3 W   Mostly Clear
22:00  43    43     3 W
```

## Install

Linux and macOS, with [Go](https://go.dev/dl/):

```
go install github.com/jeff-bruemmer/vaporwair@latest
```

Make sure `$(go env GOPATH)/bin` is in your `$PATH`.

The first run asks for a free [AirNow API key](https://docs.airnowapi.org/). It is optional: without one, everything except air quality works, and you can add it to the [config file](#config) later.

To uninstall:

```
rm "$(go env GOPATH)/bin/vaporwair"
rm -rf ~/.config/vaporwair ~/.cache/vaporwair
```

## Reports

```
vaporwair [report] [options]
```

| Report | Shows |
| --- | --- |
| `insights` (default) | Today's forecast, current conditions, outfit, and the next few hours |
| `summary` | A few lines: now, high and low, outfit, air quality, and alerts |
| `hourly` | Hour by hour: the next 12 hours, or `-hours=48`, or `-day=sat` |
| `week` | One line per day for the next 7 days |
| `daily` | Every NOAA field and the full narrative for each of the next 7 days |
| `alerts` | Full text of active NWS watches, warnings, and advisories |
| `air` | Air quality forecast by pollutant |
| `clothing` | The outfit for the coldest it will feel today, with the full scale |
| `outside` | Each day's most comfortable stretch, within [limits you set](#config) |

| Option | Effect |
| --- | --- |
| `-zip CODE` | Use a zip code or saved place, this once |
| `-default CODE` | Make a zip code or saved place your default; `-default=ip` clears it |
| `-current` | Use your IP-based location, this once |
| `-refresh` | Skip the cache |
| `-json` | Print the report's data as JSON |
| `-hours N` | Hours in the hourly report (1-168) |
| `-day DAY` | Day in the hourly report: `today`, `tomorrow`, or a weekday |
| `-exit-code` | Report alerts in the exit status |

`vaporwair help` prints the same lists.

What the reports don't say for themselves:

- Times are local to the place, not to your computer.
- Current conditions are what the nearest station measured, named on the Observed line. Without a reading from the last 90 minutes, that line is missing and the conditions are the forecast for this hour.
- After about 6pm, insights and summary show tonight's low and tomorrow's high.
- In `week`, Precip is the higher of the day's chance and the following night's, and Wind is the top of NOAA's range.
- The outfit covers the hours until midnight: at least 3, at most 12.
- Air quality shows as `pending` until AirNow publishes the day's forecast, typically by late morning.
- When no stretch is comfortable, `outside` shows the hours that miss your limits by the least.

## Location

Each run picks its location in this order:

1. `-current`: your IP-based location
2. `-zip CODE`
3. Your default, set with `-default CODE`
4. Your IP-based location

The header says `(via IP)` when the location came from your IP address.

## Config

`~/.config/vaporwair/config.json`:

```json
{
  "airnowapikey": "YOUR-KEY",
  "defaultzipcode": "05401",
  "places": {"home": "05401", "work": "10001"},
  "comfort": {
    "feelslow": 40, "feelshigh": 75, "windmax": 15, "precipmax": 20,
    "windowhours": 2, "daylight": true
  }
}
```

- `places` names zip codes, for use anywhere a zip code goes: `vaporwair -zip=work`.
- `comfort` sets the limits for `outside`. The values above are the defaults. `windowhours` is the shortest stretch worth going out for, and `"daylight": false` allows hours after dark.

Environment variables:

- `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`: move the config file and the cache.
- `NO_COLOR`: turns off bold section titles.
- `COLUMNS`: the report width when output is piped (at most 80).
- `HTTPS_PROXY`, `NO_PROXY`: route requests through a proxy.

## Scripting

Reports print to stdout; notes, warnings, and errors print to stderr.

`-json` prints any report's data as JSON:

```
$ vaporwair summary -json | jq -r '"\(.now.temp_f)F \(.now.conditions)"'
57F Chance Rain Showers
```

Key names carry their units, times are RFC 3339, and a value that is not reported is `null`. `alerts` is `[]` when none are active and `null` when they could not be checked.

Exit statuses:

| Status | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Failure, such as a forecast that can't be fetched |
| 2 | Usage error |
| 3 | An alert is active (with `-exit-code`) |
| 4 | Alerts could not be checked (with `-exit-code`) |
| 130 | Interrupted with Ctrl-C |

To hear about each new alert once, run this from cron, replacing `echo` with your notifier:

```sh
#!/bin/sh
seen="$HOME/.cache/vaporwair-seen-alerts"
report=$(vaporwair alerts -json -exit-code)
case $? in
  0) rm -f "$seen" ;;
  3) events=$(printf '%s\n' "$report" | jq -r '.alerts[].event') || exit 1
     [ "$events" = "$(cat "$seen" 2>/dev/null)" ] && exit
     printf '%s\n' "$events" > "$seen"
     echo "Weather alert: $events" ;;
esac
```

## Cache and privacy

Forecasts are cached for 5 minutes per location, in `~/.cache/vaporwair/`. The header shows the age of cached data, and `-refresh` skips the cache. When a fetch fails, vaporwair shows the last saved forecast, up to a day old, and marks the header `(offline)`.

Vaporwair contacts only these services, and collects no analytics:

| Service | When | What it receives |
| --- | --- | --- |
| api.weather.gov (NOAA) | Every fetch | Your location's coordinates |
| www.airnowapi.org (EPA AirNow) | Fetches for insights, summary, air, and clothing, with an API key | Your zip code and API key |
| ipwho.is | IP-based location | Your IP address |
| api.zippopotam.us | The first time you ask for a zip code | The zip code |

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE)
