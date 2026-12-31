package server

import (
	"testing"

	"github.com/dufferx/damas-ssh/internal/game"
	"github.com/dufferx/damas-ssh/internal/protocol"
)

func TestCreateJoinMoveAndRematch(t *testing.T) {
	m := NewManager()
	p1 := m.NewPlayer("ana")
	p2 := m.NewPlayer("luis")

	code := m.CreateLobby(p1, game.VariantSpanish)
	if len(code) != 4 {
		t.Fatalf("expected 4-char code, got %q", code)
	}

	if err := m.JoinLobby(p2, code); err != nil {
		t.Fatalf("JoinLobby failed: %v", err)
	}

	// Player1 (Rojas) makes a valid opening move: C3 (5,2) -> D4 (4,3).
	m.HandleAction(p1, protocol.MovePieceAction{
		From: game.Coord{Row: 5, Col: 2},
		To:   game.Coord{Row: 4, Col: 3},
	})

	l, role := p1.getLobby()
	if l == nil || role != game.Player1 {
		t.Fatalf("expected p1 in lobby as Player1")
	}
	if l.Board.Turn != game.Player2 {
		t.Fatalf("expected Player2 turn, got %v", l.Board.Turn)
	}

	// Rematch swaps roles and resets board.
	m.HandleAction(p1, protocol.RematchAction{})
	_, newRole1 := p1.getLobby()
	_, newRole2 := p2.getLobby()
	if newRole1 != game.Player2 || newRole2 != game.Player1 {
		t.Fatalf("expected roles to swap on rematch, got p1=%v p2=%v", newRole1, newRole2)
	}
	if l.Board.MoveCount != 0 || l.Board.PieceCount(game.Player1) != 12 {
		t.Fatalf("expected fresh 12-piece board on rematch")
	}
}

func TestQuickMatchAndDisconnectReconnect(t *testing.T) {
	m := NewManager()
	p1 := m.NewPlayer("jugador")
	p2 := m.NewPlayer("jugador")

	if _, matched := m.QuickMatch(p1, game.VariantSpanish); matched {
		t.Fatal("first player should wait in queue")
	}
	if _, matched := m.QuickMatch(p2, game.VariantEnglish); !matched {
		t.Fatal("second player should match")
	}

	m.Disconnect(p1)
	if l, _ := p1.getLobby(); l != nil {
		t.Fatal("disconnected player should have nil lobby")
	}

	p1Again := m.NewPlayer("jugador")
	code := m.CreateLobby(p1Again, game.VariantEnglish)
	if len(code) != 4 {
		t.Fatalf("expected valid room code after reconnect, got %q", code)
	}
}

func TestServerHuffAction(t *testing.T) {
	m := NewManager()
	p1 := m.NewPlayer("ana")
	p2 := m.NewPlayer("luis")

	code := m.CreateLobby(p1, game.VariantSpanish)
	if err := m.JoinLobby(p2, code); err != nil {
		t.Fatalf("JoinLobby: %v", err)
	}

	// Setup: Red C3->D4, White F6->E5, then Red ignores capture and moves A3->B4.
	m.HandleAction(p1, protocol.MovePieceAction{From: game.Coord{5, 2}, To: game.Coord{4, 3}})
	m.HandleAction(p2, protocol.MovePieceAction{From: game.Coord{2, 5}, To: game.Coord{3, 4}})
	m.HandleAction(p1, protocol.MovePieceAction{From: game.Coord{5, 0}, To: game.Coord{4, 1}})

	// White huffs Red's piece at D4 (4,3).
	m.HandleAction(p2, protocol.HuffAction{Target: game.Coord{4, 3}})

	l, _ := p2.getLobby()
	if l.Board.PieceCount(game.Player1) != 11 {
		t.Fatalf("expected Red piece count 11 after huff, got %d", l.Board.PieceCount(game.Player1))
	}
	if l.Board.Turn != game.Player2 {
		t.Fatalf("expected White to keep turn after huffing")
	}
}
