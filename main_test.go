package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0755); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func TestRun(t *testing.T) {
	home := t.TempDir()
	put(t, home+"/.config/mixrulet/config.toml", `
[[sources]]
url="https://youtube.com/@example/videos"
[sources.filters]
min_duration="30m"
[[sources]]
url="https://soundcloud.com/user/sets/test"
[[sources]]
url="https://youtu.be/direct"
`)
	put(t, home+"/bin/yt-dlp", `#!/bin/sh
case "$*" in
 *--download-archive*)
 echo "$*" >> "$HOME/downloads"
 case "$*" in
 *direct*) echo "youtube direct" >> "$HOME/.local/share/mixrulet/archive.txt" ;;
 *) echo "youtube ok" >> "$HOME/.local/share/mixrulet/archive.txt" ;;
 esac;;
 *direct*) echo '{"id":"direct","extractor_key":"Youtube","title":"Short","duration":5,"upload_date":"20010101"}';;
 *--flat-playlist*)
 echo '{"id":"old","ie_key":"Youtube","title":"Old Mix","duration":3600,"upload_date":"20261221"}'
 echo '{"id":"bad","ie_key":"Youtube","title":"Sunset","duration":3600}'
 echo '{"id":"ok","ie_key":"Youtube","url":"https://example.org/ok","title":"МИКС 1","duration":1200}';;
 *) echo '{"id":"ok","extractor_key":"Youtube","title":"МИКС 1","duration":1200,"upload_date":"20261222"}';;
esac`)
	t.Setenv("HOME", home)
	t.Setenv("PATH", home+"/bin:"+os.Getenv("PATH"))
	if err := run(home, true, now); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"Music", ".local", "downloads"} {
		if _, err := os.Stat(home + "/" + p); !os.IsNotExist(err) {
			t.Fatal(p)
		}
	}
	for i := 0; i < 2; i++ {
		if err := run(home, false, now); err != nil {
			t.Fatal(err)
		}
	}
	log := read(t, home+"/downloads")
	if strings.Count(log, "\n") != 2 || !strings.Contains(log, "/ok") || !strings.Contains(log, "direct") {
		t.Fatal(log)
	}
}

func TestPlaylist(t *testing.T) {
	dir := t.TempDir()
	names := []string{"2026-12-28 - Микс 1 [Youtube-a].opus", "2026-12-22 - A [Soundcloud-2].mp3", "2026-12-21 - Old [Youtube-x].m4a", "2026-12-28 - Unfinished [Youtube-y].mp3.part"}
	for _, n := range names {
		put(t, filepath.Join(dir, n), "")
	}
	if err := playlist(dir, now, 7); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir+"/recent.m3u"); got != names[0]+"\n"+names[1]+"\n" {
		t.Fatal(got)
	}
	if err := playlist(dir, now.AddDate(0, 0, 7), 7); err != nil {
		t.Fatal(err)
	}
	if read(t, dir+"/recent.m3u") != "" {
		t.Fatal("stale playlist")
	}
	read(t, dir+"/"+names[0])
}

func TestLocalAudio(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	home := t.TempDir()
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "anullsrc", "-t", "1", home+"/silence.mp3")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	if b, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64", "-frames:v", "1", home+"/cover.jpg").CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	server := httptest.NewServer(http.FileServer(http.Dir(home)))
	defer server.Close()
	put(t, home+"/index.html", fmt.Sprintf(`<html><head><title>silence</title><meta property="og:image" content="%s/cover.jpg"></head><body><audio src="%s/silence.mp3"></audio></body></html>`, server.URL, server.URL))
	put(t, home+"/.config/mixrulet/config.toml", fmt.Sprintf("[[sources]]\nurl=%q\n", server.URL+"/"))
	if err := run(home, false, now); err != nil {
		t.Fatal(err)
	}
	dir := home + "/Music/Mixes/"
	name := strings.TrimSpace(read(t, dir+"recent.m3u"))
	if !strings.HasSuffix(name, ".mp3") {
		t.Fatal(name)
	}
	b, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format_tags=title:stream_disposition=attached_pic", dir+name).CombinedOutput()
	if err != nil || !strings.Contains(string(b), "silence") || !strings.Contains(string(b), "attached_pic=1") {
		t.Fatal(err, string(b))
	}
}

func TestFilters(t *testing.T) {
	home := t.TempDir()
	put(t, home+"/config.toml", `
[[sources]]
url="https://youtube.com/@example"
[sources.filters]
keywords=[]
[[sources]]
url="https://soundcloud.com/example"
`)
	c, err := readConfig(home+"/config.toml", home)
	if err != nil {
		t.Fatal(err)
	}
	r := runner{config: c, now: now}
	duration := 1200.0
	e := entry{Title: "Sunset", Timestamp: float64(now.Add(-168 * time.Hour).Unix()), Duration: &duration}
	if reject, missing := r.check(e, c.Sources[0].Filters); reject || missing {
		t.Fatal("empty keywords")
	}
	if reject, _ := r.check(e, c.Sources[1].Filters); !reject {
		t.Fatal("substring")
	}
	e.Title = "Deep SET!"
	if reject, missing := r.check(e, c.Sources[1].Filters); reject || missing {
		t.Fatal("boundary")
	}
	e.Timestamp--
	if reject, _ := r.check(e, c.Sources[1].Filters); !reject {
		t.Fatal("too old")
	}
}
