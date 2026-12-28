package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type runner struct {
	config
	now     time.Time
	dry     bool
	archive string
	seen    map[string]bool
}

type entry struct {
	ID, Title, URL string
	Page           string `json:"webpage_url"`
	Key            string `json:"extractor_key"`
	IE             string `json:"ie_key"`
	Date           string `json:"upload_date"`
	Live           string `json:"live_status"`
	Duration       *float64
	Timestamp      float64
}

func (e entry) key() string {
	return strings.ToLower(first(e.IE, e.Key)) + " " + e.ID
}
func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
func words(s string) string {
	return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ") + " "
}

// An incomplete flat entry can still be ruled out without a second request.
func (r runner) check(e entry, f filters) (reject, missing bool) {
	if e.Live == "is_live" || e.Live == "is_upcoming" {
		return true, false
	}
	if len(f.Keywords) > 0 {
		if e.Title == "" {
			missing = true
		} else {
			title := words(e.Title)
			match := false
			for _, kw := range f.Keywords {
				if strings.Contains(title, words(kw)) {
					match = true
					break
				}
			}
			if !match {
				return true, false
			}
		}
	}
	if e.Duration == nil {
		missing = missing || f.duration > 0
	} else if *e.Duration < f.duration {
		return true, false
	}
	if e.Timestamp > 0 {
		t := time.Unix(int64(e.Timestamp), 0)
		return t.After(r.now) || t.Before(r.now.Add(-time.Duration(r.Days)*24*time.Hour)), missing
	}
	if _, err := time.Parse("20060102", e.Date); err != nil {
		return false, true
	}
	today := r.now.UTC()
	return e.Date < today.AddDate(0, 0, 1-r.Days).Format("20060102") || e.Date > today.Format("20060102"), missing
}

func command(args ...string) *exec.Cmd {
	cmd := exec.Command("yt-dlp", append([]string{"--ignore-config"}, args...)...)
	cmd.Stderr = os.Stderr
	return cmd
}

func (r runner) list(s source, visit func(entry)) error {
	args := []string{"--dump-json", "--simulate"}
	if s.Kind == "track" {
		args = append(args, "--no-playlist", "--playlist-end", "1")
	} else {
		args = append(args, "--flat-playlist", "--lazy-playlist")
		if s.Kind == "channel" && r.Limit > 0 {
			args = append(args, "--playlist-end", strconv.Itoa(r.Limit))
		}
	}
	cmd := command(append(args, "--", s.URL)...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	dec := json.NewDecoder(out)
	for {
		var e entry
		err = dec.Decode(&e)
		if err == io.EOF {
			break
		}
		if err != nil {
			out.Close()
			cmd.Wait()
			return err
		}
		visit(e)
	}
	return cmd.Wait()
}

func (r runner) process(s source) bool {
	selected, skipped, failed := 0, 0, 0
	problem := func(id string, err error) { failed++; fmt.Fprintf(os.Stderr, "%s %s: %v\n", s.Name, id, err) }
	err := r.list(s, func(e entry) {
		if r.seen[e.key()] {
			skipped++
			return
		}
		link := first(e.Page, e.URL)
		if s.Kind == "track" {
			link = first(e.Page, s.URL)
		} else {
			reject, missing := r.check(e, s.Filters)
			if reject {
				skipped++
				return
			}
			if !strings.HasPrefix(link, "https://") && !strings.HasPrefix(link, "http://") {
				problem(e.ID, fmt.Errorf("missing track URL"))
				return
			}
			if missing {
				b, err := command("--no-playlist", "--simulate", "--dump-json", "--", link).Output()
				if err != nil {
					problem(e.ID, err)
					return
				}
				var full entry
				if err = json.Unmarshal(b, &full); err != nil {
					problem(e.ID, err)
					return
				}
				e = full
				reject, missing = r.check(e, s.Filters)
				if reject || r.seen[e.key()] {
					skipped++
					return
				}
				if missing {
					problem(e.ID, fmt.Errorf("missing required metadata"))
					return
				}
			}
		}
		if e.ID == "" {
			problem(link, fmt.Errorf("missing track ID"))
			return
		}
		if !r.dry {
			if err := r.download(link); err != nil {
				problem(e.ID, err)
				return
			}
		}
		r.seen[e.key()] = true
		selected++
		fmt.Println("+", e.Title)
	})
	if err != nil {
		problem("", err)
	}
	fmt.Printf("%s: %d selected, %d skipped, %d errors\n", s.Name, selected, skipped, failed)
	return failed == 0
}

func (r runner) download(link string) error {
	template := r.now.Format(time.DateOnly) + " - %(artist,uploader|Unknown).40s - %(title).85s [%(extractor_key)s-%(id)s].%(ext)s"
	args := []string{"--no-playlist", "--playlist-end", "1", "--no-progress", "-f", r.Audio.Selector, "-x", "--audio-format", r.Audio.Format,
		"--embed-metadata", "--download-archive", r.archive, "-P", r.Directory, "-P", "temp:" + filepath.Join(r.Directory, ".tmp"), "-o", template}
	if r.Audio.Quality != "" {
		args = append(args, "--audio-quality", r.Audio.Quality)
	}
	cmd := command(append(args, "--embed-thumbnail", "--", link)...)
	var log bytes.Buffer
	cmd.Stderr = io.MultiWriter(os.Stderr, &log)
	err := cmd.Run()
	_, detail, postprocess := strings.Cut(log.String(), "ERROR: Postprocessing:")
	if err != nil && postprocess && strings.Contains(strings.ToLower(detail), "thumbnail") {
		fmt.Fprintln(os.Stderr, "retrying without artwork")
		return command(append(args, "--", link)...).Run()
	}
	return err
}
