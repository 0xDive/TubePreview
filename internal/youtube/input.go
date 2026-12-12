package youtube

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var videoID = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")
var localeID = regexp.MustCompile("^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8}){0,2}$")

//go:embed locales.json
var localeJSON []byte

func Locales() []string {
	var values []string
	if err := json.Unmarshal(localeJSON, &values); err != nil {
		panic(err)
	}
	return values
}

func ValidID(id string) bool { return videoID.MatchString(id) }

// A copied YouTube card can supply a variant that public pages no longer
// advertise. Keep this input narrower than the set of URLs trusted from pages.
var signedCard = regexp.MustCompile(`^https://i\.ytimg\.com/vi/([A-Za-z0-9_-]{11})/hq720_custom_[1-3]\.jpg\?sqp=[A-Za-z0-9_=-]+&rs=[A-Za-z0-9_-]+$`)

func CardInput(input string) (string, Candidate) {
	input = strings.TrimSpace(input)
	if len(input) <= 2048 {
		if match := signedCard.FindStringSubmatch(input); match != nil {
			return match[1], Candidate{URL: input, Provider: "input-card"}
		}
	}
	return "", Candidate{}
}

func ParseVideoID(input string) (string, error) {
	input = strings.TrimSpace(input)
	if id, _ := CardInput(input); id != "" {
		return id, nil
	}
	if ValidID(input) {
		return input, nil
	}
	if len(input) > 2048 {
		return "", errors.New("input is too long")
	}
	u, err := url.Parse(input)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Port() != "" || u.Opaque != "" {
		return "", errors.New("enter a YouTube video URL or an 11-character video ID")
	}
	host := strings.ToLower(u.Hostname())
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	var id string
	switch host {
	case "youtu.be":
		if len(parts) == 1 {
			id = parts[0]
		}
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "www.youtube-nocookie.com":
		if u.Path == "/watch" {
			id = u.Query().Get("v")
		}
		if len(parts) == 2 && slices.Contains([]string{"shorts", "live", "embed"}, parts[0]) {
			id = parts[1]
		}
	}
	if !ValidID(id) {
		return "", errors.New("unsupported YouTube video URL")
	}
	return id, nil
}

func ValidLocale(value string) bool { return localeID.MatchString(value) }

func ValidateLocales(values []string) ([]string, error) {
	result := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if !ValidLocale(v) {
			return nil, errors.New("invalid locale code")
		}
		if !seen[v] {
			seen[v] = true
			result = append(result, v)
		}
	}
	return result, nil
}
