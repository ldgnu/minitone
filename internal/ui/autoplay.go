package ui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/queue"
)

const autoplayLimit = 8

// autoplayMsg carries the background answer to "keep the queue going".
type autoplayMsg struct {
	songs []models.Song
	err   error
}

// autoplayCmd asks the current source for more tracks when the queue is about
// to run out. It never blocks the update loop: the fetch runs in a tea.Cmd and
// its answer comes back as autoplayMsg.
//
// One attempt is allowed per track. If everything comes back already queued or
// already played, autoplayForTrack stops the same track from asking again.
func (m *Model) autoplayCmd() tea.Cmd {
	if !m.autoplay || m.autoplayTracks == nil || m.autoplayBusy || m.queue == nil {
		return nil
	}
	if m.queue.Repeat() != queue.RepeatOff {
		return nil
	}
	cur := m.queue.Current()
	if cur == nil {
		return nil
	}
	if m.queue.Len()-m.queue.Cursor()-1 > 2 {
		return nil
	}
	key := cur.Song.Key()
	if m.autoplayForTrack == key {
		return nil
	}
	artist := strings.TrimSpace(cur.Song.Artist)
	if artist == "" {
		artist = strings.TrimSpace(cur.Song.Title)
	}
	if artist == "" {
		return nil
	}

	m.autoplayBusy = true
	m.autoplayForTrack = key
	source := cur.Song.Source
	fn := m.autoplayTracks
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		songs, err := fn(ctx, source, artist, autoplayLimit)
		return autoplayMsg{songs: songs, err: err}
	}
}

// applyAutoplay appends what the source returned, skipping songs already
// queued or played. If playback had already run out, it starts the first new
// track instead of leaving the queue stopped.
func (m Model) applyAutoplay(msg autoplayMsg) (tea.Model, tea.Cmd) {
	m.autoplayBusy = false
	if !m.autoplay || msg.err != nil || m.queue == nil {
		return m, nil
	}

	played := map[string]bool{}
	if m.hist != nil {
		for _, s := range m.hist.Songs() {
			played[s.Key()] = true
		}
	}

	wasEmpty := m.queue.Current() == nil
	start := m.queue.Len()
	var first models.Song
	added := 0
	for _, s := range msg.songs {
		if s.Source == models.SourceApple && (s.Kind == "album" || s.Kind == "playlist") {
			continue // recommendations can carry containers, not just songs
		}
		if played[s.Key()] {
			continue
		}
		if m.queue.AddUnique(s) {
			if added == 0 {
				first = s
			}
			added++
		}
		if added >= autoplayLimit {
			break
		}
	}
	if added == 0 {
		return m, nil
	}
	if wasEmpty {
		m.queue.SetCursor(start)
		m.playToken++
		return m, m.resolveAndPlay(first)
	}
	return m, nil
}
