# mixrulet

**Keep a local playlist of fresh mixes from YouTube and SoundCloud.**

Mixrulet checks your favorite channels, profiles, and playlists with [yt-dlp](https://github.com/yt-dlp/yt-dlp). It saves audio to `~/Music/Mixes` and rebuilds `recent.m3u` on each run. Older files stay in your library.

Schedule a daily run, then open the playlist in any M3U player. With [cliamp](https://github.com/bjarneo/cliamp), you can shuffle this week's additions with one command.

```sh
cliamp --shuffle ~/Music/Mixes/recent.m3u
```

[Install](#install) · [Configure](#configure) · [Schedule](#schedule) · [Design](DESIGN.md)

## Install

Build on macOS with Go 1.23 or later. Mixrulet needs yt-dlp, FFmpeg, and ffprobe on your PATH. Deno is recommended for YouTube. If you use Homebrew, you can install the dependencies and build from source as follows.

```sh
brew install go yt-dlp ffmpeg deno
git clone https://github.com/sbraznikov/mixrulet.git
cd mixrulet
mkdir -p ~/.local/bin ~/.config/mixrulet
go build -o ~/.local/bin/mixrulet .
cp -n config.example.toml ~/.config/mixrulet/config.toml
export PATH="$HOME/.local/bin:$PATH"
```

The export applies to the current shell. Add it to your shell profile if needed. Install cliamp separately if you want to use the playback commands below.

## First run

Append one block per source to `~/.config/mixrulet/config.toml`. Replace the examples with your own URLs. Only download recordings you have permission to save.

```toml
[[sources]]
url = "https://www.youtube.com/@example/videos"

[[sources]]
url = "https://soundcloud.com/example/sets/example"
```

Preview the matches, then download them. The preview fetches metadata and leaves your library, download history, and playlist untouched.

```sh
mixrulet --dry-run
mixrulet
```

Open `~/Music/Mixes/recent.m3u` for recent additions or run `cliamp ~/Music/Mixes` to play the full library.

## Configure

Only the source URLs are required. The [example configuration](config.example.toml) shows the defaults and per-source overrides.

| Setting | Default | Purpose |
| --- | --- | --- |
| `directory` | `~/Music/Mixes` | Audio and playlist destination |
| `days` | `7` | Publication window and playlist window |
| `limit` | `50` | Maximum entries checked per channel. Set to `0` for unlimited scans |
| `filters.min_duration` | `"20m"` | Minimum track length |
| `filters.keywords` | `["mix", "set", "session"]` | Match any whole word or phrase in the title, ignoring case. Use `[]` to disable |
| `audio.selector` | `"ba/b"` | [yt-dlp format selector](https://github.com/yt-dlp/yt-dlp#format-selection) |
| `audio.format` | `"best"` | Output audio format |
| `audio.quality` | Unset | Encoding quality when converting audio, such as `"192K"` |

**Publication date** determines which tracks qualify for download from a channel or playlist. **Date added** determines which files appear in `recent.m3u`. For example, a ten-year-old mix downloaded today from a direct link appears near the top of the playlist. A week later, the file stays on disk and drops out of the playlist.

Mixrulet infers the source type from its URL. Set `kind` inside a source block to override it.

- `"track"` handles a direct link and skips the date, duration, and title filters.
- `"channel"` checks the first entries in the order the platform returns them. Increase `limit` for prolific channels.
- `"collection"` scans an entire playlist or set. Use this explicitly for shortened SoundCloud playlist links.

Override either filter for a single source. This example accepts any title and requires at least 45 minutes of audio.

```toml
[[sources]]
url = "https://www.youtube.com/playlist?list=EXAMPLE"

[sources.filters]
min_duration = "45m"
keywords = []
```

## Schedule

For a daily run at 09:00 on macOS with Homebrew, add these lines using `crontab -e`.

```cron
PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin
0 9 * * * "$HOME/.local/bin/mixrulet" >> "$HOME/Library/Logs/mixrulet.log" 2>&1
```

The download archive lives at `~/.local/share/mixrulet/archive.txt`. Deleting an audio file leaves its archive entry intact. Every regular run refreshes the playlist, even when there are no new downloads.

Exit codes are `0` for success, `1` for a partial failure, and `2` for a setup or startup error.

## Tests

```sh
go vet ./...
go test ./...
```

The integration test serves one second of silence and cover art over local HTTP, then checks the downloaded file with ffprobe. Use `go test -short ./...` to skip it.

## License

Licensed under the [MIT License](LICENSE).
