package geocode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/cartodeck/cartodeck/services/api/internal/models"
)

// LookupAddress resolves a street address into (lat, lng) using OpenStreetMap Nominatim.
// Returns nil coordinates without failing if offline or no match is found.
func LookupAddress(ctx context.Context, address string) (*float64, *float64) {
	if address == "" {
		return nil, nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	endpoint := "https://nominatim.openstreetmap.org/search?format=json&limit=1&q=" + url.QueryEscape(address)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, nil
	}
	req.Header.Set("User-Agent", "CartoDeck-OpenSource/1.0")

	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, nil
	}
	defer resp.Body.Close()

	var results []struct {
		Lat string `json:"lat"`
		Lon string `json:"lon"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil || len(results) == 0 {
		return nil, nil
	}

	latVal, err1 := strconv.ParseFloat(results[0].Lat, 64)
	lngVal, err2 := strconv.ParseFloat(results[0].Lon, 64)
	if err1 != nil || err2 != nil {
		return nil, nil
	}
	return &latVal, &lngVal
}

// BuildOutdoorLinks generates OpenStreetMap, Google Maps, and Apple Maps links.
func BuildOutdoorLinks(lat, lng *float64, address string) models.OutdoorLinks {
	if lat != nil && lng != nil {
		return models.OutdoorLinks{
			OSMURL:        fmt.Sprintf("https://www.openstreetmap.org/?mlat=%.6f&mlon=%.6f#map=18/%.6f/%.6f", *lat, *lng, *lat, *lng),
			GoogleMapsURL: fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%.6f,%.6f", *lat, *lng),
			AppleMapsURL:  fmt.Sprintf("https://maps.apple.com/?daddr=%.6f,%.6f", *lat, *lng),
		}
	}
	if address != "" {
		q := url.QueryEscape(address)
		return models.OutdoorLinks{
			OSMURL:        "https://www.openstreetmap.org/search?query=" + q,
			GoogleMapsURL: "https://www.google.com/maps/search/?api=1&query=" + q,
			AppleMapsURL:  "https://maps.apple.com/?q=" + q,
		}
	}
	return models.OutdoorLinks{}
}
