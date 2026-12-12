package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ldgnu/minitone/internal/models"
)

// Cover grid for the catalogue shelves. Cards are drawn in braille from the
// same cache as the hero/big player; entries without art show a text
// placeholder instead of a hole. Only the selected card is fetched (key
// movement triggers maybeFetchThumb), so entering a shelf does not start a
// download for every row.
const (
	gridArtRows = 6
	gridCardPad = 2 // art padding + title/meta rows
)

func (m Model) renderCoverGrid(w, h int) string {
	rows := m.tabRows()
	if len(rows) == 0 {
		return m.emptyState(w)
	}

	cols := 3
	switch {
	case w < 56:
		cols = 1
	case w < 88:
		cols = 2
	}
	const gutter, gap = 1, 1
	inner := w - 2*gutter - (cols-1)*gap
	cellW := inner / cols
	if cellW < 8 {
		cellW = 8
	}
	cardH := gridArtRows + gridCardPad

	cursor := m.tabCursor()
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= len(rows) {
		cursor = len(rows) - 1
	}
	visibleRows := h / cardH
	if visibleRows < 1 {
		visibleRows = 1
	}
	selRow := cursor / cols
	startRow := 0
	if selRow >= visibleRows {
		startRow = selRow - visibleRows + 1
	}

	lines := make([]string, 0, h)
	for r := 0; r < visibleRows; r++ {
		base := (startRow + r) * cols
		if base >= len(rows) {
			break
		}
		cards := make([][]string, 0, cols)
		for c := 0; c < cols && base+c < len(rows); c++ {
			idx := base + c
			selected := m.focus == FocusList && idx == cursor
			cards = append(cards, m.coverCard(rows[idx], cellW, gridArtRows, selected))
		}
		for row := 0; row < cardH; row++ {
			var b strings.Builder
			b.WriteString(strings.Repeat(" ", gutter))
			for c, card := range cards {
				if c > 0 {
					b.WriteString(strings.Repeat(" ", gap))
				}
				b.WriteString(padCells(lineAt(card, row), cellW))
			}
			lines = append(lines, b.String())
		}
		if r < visibleRows-1 && len(lines) < h {
			lines = append(lines, "") // one blank row between card rows
		}
	}
	return padBlockLines(lines, h)
}

// coverCard is one card: artRows of braille (or a placeholder), the title and
// the track count (or artist).
func (m Model) coverCard(song models.Song, w, artRows int, selected bool) []string {
	artCols := maxInt(w-2, 4)
	art := m.cardArt(song, artCols, artRows)

	out := make([]string, 0, artRows+gridCardPad)
	for i := 0; i < artRows; i++ {
		out = append(out, " "+padCells(lineAt(art, i), artCols)+" ")
	}

	mark := "  "
	style := m.styles.Item
	if selected {
		mark = m.styles.CursorMark.Render("▸ ")
		style = m.styles.Selected
	}
	title := truncate(song.DisplayTitle(), maxInt(w-2, 4))
	out = append(out, padCells(mark+style.Render(title), w))

	meta := ""
	switch {
	case song.TrackCount > 0:
		meta = fmt.Sprintf("%d temas", song.TrackCount)
	case song.Artist != "":
		meta = song.Artist
	}
	out = append(out, padCells(" "+m.styles.Dimmed.Render(truncate(meta, maxInt(w-2, 4))), w))
	return out
}

// cardArt draws the cached cover in braille, or centers the title as a text
// placeholder when the entry has no artwork or it has not arrived yet.
func (m Model) cardArt(song models.Song, cols, rows int) []string {
	url := artworkURL(song.Thumbnail)
	if img, ok := m.thumbs[url]; ok && img != nil {
		return strings.Split(brailleImage(img, cols, rows), "\n")
	}

	title := truncate("♪ "+song.DisplayTitle(), cols)
	pad := (cols - lipgloss.Width(title)) / 2
	if pad < 0 {
		pad = 0
	}
	out := make([]string, rows)
	for i := range out {
		if i == rows/2 {
			out[i] = strings.Repeat(" ", pad) + m.styles.Dimmed.Render(title)
			continue
		}
		out[i] = strings.Repeat(" ", cols)
	}
	return out
}
