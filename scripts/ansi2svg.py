#!/usr/bin/env python3
"""Render an ANSI terminal dump (lipgloss/bubbletea output) to an SVG image.

Python standard library only: no Pillow, no FreeType. Reads ANSI from stdin
and writes SVG to stdout, or to a file when one is given as argv[1].
"""
import sys
import unicodedata
from xml.sax.saxutils import escape

DEFAULT_BG = "#1a1b26"      # tokyonight bg
DEFAULT_FG = "#c0c8f5"      # tokyonight fg
FONT_FAMILY = "DejaVu Sans Mono, Symbols Nerd Font Mono, monospace"
FONT_SIZE = 16
CELL_W = 9.6
CELL_H = 20
PAD = 12
BASELINE = 15.5

# Standard xterm 16-color palette plus the 6x6x6 cube and grayscale ramps.
ANSI16 = [
    (0, 0, 0), (128, 0, 0), (0, 128, 0), (128, 128, 0),
    (0, 0, 128), (128, 0, 128), (0, 128, 128), (192, 192, 192),
    (128, 128, 128), (255, 0, 0), (0, 255, 0), (255, 255, 0),
    (0, 0, 255), (255, 0, 255), (0, 255, 255), (255, 255, 255),
]
CUBE_LEVELS = [0, 95, 135, 175, 215, 255]

# Color emoji fonts are not guaranteed to be installed (and DejaVu Sans Mono
# has no emoji glyphs), so map the few emoji the UI uses to a Nerd Font Mono
# symbol that keeps the two-cell width with a trailing space.
EMOJI_FALLBACK = {
    "\U0001F4DA": "\uf02d",  # 📚 -> nf-fa-book
}


def color256(n):
    """Return the RGB triplet for an xterm 256-color index."""
    if n < 0:
        n = 0
    if n < 16:
        return ANSI16[n]
    if n < 232:
        n -= 16
        return (
            CUBE_LEVELS[n // 36],
            CUBE_LEVELS[(n // 6) % 6],
            CUBE_LEVELS[n % 6],
        )
    g = 8 + 10 * (n - 232)
    return (g, g, g)


def rgb_hex(rgb):
    return "#%02x%02x%02x" % rgb


class Style:
    __slots__ = ("fg", "bg", "bold")

    def __init__(self, fg=None, bg=None, bold=False):
        self.fg = fg
        self.bg = bg
        self.bold = bold

    def copy(self):
        return Style(self.fg, self.bg, self.bold)

    def key(self):
        return (self.fg, self.bg, self.bold)


def apply_sgr(style, params):
    """Apply one SGR parameter string to style (mutates style)."""
    codes = [c for c in params.split(";")]
    if not codes or codes == [""]:
        codes = ["0"]
    i = 0
    while i < len(codes):
        c = codes[i] or "0"
        try:
            n = int(c)
        except ValueError:
            i += 1
            continue
        if n == 0:
            style.fg = None
            style.bg = None
            style.bold = False
        elif n == 1:
            style.bold = True
        elif n == 22:
            style.bold = False
        elif n == 39:
            style.fg = None
        elif n == 49:
            style.bg = None
        elif 30 <= n <= 37:
            style.fg = ANSI16[n - 30]
        elif 90 <= n <= 97:
            style.fg = ANSI16[n - 90 + 8]
        elif 40 <= n <= 47:
            style.bg = ANSI16[n - 40]
        elif 100 <= n <= 107:
            style.bg = ANSI16[n - 100 + 8]
        elif n in (38, 48) and i + 1 < len(codes):
            target_fg = n == 38
            mode = codes[i + 1]
            if mode == "2" and i + 4 < len(codes):
                try:
                    rgb = (
                        int(codes[i + 2]),
                        int(codes[i + 3]),
                        int(codes[i + 4]),
                    )
                except ValueError:
                    rgb = None
                if rgb is not None:
                    if target_fg:
                        style.fg = rgb
                    else:
                        style.bg = rgb
                i += 4
            elif mode == "5" and i + 2 < len(codes):
                try:
                    idx = int(codes[i + 2])
                except ValueError:
                    idx = 0
                rgb = color256(idx)
                if target_fg:
                    style.fg = rgb
                else:
                    style.bg = rgb
                i += 2
        i += 1


def char_width(ch):
    if unicodedata.east_asian_width(ch) in ("W", "F"):
        return 2
    return 1


def parse_ansi(data):
    """Parse ANSI text into rows of runs.

    A run is a dict: col, text, fg, bg, bold, width (in cells).
    Non-SGR escape sequences (cursor motion, alt screen, OSC, ...) are ignored.
    """
    style = Style()
    rows = []
    runs = []
    col = 0
    row = 0
    max_col = 0
    max_row = 0
    i = 0
    n = len(data)
    while i < n:
        ch = data[i]
        if ch == "\x1b":
            if i + 1 < n and data[i + 1] == "[":
                # CSI: parameters/intermediates until a final byte 0x40..0x7e.
                j = i + 2
                while j < n and not ("@" <= data[j] <= "~"):
                    j += 1
                if j < n:
                    if data[j] == "m":
                        apply_sgr(style, data[i + 2:j])
                    i = j + 1
                else:
                    i = n
                continue
            if i + 1 < n and data[i + 1] == "]":
                # OSC: terminated by BEL or ST (ESC \).
                j = i + 2
                while j < n:
                    if data[j] == "\x07":
                        j += 1
                        break
                    if data[j] == "\x1b" and j + 1 < n and data[j + 1] == "\\":
                        j += 2
                        break
                    j += 1
                i = j
                continue
            # Other ESC sequences: skip the escape and its next byte.
            i += 2 if i + 1 < n else 1
            continue
        if ch == "\n":
            if runs:
                rows.append(runs)
            else:
                rows.append([])
            runs = []
            row += 1
            max_row = max(max_row, row)
            col = 0
            i += 1
            continue
        if ch == "\r":
            col = 0
            i += 1
            continue
        if ch == "\t":
            spaces = 8 - (col % 8)
            for _ in range(spaces):
                _append_char(runs, style, col, " ", 1)
                col += 1
            max_col = max(max_col, col)
            i += 1
            continue
        if ord(ch) < 0x20 or ord(ch) == 0x7F:
            i += 1
            continue
        if ch in EMOJI_FALLBACK:
            # Keep the original two-cell advance: symbol in the first cell,
            # a blank cell after it.
            glyph = EMOJI_FALLBACK[ch]
            _append_char(runs, style, col, glyph, 1)
            col += 1
            _append_char(runs, style, col, " ", 1)
            col += 1
            max_col = max(max_col, col)
            i += 1
            continue
        w = char_width(ch)
        _append_char(runs, style, col, ch, w)
        col += w
        max_col = max(max_col, col)
        i += 1
    if runs:
        rows.append(runs)
    if not rows:
        rows = [[]]
    # Drop a trailing empty row produced by a final newline.
    while len(rows) > 1 and not rows[-1]:
        rows.pop()
    return rows, max_col, len(rows)


def _append_char(runs, style, col, ch, width):
    if (runs and runs[-1]["end"] == col and runs[-1]["fg"] == style.fg
            and runs[-1]["bg"] == style.bg and runs[-1]["bold"] == style.bold):
        runs[-1]["text"] += ch
        runs[-1]["width"] += width
        runs[-1]["end"] = col + width
    else:
        runs.append({
            "col": col,
            "end": col + width,
            "text": ch,
            "width": width,
            "fg": style.fg,
            "bg": style.bg,
            "bold": style.bold,
        })


def render_svg(rows, cols, row_count):
    width = PAD * 2 + max(cols, 1) * CELL_W
    height = PAD * 2 + max(row_count, 1) * CELL_H
    width_s = ("%.1f" % width).rstrip("0").rstrip(".")
    height_s = ("%.1f" % height).rstrip("0").rstrip(".")
    out = []
    out.append(
        '<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" '
        'viewBox="0 0 %s %s" xml:space="preserve">' % (
            width_s, height_s, width_s, height_s)
    )
    out.append(
        '<rect x="0" y="0" width="%s" height="%s" fill="%s"/>' % (
            width_s, height_s, DEFAULT_BG)
    )
    # Background rectangles first, so wide glyphs and adjacent runs never
    # paint over another run's text.
    for r_idx, runs in enumerate(rows):
        y = PAD + r_idx * CELL_H
        for run in runs:
            if run["bg"] is None:
                continue
            x = PAD + run["col"] * CELL_W
            rw = run["width"] * CELL_W
            out.append(
                '<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s"/>'
                % (x, y, rw, CELL_H, rgb_hex(run["bg"]))
            )
    # Then the text, grouped per style run.
    for r_idx, runs in enumerate(rows):
        y = PAD + r_idx * CELL_H + BASELINE
        for run in runs:
            x = PAD + run["col"] * CELL_W
            fill = rgb_hex(run["fg"]) if run["fg"] is not None else DEFAULT_FG
            attrs = [
                'x="%.2f"' % x,
                'y="%.2f"' % y,
                'fill="%s"' % fill,
                'font-family="%s"' % FONT_FAMILY,
                'font-size="%d"' % FONT_SIZE,
            ]
            if run["bold"]:
                attrs.append('font-weight="bold"')
            attrs.append('xml:space="preserve"')
            out.append("<text %s>%s</text>" % (
                " ".join(attrs), escape(run["text"])))
    out.append("</svg>")
    return "\n".join(out) + "\n"


def main():
    data = sys.stdin.buffer.read().decode("utf-8", errors="replace")
    rows, cols, row_count = parse_ansi(data)
    svg = render_svg(rows, cols, row_count)
    out_path = sys.argv[1] if len(sys.argv) > 1 else None
    if out_path:
        with open(out_path, "w", encoding="utf-8") as f:
            f.write(svg)
    else:
        sys.stdout.write(svg)


if __name__ == "__main__":
    main()
