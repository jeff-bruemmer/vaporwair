# SRC Directory

## Air

Contains the data structures and utilities for retrieving forecasts from the AirNow API.

## cache

Decides whether a saved forecast may serve a run: fresh, stale, or a miss.

## comfort

Finds the most comfortable stretch of hours to be outside, given limits from the config file.

## dialer

Sends every API request, with a timeout, and rewrites network failures for people (naming the host, never the URL, which can carry an API key).

## geolocation

Finds coordinates from an IP address (ipwho.is) or a US zip code (api.zippopotam.us), and validates zip codes.

## report

Formats data from API calls into specific reports for display in terminal.

## storage

Reads and writes the config file and the forecast cache, in the XDG config and cache directories. Every write is atomic.

## sun

Computes sunrise and sunset from coordinates and a date.

## terminal

Tells a terminal from a pipe, a file, or /dev/null, to decide whether to prompt or style output. Measures the terminal's width.

## weather

Contains the data structures and utilities for retrieving weather forecasts from the NOAA National Weather Service API.
