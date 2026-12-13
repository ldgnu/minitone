package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// Phase 5 coverage: grouped search with a live counter, the no-results state,
// the queue body, the library columns, the help modal, whole hints in the
// footer and the local "N de M" filter.

func TestSearchGroupsAndCounter(t *testing.T) {
	const w, h = 100, 28
	out := Screenshot("search", w, h, "terminal")
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Fatalf("rendered %d lines, want %d", len(lines), h)
	}

	for _, want := range []string{
		"▸ Discos (2)", "▸ Artistas (1)", "▸ Playlists (1)", "▸ Canciones (2)",
		"▸ YouTube (4)", "▸ Radio (2)", "▸ Navidrome (5)",
		"18 resultados · 5 fuentes",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("search body missing %q:\n%s", want, out)
		}
	}

	// The cursor is on the second flat result, so that row carries the mark.
	var selected string
	for _, l := range lines[3:24] {
		if strings.Contains(plain(l), "1 A.M Study Music") {
			selected = plain(l)
		}
	}
	if !strings.Contains(selected, "▸ 1 A.M Study Music") {
		t.Fatalf("selected result not marked: %q", selected)
	}

	// The metadata is flush with the right edge.
	for _, l := range lines[3:24] {
		if strings.Contains(plain(l), "Blue in Green") {
			if got := lipgloss.Width(plain(l)); got != w {
				t.Fatalf("row is %d cells wide, want %d: %q", got, w, plain(l))
			}
			if !strings.HasSuffix(strings.TrimRight(plain(l), " "), "5:37") {
				t.Fatalf("metadata is not right-aligned: %q", plain(l))
			}
		}
	}
}

func TestSearchNoResultsThreeLines(t *testing.T) {
	out := Screenshot("noresults", 100, 28, "terminal")
	for _, want := range []string{
		"sin resultados para “zzz”",
		"probá otra ortografía o /youtube zzz",
		"r reintentar · esc limpiar",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("no-results state missing %q:\n%s", want, out)
		}
	}
}

func TestQueueBody(t *testing.T) {
	const w, h = 100, 28
	out := Screenshot("queue", w, h, "terminal")
	lines := strings.Split(out, "\n")
	body := lines[3:24] // body rows 1..21

	head := plain(body[0])
	for _, want := range []string{"Cola · 25 temas", "1/25"} {
		if !strings.Contains(head, want) {
			t.Fatalf("queue header missing %q: %q", want, head)
		}
	}

	// Header + 20 track rows fill the body exactly.
	for i := 1; i <= 20; i++ {
		if strings.TrimSpace(plain(body[i])) == "" {
			t.Fatalf("queue row %d is empty:\n%s", i, out)
		}
	}
	first := plain(body[1])
	if !strings.Contains(first, "♪") || !strings.Contains(first, "Teardrop") {
		t.Fatalf("the playing track is not marked: %q", first)
	}
	if !strings.Contains(plain(body[20]), "20") {
		t.Fatalf("row 20 is not the twentieth track: %q", plain(body[20]))
	}
}

func TestLibraryColumns(t *testing.T) {
	const w, h = 100, 28
	out := Screenshot("library", w, h, "terminal")
	lines := strings.Split(out, "\n")

	top := plain(lines[3])
	var starts []int
	for off := 0; ; {
		j := strings.Index(top[off:], "╭")
		if j < 0 {
			break
		}
		starts = append(starts, lipgloss.Width(top[:off+j]))
		off += j + len("╭")
	}
	if len(starts) != 3 || starts[0] != 1 || starts[1] != 20 || starts[2] != 47 {
		t.Fatalf("library panels start at %v, want [1 20 47] (18/26/52)", starts)
	}
	if got := strings.Count(plain(lines[22]), "╰"); got != 3 {
		t.Fatalf("library panels do not close after 20 rows: %q", plain(lines[22]))
	}

	status := plain(lines[23]) // body row 21
	if !strings.Contains(status, "412 tracks · scanned 3/3 folders") {
		t.Fatalf("library status is not on body row 21: %q", status)
	}
	if !strings.Contains(out, "ctrl+s escanear") {
		t.Fatalf("library empty state lost its scan action:\n%s", out)
	}
}

func TestHelpModal(t *testing.T) {
	const w, h = 100, 28
	out := Screenshot("help", w, h, "terminal")
	lines := strings.Split(out, "\n")

	topIdx := -1
	for i, l := range lines {
		if strings.Contains(plain(l), "╭─ atajos") {
			topIdx = i
			break
		}
	}
	if topIdx != 2 {
		t.Fatalf("modal starts at row %d, want 3 (index 2)", topIdx+1)
	}
	top := plain(lines[topIdx])
	if got := lipgloss.Width(top[:strings.Index(top, "╭")]); got != 11 {
		t.Fatalf("modal starts at column %d, want 12 (1-based)", got+1)
	}
	if !strings.Contains(plain(lines[topIdx+21]), "╰") {
		t.Fatalf("modal does not close after 22 rows:\n%s", out)
	}

	for _, want := range []string{
		"reproducir", "navegar", "fuentes y listas",
		"esc cerrar · ctrl+k", "ctrl+k",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("help modal missing %q:\n%s", want, out)
		}
	}

	// The player and the footer stay visible around the modal.
	if !strings.Contains(out, "nothing playing") {
		t.Fatal("help modal hid the player")
	}
	if !strings.Contains(plain(lines[h-1]), "esc cerrar") {
		t.Fatalf("help modal hid the footer: %q", plain(lines[h-1]))
	}
}

// The footer either shows a hint whole or drops it; it never cuts a word in
// half, which was the 40-column "esc sali" bug.
func TestFooterHintsAreWhole(t *testing.T) {
	labels := []string{
		"mover", "abrir", "filtrar", "buscar", "pestaña", "salir", "cola",
		"favorito", "ayuda", "reproducir", "quitar", "vaciar", "volver",
		"player", "encolar", "olvidar", "escanear", "pausa", "reordenar", "cerrar",
		"disco", "artista", "a continuación", "al final", "tema", "mute", "lista",
	}
	for _, sc := range []struct {
		name string
		w, h int
	}{
		{"search", 40, 14},
		{"welcome", 40, 14},
		{"queue", 40, 14},
		{"library", 40, 14},
	} {
		out := Screenshot(sc.name, sc.w, sc.h, "terminal")
		lines := strings.Split(out, "\n")
		footer := strings.TrimRight(plain(lines[len(lines)-1]), " ")
		if strings.Contains(footer, "sali") && !strings.Contains(footer, "salir") {
			t.Fatalf("%s footer cuts a hint: %q", sc.name, footer)
		}
		if idx := strings.LastIndex(footer, " · "); idx >= 0 {
			last := footer[idx+3:]
			ok := false
			for _, l := range labels {
				if strings.HasSuffix(last, l) {
					ok = true
					break
				}
			}
			if !ok {
				t.Fatalf("%s footer ends on a partial hint: %q", sc.name, footer)
			}
		}
		if got := lipgloss.Width(footer); got > sc.w {
			t.Fatalf("%s footer overflows: %d > %d", sc.name, got, sc.w)
		}
	}
}

// The local tabs filter in memory and the counter says how many of the total
// are visible.
func TestLocalFilterCount(t *testing.T) {
	for _, tab := range []struct {
		name string
		set  func(*Model)
	}{
		{"queue", func(m *Model) {
			m.queue.Add(song("Alpha"))
			m.queue.Add(song("Beta"))
			m.queue.Add(song("Gamma"))
			m.tab = tabQueue
		}},
		{"favorites", func(m *Model) {
			m.favs.Add(song("Alpha"))
			m.favs.Add(song("Beta"))
			m.favs.Add(song("Gamma"))
			m.tab = tabFavorites
		}},
		{"history", func(m *Model) {
			m.hist.Push(song("Alpha"))
			m.hist.Push(song("Beta"))
			m.hist.Push(song("Gamma"))
			m.tab = tabHistory
		}},
	} {
		t.Run(tab.name, func(t *testing.T) {
			m := newTestModel(t, 100, 28)
			tab.set(&m)
			m.search.query = "bet"
			m.search.term = "bet"

			rows := m.tabRows()
			if len(rows) != 1 || rows[0].Title != "Beta" {
				t.Fatalf("filtered rows %+v, want just Beta", rows)
			}
			if got := m.tabTotalLen(); got != 3 {
				t.Fatalf("total %d, want 3", got)
			}
			counter := plain(m.searchCounter())
			if !strings.Contains(counter, "1 de 3") {
				t.Fatalf("counter %q does not report the filtered count", counter)
			}
			if !strings.Contains(m.View(), "1 de 3") {
				t.Fatal("filter row does not show the local count")
			}
		})
	}
}
