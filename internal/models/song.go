package models

type SourceType string

const (
	SourceYouTube   SourceType = "youtube"
	SourceRadio     SourceType = "radio"
	SourceNavidrome SourceType = "navidrome"
	SourceLocal     SourceType = "local"
	// SourceApple plays through Apple's own MusicKit player inside a hidden
	// Chromium: there is no stream URL, only a catalogue id. See
	// internal/engine/apple for why (Widevine).
	SourceApple SourceType = "apple"
)

type Song struct {
	ID       string     `json:"id"`
	Source   SourceType `json:"source"`
	SourceID string     `json:"source_id,omitempty"`
	// Kind is what SourceID points at, for sources where a catalogue id means
	// different things: Apple Music uses "song", "album" or "playlist".
	Kind     string `json:"kind,omitempty"`
	Title    string `json:"title"`
	Artist   string `json:"artist,omitempty"`
	Album    string `json:"album,omitempty"`
	Duration int    `json:"duration,omitempty"`
	// TrackCount is how many tracks an Apple album or playlist holds. It comes
	// from the catalogue/library attributes and is zero when the source does
	// not report it.
	TrackCount int     `json:"track_count,omitempty"`
	URL        string  `json:"url,omitempty"`
	Thumbnail  string  `json:"thumbnail,omitempty"`
	Bitrate    int     `json:"bitrate,omitempty"`
	Format     string  `json:"format,omitempty"`
	FilePath   string  `json:"file_path,omitempty"`
	Score      float64 `json:"-"`
	Genre      string  `json:"genre,omitempty"`
	Year       int     `json:"year,omitempty"`

	// AddedAt is when the file was added/modified on disk (unix seconds).
	// Only local library songs set it; it powers "recently added".
	AddedAt int64 `json:"added_at,omitempty"`
	// Size is the file size in bytes (local files only).
	Size int64 `json:"size,omitempty"`
}

// Missing reports whether the song has no way to be played at all.
func (s Song) Missing() bool {
	if s.FilePath != "" {
		return false // caller should stat the file
	}
	return s.URL == "" && s.SourceID == "" && s.ID == ""
}

func (s Song) DisplayTitle() string {
	if s.Title != "" {
		return s.Title
	}
	if s.FilePath != "" {
		return s.FilePath
	}
	return s.ID
}

func (s Song) IsStream() bool {
	return s.Duration <= 0
}

// Key returns a stable identity for deduping favorites/history.
func (s Song) Key() string {
	if s.ID != "" {
		return s.ID
	}
	if s.SourceID != "" {
		return string(s.Source) + ":" + s.SourceID
	}
	if s.URL != "" {
		return string(s.Source) + ":" + s.URL
	}
	if s.FilePath != "" {
		return "local:" + s.FilePath
	}
	return string(s.Source) + ":" + s.Title + ":" + s.Artist
}
