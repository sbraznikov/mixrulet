package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	dry := flag.Bool("dry-run", false, "preview matching tracks without downloading audio")
	version := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *version {
		fmt.Println("mixrulet 0.1.0")
		return
	}
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	home, err := os.UserHomeDir()
	if err == nil {
		err = run(home, *dry, time.Now())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if err == partial {
			os.Exit(1)
		}
		os.Exit(2)
	}
}

var partial = fmt.Errorf("sync completed with errors")

func run(home string, dry bool, now time.Time) error {
	c, err := readConfig(filepath.Join(home, ".config/mixrulet/config.toml"), home)
	if err != nil {
		return err
	}
	for _, name := range []string{"yt-dlp", "ffmpeg", "ffprobe"} {
		if _, err = exec.LookPath(name); err != nil {
			return err
		}
	}
	state := filepath.Join(home, ".local/share/mixrulet")
	r := runner{config: c, now: now, dry: dry, archive: filepath.Join(state, "archive.txt"), seen: map[string]bool{}}
	if !dry {
		for _, dir := range []string{state, c.Directory} {
			if err = os.MkdirAll(dir, 0755); err != nil {
				return err
			}
		}
		lock, err := os.OpenFile(filepath.Join(state, "lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return err
		}
		defer lock.Close()
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return fmt.Errorf("library is busy: %w", err)
		}
	}
	data, err := os.ReadFile(r.archive)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		r.seen[strings.TrimSpace(line)] = true
	}
	failed := false
	for _, s := range c.Sources {
		if !r.process(s) {
			failed = true
		}
	}
	if !dry {
		if err = playlist(c.Directory, now, c.Days); err != nil {
			fmt.Fprintln(os.Stderr, err)
			failed = true
		}
	}
	if failed {
		return partial
	}
	return nil
}
