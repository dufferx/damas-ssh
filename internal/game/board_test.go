package game

import "testing"

func TestInitialBoardMatchesStandard8x8(t *testing.T) {
	b := NewBoard(VariantSpanish)
	if b.PieceCount(Player1) != 12 || b.PieceCount(Player2) != 12 {
		t.Fatalf("expected 12 pieces per side, got p1=%d p2=%d", b.PieceCount(Player1), b.PieceCount(Player2))
	}
	if b.Cells[7][0].Owner != Player1 || b.Cells[0][1].Owner != Player2 {
		t.Fatalf("unexpected corner piece placement: A1=%+v B8=%+v", b.Cells[7][0], b.Cells[0][1])
	}
	for r := 3; r <= 4; r++ {
		for c := 0; c < BoardSize; c++ {
			if b.Cells[r][c].Owner != Empty {
				t.Fatalf("expected empty middle square (%d,%d)", r, c)
			}
		}
	}
}

func TestPawnMoveAndBackwardDisallowed(t *testing.T) {
	b := NewBoard(VariantSpanish)
	if _, err := b.MakeMove(Player1, Coord{5, 2}, Coord{4, 3}); err != nil {
		t.Fatalf("expected valid opening move: %v", err)
	}
	if b.Turn != Player2 {
		t.Fatalf("expected Player2 turn")
	}
	if _, err := b.MakeMove(Player2, Coord{2, 5}, Coord{3, 4}); err != nil {
		t.Fatalf("expected valid white move: %v", err)
	}
	if _, err := b.MakeMove(Player1, Coord{4, 3}, Coord{5, 2}); err == nil {
		t.Fatalf("expected backward pawn move to be rejected")
	}
}

func TestFreeMoveAndHuffWhenMissedCaptureWithOtherPiece(t *testing.T) {
	b := &Board{Variant: VariantSpanish, Turn: Player1}
	// Red at D4 (4,3) can capture White at E5 (3,4) -> F6 (2,5).
	b.Cells[4][3] = Piece{Owner: Player1}
	b.Cells[3][4] = Piece{Owner: Player2}
	b.Cells[0][7] = Piece{Owner: Player2}
	// Another Red at G1 (7,6) can slide quietly to H2 (6,7).
	b.Cells[7][6] = Piece{Owner: Player1}

	// Under huffing rules, moving G1->H2 is ALLOWED (not blocked!).
	if _, err := b.MakeMove(Player1, Coord{7, 6}, Coord{6, 7}); err != nil {
		t.Fatalf("expected non-capture move to be allowed under huffing rules: %v", err)
	}
	if b.Turn != Player2 {
		t.Fatalf("expected Player2 turn")
	}

	// Clone must NOT leak Huffable to UI clients.
	if b.Clone().Huffable != nil {
		t.Fatal("Clone() must strip Huffable so UI has zero spoilers")
	}

	// Huffing the wrong Red piece (H2) must fail.
	if _, err := b.Huff(Player2, Coord{6, 7}); err == nil {
		t.Fatal("expected huffing non-offending piece H2 to fail")
	}

	// Huffing D4 (4,3) succeeds, removes it, and Player2 STILL has their turn!
	ev, err := b.Huff(Player2, Coord{4, 3})
	if err != nil {
		t.Fatalf("expected huff on D4 to succeed: %v", err)
	}
	if ev.Target != (Coord{4, 3}) || b.Cells[4][3].Owner != Empty {
		t.Fatalf("expected D4 to be removed after huff")
	}
	if b.Turn != Player2 {
		t.Fatalf("expected Player2 to keep their turn after huffing")
	}

	// Second huff in same turn must fail.
	if _, err := b.Huff(Player2, Coord{6, 7}); err == nil {
		t.Fatal("expected second huff in same turn to fail")
	}

	// Player2 can now play their normal turn!
	if _, err := b.MakeMove(Player2, Coord{3, 4}, Coord{4, 3}); err != nil {
		t.Fatalf("expected Player2 normal move after huff to succeed: %v", err)
	}
	if b.Turn != Player1 {
		t.Fatalf("expected turn to pass to Player1 after Player2 moves")
	}
}

func TestHuffTracksMovedOffendingPieceAndExpiresIfIgnored(t *testing.T) {
	b := &Board{Variant: VariantSpanish, Turn: Player1}
	// Red at D4 (4,3) can jump White at E5 (3,4), OR slide quietly to C5 (3,2).
	b.Cells[4][3] = Piece{Owner: Player1}
	b.Cells[3][4] = Piece{Owner: Player2}
	b.Cells[0][7] = Piece{Owner: Player2}

	// Red moves the very capturing piece quietly D4 -> C5 (3,2)!
	if _, err := b.MakeMove(Player1, Coord{4, 3}, Coord{3, 2}); err != nil {
		t.Fatalf("expected quiet move of capturing piece to be allowed: %v", err)
	}
	// Now the offending piece is at C5 (3,2)!
	if !b.Huffable[Coord{3, 2}] {
		t.Fatalf("expected moved offending piece to be tracked at new coord (3,2), got %+v", b.Huffable)
	}

	// If Player2 does NOT notice and moves instead, huff opportunity expires!
	if _, err := b.MakeMove(Player2, Coord{0, 7}, Coord{1, 6}); err != nil {
		t.Fatalf("expected Player2 move to succeed: %v", err)
	}
	if len(b.Huffable) != 0 {
		t.Fatalf("expected huff opportunity to expire once opponent moved")
	}
}

func TestMultiJumpChainAndEarlyStopBecomesHuffable(t *testing.T) {
	b := &Board{Variant: VariantSpanish, Turn: Player1}
	b.Cells[6][1] = Piece{Owner: Player1}
	b.Cells[5][2] = Piece{Owner: Player2}
	b.Cells[3][4] = Piece{Owner: Player2}
	b.Cells[0][7] = Piece{Owner: Player2}

	// First jump: (6,1) -> (4,3), capturing (5,2).
	mv1, err := b.MakeMove(Player1, Coord{6, 1}, Coord{4, 3})
	if err != nil {
		t.Fatalf("first jump failed: %v", err)
	}
	if !mv1.ChainGoing || b.Turn != Player1 || b.ChainPiece == nil {
		t.Fatalf("expected chain continuation option at (4,3)")
	}

	// Player1 stops chain early (forgets 2nd jump).
	if err := b.EndChain(Player1); err != nil {
		t.Fatalf("EndChain failed: %v", err)
	}
	if b.Turn != Player2 || b.ChainPiece != nil {
		t.Fatalf("expected turn to pass to Player2 after EndChain")
	}

	// Player2 can huff the piece at (4,3) for leaving the multi-jump unfinished!
	if _, err := b.Huff(Player2, Coord{4, 3}); err != nil {
		t.Fatalf("expected Player2 to be able to huff unfinished chain piece at (4,3): %v", err)
	}
	// That was Player1's last piece -> Player2 wins immediately!
	if b.Winner != Player2 {
		t.Fatalf("expected Player2 to win after huffing Player1's last piece")
	}
}

func TestPromotionAndFlyingKingVsShortKing(t *testing.T) {
	b := &Board{Variant: VariantSpanish, Turn: Player1}
	b.Cells[2][1] = Piece{Owner: Player1}
	b.Cells[1][2] = Piece{Owner: Player2}
	b.Cells[1][4] = Piece{Owner: Player2}
	b.Cells[7][6] = Piece{Owner: Player2}

	mv, err := b.MakeMove(Player1, Coord{2, 1}, Coord{0, 3})
	if err != nil {
		t.Fatalf("promotion jump failed: %v", err)
	}
	if !mv.Promoted || !b.Cells[0][3].IsKing || mv.ChainGoing || b.Turn != Player2 {
		t.Fatalf("expected promotion to king and immediate turn end")
	}

	// Flying king in Spanish vs 1-step king in English.
	sp := &Board{Variant: VariantSpanish, Turn: Player1}
	sp.Cells[7][0] = Piece{Owner: Player1, IsKing: true}
	sp.Cells[4][3] = Piece{Owner: Player2}
	sp.Cells[0][7] = Piece{Owner: Player2}
	spMoves := sp.ValidMoves(Coord{7, 0})
	// 2 quiet slides (6,1), (5,2) + 3 long-range captures (3,4), (2,5), (1,6) = 5 moves!
	if len(spMoves) != 5 {
		t.Fatalf("expected 5 moves (2 slides + 3 captures) for flying king, got %d: %+v", len(spMoves), spMoves)
	}

	en := &Board{Variant: VariantEnglish, Turn: Player1}
	en.Cells[7][0] = Piece{Owner: Player1, IsKing: true}
	en.Cells[4][3] = Piece{Owner: Player2}
	enMoves := en.ValidMoves(Coord{7, 0})
	if len(enMoves) != 1 || enMoves[Coord{6, 1}].Captured != nil {
		t.Fatalf("expected single 1-step quiet move for English king, got %+v", enMoves)
	}
}

func TestWinByStalemateNoMoves(t *testing.T) {
	b := &Board{Variant: VariantEnglish, Turn: Player1}
	b.Cells[6][7] = Piece{Owner: Player2}
	b.Cells[7][6] = Piece{Owner: Player1}
	b.Cells[5][4] = Piece{Owner: Player1}

	if _, err := b.MakeMove(Player1, Coord{5, 4}, Coord{4, 3}); err != nil {
		t.Fatalf("move failed: %v", err)
	}
	if b.Winner != Player1 {
		t.Fatalf("expected Player1 win when opponent has 0 legal moves, got %v", b.Winner)
	}
}

func TestLastTurnTracksFullMultiJumpTrail(t *testing.T) {
	b := &Board{Variant: VariantSpanish, Turn: Player1}
	b.Cells[6][1] = Piece{Owner: Player1} // B2
	b.Cells[5][2] = Piece{Owner: Player2} // C3
	b.Cells[3][4] = Piece{Owner: Player2} // E5
	b.Cells[0][7] = Piece{Owner: Player2} // H8

	if _, err := b.MakeMove(Player1, Coord{6, 1}, Coord{4, 3}); err != nil {
		t.Fatalf("hop 1 failed: %v", err)
	}
	if _, err := b.MakeMove(Player1, Coord{4, 3}, Coord{2, 5}); err != nil {
		t.Fatalf("hop 2 failed: %v", err)
	}

	if b.LastTurn == nil {
		t.Fatal("expected LastTurn to be recorded")
	}
	if len(b.LastTurn.Path) != 3 {
		t.Fatalf("expected 3 coords in full multi-jump path, got %+v", b.LastTurn.Path)
	}
	if b.LastTurn.Path[0] != (Coord{6, 1}) || b.LastTurn.Path[1] != (Coord{4, 3}) || b.LastTurn.Path[2] != (Coord{2, 5}) {
		t.Fatalf("unexpected path: %+v", b.LastTurn.Path)
	}
	if len(b.LastTurn.Captured) != 2 {
		t.Fatalf("expected 2 captured coords in LastTurn, got %+v", b.LastTurn.Captured)
	}
}
