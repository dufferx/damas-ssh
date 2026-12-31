package server

import (
	"testing"
	"time"

	"github.com/dufferx/damas-ssh/internal/ai"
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

func TestCPUGameRepliesAndRematchSwapsSides(t *testing.T) {
	m := NewManager()
	m.CPUDelay = 5 * time.Millisecond
	human := m.NewPlayer("dufferx")

	m.HandleAction(human, protocol.StartCPUGameAction{
		Variant:    game.VariantSpanish,
		Difficulty: ai.DifficultyMedium,
	})

	l, role := human.getLobby()
	if l == nil || !l.IsCPU || role != game.Player1 {
		t.Fatalf("expected CPU lobby with human as Player1")
	}

	// Human makes opening move C3 -> D4; CPU should reply automatically and pass turn back to Player1.
	m.HandleAction(human, protocol.MovePieceAction{
		From: game.Coord{Row: 5, Col: 2},
		To:   game.Coord{Row: 4, Col: 3},
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		l.mu.Lock()
		moves := l.Board.MoveCount
		turn := l.Board.Turn
		l.mu.Unlock()
		if moves >= 2 && turn == game.Player1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	l.mu.Lock()
	if l.Board.MoveCount < 2 || l.Board.Turn != game.Player1 {
		t.Fatalf("expected CPU to reply, got MoveCount=%d Turn=%v", l.Board.MoveCount, l.Board.Turn)
	}
	l.mu.Unlock()

	// Rematch swaps sides: CPU becomes Player1 (Rojas) and opens automatically!
	m.HandleAction(human, protocol.RematchAction{})

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		l.mu.Lock()
		moves := l.Board.MoveCount
		turn := l.Board.Turn
		l.mu.Unlock()
		if moves >= 1 && turn == game.Player2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	_, newRole := human.getLobby()
	if newRole != game.Player2 {
		t.Fatalf("expected human to swap to Player2 on CPU rematch, got %v", newRole)
	}
	l.mu.Lock()
	if l.Board.MoveCount < 1 || l.Board.Turn != game.Player2 {
		t.Fatalf("expected CPU to make opening move as Rojas after rematch, MoveCount=%d Turn=%v", l.Board.MoveCount, l.Board.Turn)
	}
	l.mu.Unlock()

	m.Disconnect(human)
}
