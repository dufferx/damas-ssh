package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dufferx/damas-ssh/internal/ai"
	"github.com/dufferx/damas-ssh/internal/game"
	"github.com/dufferx/damas-ssh/internal/protocol"
)

func TestUIPlaySelectCycleAndMove(t *testing.T) {
	var sent []protocol.PlayerAction
	m := NewModel("ana", func(a protocol.PlayerAction) {
		sent = append(sent, a)
	})

	// Start a match as Player1 (Rojas).
	updated, _ := m.Update(protocol.GameStartMsg{
		Code:         "TEST",
		YourRole:     game.Player1,
		OpponentName: "luis",
		Board:        game.NewBoard(game.VariantSpanish),
	})
	m = updated.(Model)

	if m.phase != phasePlaying {
		t.Fatalf("expected phasePlaying, got %v", m.phase)
	}

	// Cursor starts on C3 (5,2). Press Enter to select.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.selected == nil {
		t.Fatal("expected piece at C3 to be selected")
	}
	if len(m.validMoves) != 2 {
		t.Fatalf("expected 2 valid moves for C3, got %d", len(m.validMoves))
	}

	// Press Tab to jump cursor to a valid destination, then Enter to move.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if len(sent) != 1 {
		t.Fatalf("expected 1 MovePieceAction dispatched, got %d", len(sent))
	}
	if _, ok := sent[0].(protocol.MovePieceAction); !ok {
		t.Fatalf("expected MovePieceAction, got %T", sent[0])
	}

	// Verify 8x8 board renders with algebraic coords and legends.
	out := m.View()
	if !strings.Contains(out, "A") || !strings.Contains(out, "H") || !strings.Contains(out, "Rojas") {
		t.Fatalf("expected rendered 8x8 board with A..H and Rojas")
	}
}

func TestPlayer2FlippedPerspectiveArrows(t *testing.T) {
	m := NewModel("luis", nil)
	updated, _ := m.Update(protocol.GameStartMsg{
		Code:         "TEST",
		YourRole:     game.Player2,
		OpponentName: "ana",
		Board:        game.NewBoard(game.VariantSpanish),
	})
	m = updated.(Model)
	startRow := m.cursor.Row // row 2 (rank 6)

	// On Player 2's flipped view, pressing UP moves visually upward (row increases toward Red).
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(Model)
	if m.cursor.Row != startRow+1 {
		t.Fatalf("expected flipped UP to move row %d -> %d, got %d", startRow, startRow+1, m.cursor.Row)
	}
}

func TestUIHuffKeyAndNoMandatoryCaptureSpoiler(t *testing.T) {
	var sent []protocol.PlayerAction
	m := NewModel("ana", func(a protocol.PlayerAction) {
		sent = append(sent, a)
	})

	b := game.NewBoard(game.VariantSpanish)
	// Put Red at D4 and White at E5 so capture exists.
	_, _ = b.MakeMove(game.Player1, game.Coord{5, 2}, game.Coord{4, 3})
	_, _ = b.MakeMove(game.Player2, game.Coord{2, 5}, game.Coord{3, 4})

	updated, _ := m.Update(protocol.GameStartMsg{
		Code:         "TEST",
		YourRole:     game.Player1,
		OpponentName: "luis",
		Board:        b.Clone(),
	})
	m = updated.(Model)

	// Must NOT spoil mandatory capture on screen.
	if strings.Contains(m.View(), "CAPTURA OBLIGATORIA") {
		t.Fatal("UI must not show CAPTURA OBLIGATORIA banner under huffing rules")
	}

	// Pressing 'f' or 'F' dispatches HuffAction at cursor.
	m.cursor = game.Coord{Row: 3, Col: 4}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	m = updated.(Model)
	if len(sent) != 1 {
		t.Fatalf("expected 1 action dispatched on 'F', got %d", len(sent))
	}
	ha, ok := sent[0].(protocol.HuffAction)
	if !ok || ha.Target != (game.Coord{Row: 3, Col: 4}) {
		t.Fatalf("expected HuffAction at (3,4), got %#v", sent[0])
	}
}

func TestUIFlashAnimationTrailMarkersAndHistoryPanel(t *testing.T) {
	m := NewModel("ana", nil)
	m.SetSize(90, 30)

	b := game.NewBoard(game.VariantSpanish)
	updated, _ := m.Update(protocol.GameStartMsg{
		Code:         "TEST",
		YourRole:     game.Player1,
		OpponentName: "luis",
		Board:        b.Clone(),
	})
	m = updated.(Model)

	// Player1 moves C3 -> D4 (no flash on own move, history records 1 entry).
	mv1, _ := b.MakeMove(game.Player1, game.Coord{5, 2}, game.Coord{4, 3})
	updated, cmd := m.Update(protocol.BoardUpdateMsg{Board: b.Clone(), Move: mv1})
	m = updated.(Model)
	if cmd != nil || m.flashFrames != 0 {
		t.Fatalf("expected no flash on own move, got frames=%d", m.flashFrames)
	}

	// Opponent (Player2) moves F6 -> E5 (triggers flash + history entry).
	mv2, _ := b.MakeMove(game.Player2, game.Coord{2, 5}, game.Coord{3, 4})
	updated, cmd = m.Update(protocol.BoardUpdateMsg{Board: b.Clone(), Move: mv2})
	m = updated.(Model)
	if cmd == nil || m.flashFrames != flashTotalFrames {
		t.Fatalf("expected flash to trigger on opponent move, got frames=%d cmd=%v", m.flashFrames, cmd)
	}

	view := m.View()
	if !strings.Contains(view, "Últimas jugadas") {
		t.Fatal("expected side history panel in 90x30 view")
	}
	if !strings.Contains(view, "F6→E5") {
		t.Fatalf("expected opponent move F6→E5 in history panel")
	}
	if !strings.Contains(view, "○") {
		t.Fatal("expected origin marker ○ on board")
	}

	// Advance flash frames down to 0.
	seq := m.flashSeq
	for i := 0; i < flashTotalFrames; i++ {
		updated, _ = m.Update(flashTickMsg{seq: seq})
		m = updated.(Model)
	}
	if m.flashFrames != 0 {
		t.Fatalf("expected flashFrames to decay to 0, got %d", m.flashFrames)
	}

	// Verify capture marker ✕ renders after capture.
	mv3, _ := b.MakeMove(game.Player1, game.Coord{4, 3}, game.Coord{2, 5})
	updated, _ = m.Update(protocol.BoardUpdateMsg{Board: b.Clone(), Move: mv3})
	m = updated.(Model)
	view = m.View()
	if !strings.Contains(view, "✕") || !strings.Contains(view, "D4→F6 ×1") {
		t.Fatalf("expected capture marker ✕ and history entry D4→F6 ×1")
	}
}

func TestUISoloModeMenuAndStartCPU(t *testing.T) {
	var sent []protocol.PlayerAction
	m := NewModel("dufferx", func(a protocol.PlayerAction) {
		sent = append(sent, a)
	})
	m.ConfigureSolo(ai.DifficultyHard, game.VariantEnglish)

	view := m.View()
	if strings.Contains(view, "Crear partida") {
		t.Fatal("solo menu must not show multiplayer Create Game option")
	}
	if !strings.Contains(view, "Jugar contra CPU") || !strings.Contains(view, "Difícil") {
		t.Fatal("solo menu must show Jugar contra CPU and configured difficulty")
	}

	// Press Enter on first item ("Jugar contra CPU").
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	_ = updated.(Model)
	if len(sent) != 1 {
		t.Fatalf("expected 1 action dispatched, got %d", len(sent))
	}
	act, ok := sent[0].(protocol.StartCPUGameAction)
	if !ok || act.Difficulty != ai.DifficultyHard || act.Variant != game.VariantEnglish {
		t.Fatalf("unexpected StartCPUGameAction: %#v", sent[0])
	}
}
