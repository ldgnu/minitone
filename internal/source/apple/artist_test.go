package apple

import (
	"context"
	"errors"
	"testing"
	"time"

	appleeng "github.com/ldgnu/minitone/internal/engine/apple"
)

// The ids are the real catalogue ones from the probe: two homonymous artists
// and the album that name search alone does not surface.
const (
	idDrDonkDance = "1313341475"
	idDrDonkHard  = "1539078881"
	idZaagstep    = "6810009785"
)

func TestArtistPageMapsAndCaches(t *testing.T) {
	f := &fakeEngine{artist: appleeng.ArtistPage{
		Name:   "Dr Donk",
		Genres: []string{"Dance"},
		Art:    "https://example/{w}x{h}bb.jpg",
		Albums: []appleeng.Track{{
			ID: idZaagstep, Kind: "album", Title: "Zaagstep", Artist: "Dr Donk", TrackCount: 18,
		}},
		Songs: []appleeng.Track{{
			ID: "song-1", Kind: "song", Title: "Zaag", Artist: "Dr Donk", Duration: 180 * time.Second,
		}},
	}}
	c := newBare()
	c.eng = f

	page, err := c.ArtistPage(context.Background(), idDrDonkDance)
	if err != nil {
		t.Fatalf("ArtistPage: %v", err)
	}
	if page.Name != "Dr Donk" || len(page.Genres) != 1 || page.Genres[0] != "Dance" {
		t.Fatalf("identity = %+v", page)
	}
	if len(page.Albums) != 1 || page.Albums[0].SourceID != idZaagstep || page.Albums[0].TrackCount != 18 {
		t.Fatalf("albums = %+v", page.Albums)
	}
	if len(page.Songs) != 1 || page.Songs[0].Kind != "song" {
		t.Fatalf("songs = %+v", page.Songs)
	}

	// The second call is the cache: one engine round trip, same page.
	if _, err := c.ArtistPage(context.Background(), idDrDonkDance); err != nil {
		t.Fatalf("cached ArtistPage: %v", err)
	}
	if f.artistCall != 1 {
		t.Fatalf("engine calls = %d, want 1", f.artistCall)
	}
	if f.artistID != idDrDonkDance {
		t.Fatalf("engine id = %q", f.artistID)
	}
}

// One failed section still returns the rest, and the error is not thrown away.
func TestArtistPagePartialErrorKeepsData(t *testing.T) {
	f := &fakeEngine{
		artist: appleeng.ArtistPage{
			Name:   "Dr Donk",
			Genres: []string{"Hardcore"},
			Albums: []appleeng.Track{{ID: idZaagstep, Kind: "album", Title: "Zaagstep", TrackCount: 18}},
		},
		artistErr: errors.New("top songs: request failed"),
	}
	c := newBare()
	c.eng = f

	page, err := c.ArtistPage(context.Background(), idDrDonkHard)
	if err == nil {
		t.Fatal("a partial failure must still be reported")
	}
	if len(page.Albums) != 1 || page.Albums[0].Title != "Zaagstep" {
		t.Fatalf("albums lost on partial failure: %+v", page.Albums)
	}
}
