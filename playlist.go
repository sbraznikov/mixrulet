package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var audioName = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2} - .+ \[.+-.+\]\.(aac|alac|flac|m4a|mp3|ogg|opus|wav|webm|mka|vorbis)$`)

func playlist(dir string, now time.Time, days int) error {
	items, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	first, last := now.AddDate(0, 0, 1-days).Format(time.DateOnly), now.Format(time.DateOnly)
	var names []string
	for _, item := range items {
		n := item.Name()
		if item.Type().IsRegular() && audioName.MatchString(n) && !strings.ContainsRune(n, '\r') && n[:10] >= first && n[:10] <= last {
			names = append(names, n)
		}
	}
	// ReadDir already sorts names within a day.
	sort.SliceStable(names, func(i, j int) bool { return names[i][:10] > names[j][:10] })
	f, err := os.CreateTemp(dir, ".recent-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	for _, n := range names {
		if _, err = f.WriteString(n + "\n"); err != nil {
			f.Close()
			return err
		}
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "recent.m3u"))
}
