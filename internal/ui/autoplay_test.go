package ui

import (
	"context"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
)

func TestAutoplayAddsWithoutDuplicating(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.autoplay = true
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.SetCursor(1)
	m.autoplayTracks = func(context.Context, models.SourceType, string, int) ([]models.Song, error) {
		return []models.Song{song("b"), song("c"), song("d")}, nil
	}

	cmd := m.autoplayCmd()
	if cmd == nil {
		t.Fatal("autoplay did not trigger at the end of the queue")
	}
	next, _ := m.Update(cmd())
	m = next.(Model)
	assertQueue(t, m, "a", "b", "c", "d")
}

func TestAutoplayOffDoesNotAdd(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.autoplay = false
	m.queue.Add(song("a"))
	m.queue.SetCursor(0)
	if cmd := m.autoplayCmd(); cmd != nil {
		t.Fatal("autoplay is off but a fetch was scheduled")
	}

	next, _ := m.Update(autoplayMsg{songs: []models.Song{song("b")}})
	m = next.(Model)
	assertQueue(t, m, "a")
}

// When everything returned is already queued, the same track is not asked
// again and again.
func TestAutoplayDoesNotLoopOnAlreadyQueued(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.autoplay = true
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.SetCursor(1)
	m.autoplayTracks = func(context.Context, models.SourceType, string, int) ([]models.Song, error) {
		return []models.Song{song("b")}, nil
	}

	cmd := m.autoplayCmd()
	if cmd == nil {
		t.Fatal("the first autoplay attempt should run")
	}
	next, _ := m.Update(cmd())
	m = next.(Model)
	assertQueue(t, m, "a", "b")

	if cmd := m.autoplayCmd(); cmd != nil {
		t.Fatal("autoplay retried for the same track even though nothing new arrived")
	}
}
