package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/ldgnu/minitone/internal/models"
)

type Client struct {
	timeout time.Duration
}

func New() *Client {
	return &Client{timeout: 15 * time.Second}
}

// Available reports whether yt-dlp is installed (YouTube search/resolve need it).
func (c *Client) Available() bool { return YtDlpAvailable() }

// UnavailableReason explains, in one short line, why YouTube cannot be used.
func (c *Client) UnavailableReason() string {
	if YtDlpAvailable() {
		return ""
	}
	return "yt-dlp not installed"
}

// YtDlpAvailable reports whether the yt-dlp binary can be found in PATH.
func YtDlpAvailable() bool {
	_, err := exec.LookPath("yt-dlp")
	return err == nil
}

func (c *Client) Search(query string, limit int) ([]models.Song, error) {
	return c.SearchContext(context.Background(), query, limit)
}

func (c *Client) SearchContext(ctx context.Context, query string, limit int) ([]models.Song, error) {
	if limit <= 0 {
		limit = 10
	}
	if !YtDlpAvailable() {
		return nil, fmt.Errorf("yt-dlp not found in PATH (install it to search YouTube)")
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "yt-dlp",
		"--flat-playlist",
		"--dump-single-json",
		"--no-warnings",
		"--no-playlist",
		fmt.Sprintf("ytsearch%d:%s", limit, query),
	)
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return c.searchFallback(ctx, query, limit)
	}

	var result struct {
		Entries []struct {
			Title     string  `json:"title"`
			ID        string  `json:"id"`
			Duration  float64 `json:"duration"`
			Webpage   string  `json:"webpage_url"`
			Thumbnail string  `json:"thumbnail"`
			Channel   string  `json:"channel"`
			Uploader  string  `json:"uploader"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(out, &result); err != nil || len(result.Entries) == 0 {
		return c.searchFallback(ctx, query, limit)
	}

	songs := make([]models.Song, 0, len(result.Entries))
	for _, e := range result.Entries {
		if e.ID == "" {
			continue
		}
		artist := e.Channel
		if artist == "" {
			artist = e.Uploader
		}
		url := e.Webpage
		if url == "" {
			url = "https://www.youtube.com/watch?v=" + e.ID
		}
		songs = append(songs, models.Song{
			ID:        "yt:" + models.Sanitize(e.ID),
			Source:    models.SourceYouTube,
			SourceID:  models.Sanitize(e.ID),
			Title:     models.Sanitize(e.Title),
			Artist:    models.Sanitize(artist),
			Duration:  int(e.Duration),
			URL:       models.Sanitize(url),
			Thumbnail: ytThumbnail(e.ID),
		})
	}
	return songs, nil
}

func (c *Client) searchFallback(ctx context.Context, query string, limit int) ([]models.Song, error) {
	cmd := exec.CommandContext(ctx, "yt-dlp",
		"--print", "%(title)s\t%(id)s\t%(channel)s\t%(duration)s\t%(thumbnail)s",
		"--no-warnings",
		fmt.Sprintf("ytsearch%d:%s", limit, query),
	)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("yt-dlp search: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var songs []models.Song
	for _, line := range lines {
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		id := strings.TrimSpace(parts[1])
		if id == "" {
			continue
		}
		artist := ""
		if len(parts) > 2 {
			artist = strings.TrimSpace(parts[2])
		}
		dur := 0
		if len(parts) > 3 {
			fmt.Sscanf(strings.TrimSpace(parts[3]), "%d", &dur)
		}
		songs = append(songs, models.Song{
			ID:        "yt:" + models.Sanitize(id),
			Source:    models.SourceYouTube,
			SourceID:  models.Sanitize(id),
			Title:     models.Sanitize(strings.TrimSpace(parts[0])),
			Artist:    models.Sanitize(artist),
			Duration:  dur,
			Thumbnail: ytThumbnail(id),
			URL:       "https://www.youtube.com/watch?v=" + id,
		})
	}
	return songs, nil
}

// MediaInfo is what yt-dlp tells us about the chosen stream: its URL and the
// quality the player bar can show.
type MediaInfo struct {
	Title   string
	URL     string
	Format  string
	Bitrate int
}

// Resolve returns title and direct stream URL for a YouTube page URL.
func (c *Client) Resolve(url string) (string, string, error) {
	return c.ResolveContext(context.Background(), url)
}

func (c *Client) ResolveContext(ctx context.Context, url string) (string, string, error) {
	info, err := c.ResolveInfoContext(ctx, url)
	return info.Title, info.URL, err
}

// ResolveInfoContext is ResolveContext plus the codec and bitrate yt-dlp chose.
func (c *Client) ResolveInfoContext(ctx context.Context, url string) (MediaInfo, error) {
	if !YtDlpAvailable() {
		return MediaInfo{}, fmt.Errorf("yt-dlp not found in PATH (install it to play from YouTube)")
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "yt-dlp",
		"-f", "bestaudio/best",
		"--print", "%(title)s",
		"--print", "%(url)s",
		"--print", "%(acodec)s",
		"--print", "%(abr)s",
		"--no-warnings",
		"--no-playlist",
		url,
	)
	out, err := cmd.Output()
	if err != nil {
		return MediaInfo{}, fmt.Errorf("yt-dlp resolve: %w", err)
	}
	return parseResolveOutput(string(out))
}

// parseResolveOutput reads the four --print lines. Kept pure so the quality
// mapping can be tested without yt-dlp or the network.
func parseResolveOutput(raw string) (MediaInfo, error) {
	lines := strings.Split(strings.ReplaceAll(strings.TrimRight(raw, "\n"), "\r", ""), "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[1]) == "" {
		return MediaInfo{}, fmt.Errorf("no stream found for %s", strings.TrimSpace(raw))
	}
	info := MediaInfo{Title: strings.TrimSpace(lines[0]), URL: strings.TrimSpace(lines[1])}
	if len(lines) > 2 {
		info.Format = normalizeCodec(lines[2])
	}
	if len(lines) > 3 {
		if abr, err := strconv.ParseFloat(strings.TrimSpace(lines[3]), 64); err == nil && abr > 0 {
			info.Bitrate = int(abr + 0.5)
		}
	}
	return info, nil
}

func normalizeCodec(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case s == "":
		return ""
	case strings.HasPrefix(s, "mp4a"):
		return "aac"
	case strings.Contains(s, "opus"):
		return "opus"
	case strings.Contains(s, "vorbis"):
		return "vorbis"
	case strings.HasPrefix(s, "mp3"):
		return "mp3"
	case strings.Contains(s, "flac"):
		return "flac"
	default:
		return s
	}
}

func (c *Client) ResolveSong(song models.Song) (string, error) {
	return c.ResolveSongContext(context.Background(), song)
}

func (c *Client) ResolveSongContext(ctx context.Context, song models.Song) (string, error) {
	info, err := c.ResolveSongInfoContext(ctx, song)
	return info.URL, err
}

// ResolveSongInfoContext resolves a search result and keeps the chosen codec
// and bitrate, for the player bar.
func (c *Client) ResolveSongInfoContext(ctx context.Context, song models.Song) (MediaInfo, error) {
	url := song.URL
	if url == "" {
		if song.SourceID == "" {
			return MediaInfo{}, fmt.Errorf("no youtube id")
		}
		url = "https://www.youtube.com/watch?v=" + song.SourceID
	}
	return c.ResolveInfoContext(ctx, url)
}

// ytThumbnail returns the standard YouTube thumbnail URL for a video id.
func ytThumbnail(id string) string {
	if id == "" {
		return ""
	}
	return "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
}

// FetchPlaylist resolves a public YouTube playlist/mix URL into songs.
// It uses yt-dlp --flat-playlist so no login is needed for public lists.
// For private/liked lists pass cookies via yt-dlp config (cookies.txt).
func (c *Client) FetchPlaylist(url string) ([]models.Song, error) {
	return c.FetchPlaylistContext(context.Background(), url)
}

func (c *Client) FetchPlaylistContext(ctx context.Context, url string) ([]models.Song, error) {
	if !YtDlpAvailable() {
		return nil, fmt.Errorf("yt-dlp not found in PATH (install it to import playlists)")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "yt-dlp",
		"--flat-playlist",
		"--dump-single-json",
		"--no-warnings",
		url,
	)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("yt-dlp playlist: %w", err)
	}
	var result struct {
		Title   string `json:"title"`
		Entries []struct {
			Title     string  `json:"title"`
			ID        string  `json:"id"`
			Duration  float64 `json:"duration"`
			Webpage   string  `json:"webpage_url"`
			URL       string  `json:"url"`
			Channel   string  `json:"channel"`
			Uploader  string  `json:"uploader"`
			Thumbnail string  `json:"thumbnail"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, fmt.Errorf("yt-dlp playlist parse: %w", err)
	}
	songs := make([]models.Song, 0, len(result.Entries))
	for _, e := range result.Entries {
		if e.ID == "" {
			continue
		}
		artist := e.Channel
		if artist == "" {
			artist = e.Uploader
		}
		page := e.Webpage
		if page == "" {
			page = "https://www.youtube.com/watch?v=" + e.ID
		}
		songs = append(songs, models.Song{
			ID:        "yt:" + models.Sanitize(e.ID),
			Source:    models.SourceYouTube,
			SourceID:  models.Sanitize(e.ID),
			Title:     models.Sanitize(e.Title),
			Artist:    models.Sanitize(artist),
			Duration:  int(e.Duration),
			URL:       models.Sanitize(page),
			Thumbnail: ytThumbnail(e.ID),
		})
	}
	return songs, nil
}
