# How mixrulet works

Mixrulet runs once per invocation. Cron can schedule it on macOS, and a local player can open the resulting playlist independently. The [README](README.md) covers installation and [configuration](config.example.toml).

## Source selection

Mixrulet reads `~/.config/mixrulet/config.toml` and infers the source type from each URL unless the user specifies `kind`.

| Source | Scan depth | Publication window | Title and duration filters |
| --- | --- | --- | --- |
| YouTube channel or SoundCloud profile | First 50 entries by default | Last 7 days | Both apply |
| YouTube playlist or SoundCloud set | Entire list | Last 7 days | Both apply |
| Direct track link | One entry | Any date | Skipped |

The channel limit trades coverage for speed. Set `limit = 0` to scan all entries. Playlists can be unordered, so an old entry never ends a scan. The publication date belongs to the recording, regardless of when someone added it to a playlist.

Each source inherits the global filters. A field in `[sources.filters]` replaces only that field. An empty keyword list disables title matching. Matching ignores case and treats punctuation and spaces as word boundaries, so “Sunset” does not match “set”. The duration threshold is inclusive.

The run captures the current time once. With an exact timestamp, the default window covers the previous 168 hours through that instant. With only a publication date, it covers today and the previous six UTC dates. Collection scans skip active and upcoming live streams.

## Processing a run

1. Validate the configuration and locate yt-dlp, ffmpeg, and ffprobe. A regular run creates the library and state directories and takes a nonblocking file lock to prevent overlapping writes.
2. Load `~/.local/share/mixrulet/archive.txt` and process sources sequentially. Go invokes yt-dlp directly with `--ignore-config` so personal yt-dlp settings do not affect the run.
3. Stream collection entries as JSON with `--flat-playlist --lazy-playlist --dump-json`. Skip archived entries and reject clear mismatches before fetching more details. If a candidate lacks required fields, request its full metadata. Report any remaining gaps and leave the entry eligible for a later run.
4. For direct links, use `--no-playlist` and limit extraction to one item. Check the archive even when filters are disabled.
5. Download each match into the library, staging temporary files in `.tmp`. yt-dlp records successful downloads in its archive. The extractor and track ID identify duplicates across sources on the same platform. Copies on different platforms have separate IDs.
6. Rebuild the playlist and report counts for each source. A failed track or source does not prevent the remaining work.

A dry run performs discovery and filtering without writing files. Its in-memory set also suppresses duplicate matches during the preview.

## Audio and artwork

The default options are `-f "ba/b" -x --audio-format best --embed-metadata --embed-thumbnail`. yt-dlp uses ffprobe to inspect the stream and FFmpeg to extract audio, copying the stream when possible. Mixrulet passes `--audio-quality` only when configured.

Available metadata and artwork depend on the source and output container. If yt-dlp reports a thumbnail postprocessing error, mixrulet retries without embedding artwork.

## Building recent.m3u

The local date at the start of the filename records when the mix entered the library. The platform and ID distinguish recordings with the same title.

```text
2026-12-26 - Artist - Winter Mix [Youtube-ID].m4a
```

Every regular run scans the library for completed audio files matching this naming pattern. By default, the playlist includes today and the previous six local calendar dates. The same `days` setting controls both this window and the publication window. Entries are sorted by descending date, then alphabetically within each day.

The UTF-8 playlist contains one relative path per line. [cliamp resolves these paths relative to the playlist](https://github.com/bjarneo/cliamp/blob/v2.3.0/resolve/m3u.go#L122-L136). Mixrulet writes a temporary file in the same directory and renames it over `recent.m3u` only after a successful close. An empty selection produces an empty playlist. Older recordings stay on disk.
