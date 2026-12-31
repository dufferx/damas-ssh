package ai

import (
	"math/rand"
	"testing"

	"github.com/dufferx/damas-ssh/internal/game"
)

func TestCPUTakesObviousCaptureOnHard(t *testing.T) {
	b := &game.Board{Variant: game.VariantSpanish, Turn: game.Player2}
	b.Cells[2][3] = game.Piece{Owner: game.Player2} // D6
	b.Cells[3][4] = game.Piece{Owner: game.Player1} // E5 (capturable!)
	b.Cells[7][0] = game.Piece{Owner: game.Player1} // A1

	rng := rand.New(rand.NewSource(42))
	st, ok := ChooseMove(b, game.Player2, DifficultyHard, rng)
	if !ok {
		t.Fatal("expected CPU to find a move")
	}
	if st.From != (game.Coord{Row: 2, Col: 3}) || st.To != (game.Coord{Row: 4, Col: 5}) {
		t.Fatalf("expected CPU to capture D6->F4, got %+v", st)
	}
}

func TestCPUFindsWinningDoubleJump(t *testing.T) {
	b := &game.Board{Variant: game.VariantSpanish, Turn: game.Player2}
	b.Cells[1][2] = game.Piece{Owner: game.Player2} // C7
	b.Cells[2][3] = game.Piece{Owner: game.Player1} // D6
	b.Cells[4][5] = game.Piece{Owner: game.Player1} // F4 (both capturable in chain!)

	rng := rand.New(rand.NewSource(1))
	st1, ok := ChooseMove(b, game.Player2, DifficultyHard, rng)
	if !ok {
		t.Fatal("expected first jump")
	}
	mv1, err := b.MakeMove(game.Player2, st1.From, st1.To)
	if err != nil || !mv1.ChainGoing {
		t.Fatalf("expected first jump to continue chain, err=%v mv=%+v", err, mv1)
	}

	st2, ok := ChooseMove(b, game.Player2, DifficultyHard, rng)
	if !ok {
		t.Fatal("expected second jump")
	}
	if _, err := b.MakeMove(game.Player2, st2.From, st2.To); err != nil {
		t.Fatalf("second jump failed: %v", err)
	}
	if b.Winner != game.Player2 {
		t.Fatalf("expected CPU to win after double jump, winner=%v", b.Winner)
	}
}

func TestCPUHuffsOnHardWhenHumanMissesCapture(t *testing.T) {
	b := &game.Board{Variant: game.VariantSpanish, Turn: game.Player1}
	b.Cells[4][3] = game.Piece{Owner: game.Player1} // D4 can capture E5
	b.Cells[3][4] = game.Piece{Owner: game.Player2} // E5
	b.Cells[7][6] = game.Piece{Owner: game.Player1} // G1
	b.Cells[0][1] = game.Piece{Owner: game.Player2} // B8

	// Human ignores capture and moves G1 -> H2.
	if _, err := b.MakeMove(game.Player1, game.Coord{7, 6}, game.Coord{6, 7}); err != nil {
		t.Fatalf("human move failed: %v", err)
	}

	rng := rand.New(rand.NewSource(99))
	target, ok := ChooseHuff(b, game.Player2, DifficultyHard, rng)
	if !ok || target != (game.Coord{Row: 4, Col: 3}) {
		t.Fatalf("expected Hard CPU to huff D4, got ok=%v target=%+v", ok, target)
	}
}

func TestCPUOpeningMoveSpeed(t *testing.T) {
	b := game.NewBoard(game.VariantSpanish)
	rng := rand.New(rand.NewSource(7))
	for _, diff := range []Difficulty{DifficultyEasy, DifficultyMedium, DifficultyHard} {
		st, ok := ChooseMove(b, game.Player1, diff, rng)
		if !ok {
			t.Fatalf("no opening move for %v", diff)
		}
		if _, err := b.Clone().MakeMove(game.Player1, st.From, st.To); err != nil {
			t.Fatalf("CPU generated illegal move %+v for %v: %v", st, diff, err)
		}
	}
}
