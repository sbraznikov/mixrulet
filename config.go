package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type filters struct {
	Min      string `toml:"min_duration"`
	Keywords []string
	duration float64
}
type source struct {
	Name, Kind, URL string
	Filters         filters
}
type config struct {
	Directory   string
	Days, Limit int
	Audio       struct{ Selector, Format, Quality string }
	Filters     filters
	Sources     []source
}

func readConfig(path, home string) (config, error) {
	c := config{Directory: "~/Music/Mixes", Days: 7, Limit: 50}
	c.Audio.Selector, c.Audio.Format = "ba/b", "best"
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	if err = toml.NewDecoder(f).DisallowUnknownFields().Decode(&c); err != nil {
		return c, err
	}
	if strings.HasPrefix(c.Directory, "~/") {
		c.Directory = filepath.Join(home, c.Directory[2:])
	}
	if !filepath.IsAbs(c.Directory) || c.Days < 1 || c.Days > 36500 || c.Limit < 0 {
		return c, fmt.Errorf("use an absolute directory, days between 1 and 36500, and a nonnegative limit")
	}
	if len(c.Sources) == 0 {
		return c, fmt.Errorf("add at least one [[sources]] block to %s", path)
	}
	if c.Filters.Min == "" {
		c.Filters.Min = "20m"
	}
	if c.Filters.Keywords == nil {
		c.Filters.Keywords = []string{"mix", "set", "session"}
	}
	for i := range c.Sources {
		s := &c.Sources[i]
		u, err := url.Parse(s.URL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return c, fmt.Errorf("invalid URL for source %d", i+1)
		}
		if s.Name == "" {
			s.Name = s.URL
		}
		if s.Kind == "" {
			s.Kind = guessKind(u)
		}
		switch s.Kind {
		case "channel", "collection", "track":
		default:
			return c, fmt.Errorf("%s: unknown source kind %q", s.Name, s.Kind)
		}
		if s.Filters.Min == "" {
			s.Filters.Min = c.Filters.Min
		}
		if s.Filters.Keywords == nil {
			s.Filters.Keywords = c.Filters.Keywords
		}
		d, err := time.ParseDuration(s.Filters.Min)
		if err != nil || d < 0 {
			return c, fmt.Errorf("%s: invalid min_duration", s.Name)
		}
		s.Filters.duration = d.Seconds()
	}
	return c, nil
}

func guessKind(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	p := strings.Trim(u.Path, "/")
	if host == "youtu.be" || host == "on.soundcloud.com" {
		return "track"
	}
	if host == "soundcloud.com" || strings.HasSuffix(host, ".soundcloud.com") {
		if strings.Contains(p, "/sets/") {
			return "collection"
		}
		if !strings.Contains(p, "/") || strings.HasSuffix(p, "/tracks") {
			return "channel"
		}
		return "track"
	}
	if p == "playlist" {
		return "collection"
	}
	if strings.HasPrefix(p, "@") || strings.HasPrefix(p, "channel/") || strings.HasPrefix(p, "user/") || strings.HasPrefix(p, "c/") {
		return "channel"
	}
	return "track"
}
