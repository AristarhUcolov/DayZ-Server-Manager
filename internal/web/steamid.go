// Copyright (c) 2026 Aristarh Ucolov.
package web

// Steam64 IDs from what an admin has at hand: the page of the player on Steam.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	reSteamProfile = regexp.MustCompile(`(?i)steamcommunity\.com/profiles/(\d{17})`)
	reSteamVanity  = regexp.MustCompile(`(?i)steamcommunity\.com/id/([A-Za-z0-9_-]{2,64})`)
	reSteamXML     = regexp.MustCompile(`<steamID64>(\d{17})</steamID64>`)

	// A page with a name of the player's own choosing does not hold the
	// number: Steam tells it. (A variable for the tests.)
	steamVanityURL = "https://steamcommunity.com/id/%s/?xml=1"
)

// errNoProfile: Steam knows no profile by that name.
var errNoProfile = errors.New("no such Steam profile")

// steam64Of turns a link to a Steam profile into its Steam64 ID. Anything else
// — an ID, a player's name — comes back as it is.
func steam64Of(ctx context.Context, s string) (string, error) {
	s = strings.TrimSpace(s)
	if m := reSteamProfile.FindStringSubmatch(s); m != nil {
		return m[1], nil
	}
	m := reSteamVanity.FindStringSubmatch(s)
	if m == nil {
		return s, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(steamVanityURL, m[1]), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (dayz-manager; +https://github.com/)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("steam returned %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if id := reSteamXML.FindSubmatch(body); id != nil {
		return string(id[1]), nil
	}
	return "", errNoProfile
}

// steamLinkError answers a request whose link to a profile led nowhere.
func steamLinkError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNoProfile) {
		authError(w, http.StatusBadRequest, "steam.err.noProfile", nil)
		return
	}
	authError(w, http.StatusBadGateway, "steam.err.link", map[string]interface{}{"message": err.Error()})
}
