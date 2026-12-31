package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/dufferx/damas-ssh/internal/game"
)

type trailInfo struct {
	origins  map[game.Coord]bool // starting square of last turn
	stops    map[game.Coord]bool // intermediate landing squares in a multi-jump
	dest     *game.Coord         // final landing square of last turn
	captured map[game.Coord]bool // captured or huffed squares
}

func buildTrailInfo(board *game.Board) trailInfo {
	ti := trailInfo{
		origins:  make(map[game.Coord]bool),
		stops:    make(map[game.Coord]bool),
		captured: make(map[game.Coord]bool),
	}
	if board == nil {
		return ti
	}
	if board.LastTurn != nil {
		path := board.LastTurn.Path
		if len(path) >= 1 {
			ti.origins[path[0]] = true
		}
		if len(path) >= 2 {
			d := path[len(path)-1]
			ti.dest = &d
		}
		for i := 1; i < len(path)-1; i++ {
			ti.stops[path[i]] = true
		}
		for _, c := range board.LastTurn.Captured {
			ti.captured[c] = true
		}
	}
	if board.LastHuff != nil {
		ti.captured[board.LastHuff.Target] = true
	}
	return ti
}

func (ti trailInfo) has(c game.Coord) bool {
	if ti.origins[c] || ti.stops[c] || ti.captured[c] {
		return true
	}
	return ti.dest != nil && *ti.dest == c
}

// RenderBoard draws the 8x8 checkerboard with algebraic coordinates (A-H, 1-8),
// flipped 180° for Player 2 (Blancas) so both players always move upward.
func RenderBoard(
	board *game.Board,
	cursor game.Coord,
	selected *game.Coord,
	validMoves map[game.Coord]game.StepOption,
	yourRole game.PlayerID,
	showCursor bool,
	compact bool,
	flashOn bool,
) string {
	flipped := yourRole == game.Player2
	trail := buildTrailInfo(board)

	var b strings.Builder

	// Top file headers (A..H or H..A).
	b.WriteString(renderFileHeader(flipped))
	b.WriteString("\n")

	rowsPerCell := 2
	if compact {
		rowsPerCell = 1
	}

	for vr := 0; vr < game.BoardSize; vr++ {
		r := vr
		if flipped {
			r = game.BoardSize - 1 - vr
		}
		rankLabel := fmt.Sprintf("%d", game.BoardSize-r)

		for sub := 0; sub < rowsPerCell; sub++ {
			if sub == 0 {
				b.WriteString(coordStyle.Render(" " + rankLabel + " "))
			} else {
				b.WriteString("   ")
			}

			for vc := 0; vc < game.BoardSize; vc++ {
				c := vc
				if flipped {
					c = game.BoardSize - 1 - vc
				}
				coord := game.Coord{Row: r, Col: c}
				isCur := showCursor && coord == cursor
				b.WriteString(renderSquareLine(board, coord, selected, validMoves, trail, isCur, sub, flashOn))
			}

			if sub == 0 {
				b.WriteString(coordStyle.Render(" " + rankLabel + " "))
			} else {
				b.WriteString("   ")
			}
			b.WriteString("\n")
		}
	}

	b.WriteString(renderFileHeader(flipped))
	return b.String()
}

func renderFileHeader(flipped bool) string {
	var b strings.Builder
	b.WriteString("   ")
	for vc := 0; vc < game.BoardSize; vc++ {
		c := vc
		if flipped {
			c = game.BoardSize - 1 - vc
		}
		b.WriteString(coordStyle.Render(fmt.Sprintf("  %c  ", 'A'+c)))
	}
	b.WriteString("   ")
	return b.String()
}

func renderSquareLine(
	board *game.Board,
	coord game.Coord,
	selected *game.Coord,
	validMoves map[game.Coord]game.StepOption,
	trail trailInfo,
	isCur bool,
	subRow int,
	flashOn bool,
) string {
	// Determine square background color (ordered lowest to highest priority).
	bg := colors.LightSq
	if game.IsPlayableSquare(coord) {
		bg = colors.DarkSq
	}

	if trail.origins[coord] || trail.stops[coord] {
		bg = colors.LastOriginSq
	}
	if trail.captured[coord] {
		bg = colors.LastCapSq
	}
	if trail.dest != nil && *trail.dest == coord {
		bg = colors.LastDestSq
	}
	if flashOn && trail.has(coord) {
		bg = colors.FlashSq
	}
	if opt, ok := validMoves[coord]; ok {
		if opt.Captured != nil {
			bg = colors.CaptureSq
		} else {
			bg = colors.StepSq
		}
	}
	if selected != nil && *selected == coord {
		bg = colors.SelectedSq
	}
	if isCur {
		bg = colors.CursorSq
	}

	// Second visual line of a tall square: solid tinted bar (with subtle cursor underline).
	if subRow == 1 {
		if isCur {
			return lipgloss.NewStyle().Foreground(colors.Accent).Background(bg).Render(" ━━━ ")
		}
		return lipgloss.NewStyle().Background(bg).Render("     ")
	}

	// Main content line (width 5): "  X  " or " [X] " when cursor is on this square.
	glyph := " "
	fg := colors.Text
	bold := false

	piece := board.Cells[coord.Row][coord.Col]
	if opt, ok := validMoves[coord]; ok {
		bold = true
		if opt.Captured != nil {
			glyph = "◆"
			fg = colors.CaptureFg
		} else {
			glyph = "◎"
			fg = colors.StepFg
		}
	} else if piece.Owner == game.Player1 {
		bold = true
		if piece.IsKing {
			glyph = "♛"
			fg = colors.RedKing
		} else {
			glyph = "●"
			fg = colors.RedPiece
		}
	} else if piece.Owner == game.Player2 {
		bold = true
		if piece.IsKing {
			glyph = "♛"
			fg = colors.WhiteKing
		} else {
			glyph = "●"
			fg = colors.WhitePiece
		}
	} else if trail.captured[coord] {
		bold = true
		glyph = "✕"
		fg = colors.CapMarkerFg
	} else if trail.origins[coord] {
		bold = true
		glyph = "○"
		fg = colors.OriginFg
	} else if trail.stops[coord] {
		glyph = "◌"
		fg = colors.OriginFg
	}

	cellStyle := lipgloss.NewStyle().Foreground(fg).Background(bg)
	if bold {
		cellStyle = cellStyle.Bold(true)
	}

	if isCur {
		brk := lipgloss.NewStyle().Bold(true).Foreground(colors.Accent).Background(bg)
		pad := lipgloss.NewStyle().Background(bg).Render(" ")
		return pad + brk.Render("[") + cellStyle.Render(glyph) + brk.Render("]") + pad
	}

	pad := lipgloss.NewStyle().Background(bg).Render("  ")
	return pad + cellStyle.Render(glyph) + pad
}
