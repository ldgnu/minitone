package ui

import (
	"image"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
)

func TestThumbURLAppleTemplate(t *testing.T) {
	tmpl := "https://is1-ssl.mzstatic.com/image/thumb/x/{w}x{h}bb.jpg"
	if got, want := thumbURL(tmpl, 320), "https://is1-ssl.mzstatic.com/image/thumb/x/320x320bb.jpg"; got != want {
		t.Fatalf("thumbURL = %q, want %q", got, want)
	}
	if artworkURL(tmpl) != thumbURL(tmpl, 320) {
		t.Fatal("artworkURL must be the standard size")
	}
	if got := thumbURL("https://i.ytimg.com/vi/x/hqdefault.jpg", 320); got != "https://i.ytimg.com/vi/x/hqdefault.jpg" {
		t.Fatalf("non-template URL changed: %q", got)
	}
}

// An Apple song with a template URL is fetched at the right size, cached by the
// expanded URL, and the fetch is only asked once.
func TestMaybeFetchThumbApple(t *testing.T) {
	tmpl := "https://is1-ssl.mzstatic.com/image/thumb/x/{w}x{h}bb.jpg"
	apple := models.Song{
		Source: models.SourceApple, Kind: "song", Title: "Instant Crush",
		Thumbnail: tmpl,
	}
	m := results(newTestModel(t, 100, 28), "x", apple)
	m, cmd := m.maybeFetchThumb()
	if cmd == nil {
		t.Fatal("an Apple cover was not requested")
	}
	want := thumbURL(tmpl, 320)
	if m.thumbURL != want {
		t.Fatalf("thumbURL = %q, want %q", m.thumbURL, want)
	}

	// The cache key is the expanded URL: once cached, nothing is fetched again.
	m.thumbs[want] = image.NewRGBA(image.Rect(0, 0, 1, 1))
	if _, cmd := m.maybeFetchThumb(); cmd != nil {
		t.Fatal("a cached cover was requested again")
	}

	// A song without art is a no-op, not an empty request.
	plain := models.Song{Source: models.SourceRadio, Title: "Jazz Radio"}
	m2 := results(newTestModel(t, 100, 28), "x", plain)
	m2, cmd = m2.maybeFetchThumb()
	if cmd != nil || m2.thumbURL != "" {
		t.Fatalf("a song without art requested %q", m2.thumbURL)
	}
}
