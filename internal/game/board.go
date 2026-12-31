package game

import (
	"errors"
	"fmt"
)

const BoardSize = 8

// PlayerID identifies a side in Checkers (Damas 8x8).
type PlayerID int

const (
	Empty   PlayerID = 0
	Player1 PlayerID = 1 // Rojas (empieza abajo, filas 1..3 / rows 5..7, sube hacia row 0)
	Player2 PlayerID = 2 // Blancas (empieza arriba, filas 6..8 / rows 0..2, baja hacia row 7)
)

// Opponent returns the other player.
func (p PlayerID) Opponent() PlayerID {
	if p == Player1 {
		return Player2
	}
	if p == Player2 {
		return Player1
	}
	return Empty
}

// ColorName returns the Spanish display color for p.
func (p PlayerID) ColorName() string {
	switch p {
	case Player1:
		return "Rojas"
	case Player2:
		return "Blancas"
	default:
		return ""
	}
}

// Variant defines the Checkers ruleset.
type Variant int

const (
	// VariantSpanish: Damas Españolas / Mexicanas (dama voladora + regla de soplar).
	VariantSpanish Variant = iota
	// VariantEnglish: Damas Inglesas / Checkers (dama de 1 paso + regla de soplar).
	VariantEnglish
)

// String returns a human-readable Spanish label for the variant.
func (v Variant) String() string {
	if v == VariantEnglish {
		return "Damas Inglesas (dama corta)"
	}
	return "Damas Españolas (dama voladora)"
}

// Piece represents a single checker (pawn or crowned king/dama).
type Piece struct {
	Owner  PlayerID
	IsKing bool
}

// Coord identifies a square on the 8x8 board (Row 0 = rank 8 top, Row 7 = rank 1 bottom; Col 0 = A .. Col 7 = H).
type Coord struct {
	Row int
	Col int
}

// IsValidCoord returns true if c is inside the 8x8 grid.
func IsValidCoord(c Coord) bool {
	return c.Row >= 0 && c.Row < BoardSize && c.Col >= 0 && c.Col < BoardSize
}

// IsPlayableSquare returns true for dark squares: (row+col)%2 == 1.
// Bottom-left A1 (row 7, col 0) is playable, matching standard 8x8 checkers boards.
func IsPlayableSquare(c Coord) bool {
	return IsValidCoord(c) && (c.Row+c.Col)%2 == 1
}

// FormatCoord returns standard algebraic notation (e.g. A1, C3, H8).
func FormatCoord(c Coord) string {
	return fmt.Sprintf("%c%d", 'A'+c.Col, BoardSize-c.Row)
}

// StepOption represents a single legal move or jump step from a piece.
type StepOption struct {
	To       Coord
	Captured *Coord // non-nil when this step captures an enemy piece
}

// Move records the last executed step/jump for UI display.
type Move struct {
	Player     PlayerID
	From       Coord
	To         Coord
	Captured   *Coord
	Promoted   bool
	ChainGoing bool
}

// HuffEvent records a successful "soplo" (huffing an opponent's piece that missed a capture).
type HuffEvent struct {
	ByPlayer PlayerID
	Target   Coord
	WasKing  bool
}

// TurnTrace captures the complete sequence of squares and captured enemy pieces
// from the most recent turn (including all hops of a multi-jump chain).
type TurnTrace struct {
	TurnNum  int
	Player   PlayerID
	Path     []Coord // [origin, hop1, ..., destination]
	Captured []Coord // all enemy pieces captured during this turn
	Promoted bool
}

// Board holds the full state of a 2-player Checkers (Damas 8x8) match with the
// traditional "soplar" (huffing) rule: captures are NOT forced or highlighted;
// if a player fails to capture (or stops a capture chain early), the opponent
// may huff that piece before making their own move.
type Board struct {
	Cells             [BoardSize][BoardSize]Piece
	Variant           Variant
	Turn              PlayerID
	Winner            PlayerID
	IsDraw            bool
	MoveCount         int
	QuietMoves        int // moves without capture or pawn move (40 => draw)
	ChainPiece        *Coord
	ChainVisited      map[Coord]bool // enemy pieces already captured in current chain
	Huffable          map[Coord]bool // opponent pieces eligible to be huffed BEFORE current turn player moves
	LastMove          *Move
	LastTurn          *TurnTrace
	LastHuff          *HuffEvent
	CapturedByPlayer1 int
	CapturedByPlayer2 int
}

var diagDirs = [4]Coord{
	{Row: -1, Col: -1}, // Up-Left
	{Row: -1, Col: 1},  // Up-Right
	{Row: 1, Col: -1},  // Down-Left
	{Row: 1, Col: 1},   // Down-Right
}

// NewBoard creates a freshly initialized 8x8 Checkers board with 12 pieces per side.
func NewBoard(variant Variant) *Board {
	b := &Board{
		Variant: variant,
		Turn:    Player1, // Rojas start
	}
	// Player 2 (Blancas) on top 3 rows (rows 0, 1, 2 -> ranks 8, 7, 6).
	for r := 0; r < 3; r++ {
		for c := 0; c < BoardSize; c++ {
			if IsPlayableSquare(Coord{Row: r, Col: c}) {
				b.Cells[r][c] = Piece{Owner: Player2}
			}
		}
	}
	// Player 1 (Rojas) on bottom 3 rows (rows 5, 6, 7 -> ranks 3, 2, 1).
	for r := 5; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if IsPlayableSquare(Coord{Row: r, Col: c}) {
				b.Cells[r][c] = Piece{Owner: Player1}
			}
		}
	}
	return b
}

// Clone returns a deep copy of the board safe for concurrent rendering.
// Note: Huffable is intentionally NOT exposed to UI rendering decisions (clients must spot misses themselves).
func (b *Board) Clone() *Board {
	cp := *b
	if b.ChainPiece != nil {
		c := *b.ChainPiece
		cp.ChainPiece = &c
	}
	if b.ChainVisited != nil {
		cp.ChainVisited = make(map[Coord]bool, len(b.ChainVisited))
		for k, v := range b.ChainVisited {
			cp.ChainVisited[k] = v
		}
	}
	// Strip huff hints from client-facing snapshot so the UI never leaks huffable pieces.
	cp.Huffable = nil
	if b.LastMove != nil {
		m := *b.LastMove
		if b.LastMove.Captured != nil {
			capC := *b.LastMove.Captured
			m.Captured = &capC
		}
		cp.LastMove = &m
	}
	if b.LastTurn != nil {
		t := TurnTrace{
			TurnNum:  b.LastTurn.TurnNum,
			Player:   b.LastTurn.Player,
			Path:     append([]Coord(nil), b.LastTurn.Path...),
			Captured: append([]Coord(nil), b.LastTurn.Captured...),
			Promoted: b.LastTurn.Promoted,
		}
		cp.LastTurn = &t
	}
	if b.LastHuff != nil {
		h := *b.LastHuff
		cp.LastHuff = &h
	}
	return &cp
}

// PieceCount returns how many pieces remain on the board for player p.
func (b *Board) PieceCount(p PlayerID) int {
	n := 0
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if b.Cells[r][c].Owner == p {
				n++
			}
		}
	}
	return n
}

// IsOver returns true if the match ended in a win or draw.
func (b *Board) IsOver() bool {
	return b.Winner != Empty || b.IsDraw
}

// ValidMoves returns all legal immediate destinations for the piece at 'from'
// for the current turn player. Captures do NOT block non-capture moves (huffing rule).
func (b *Board) ValidMoves(from Coord) map[Coord]StepOption {
	res := make(map[Coord]StepOption)
	if b.IsOver() || !IsValidCoord(from) {
		return res
	}
	piece := b.Cells[from.Row][from.Col]
	if piece.Owner != b.Turn {
		return res
	}
	all := b.AllLegalMoves(b.Turn)
	for _, opt := range all[from] {
		res[opt.To] = opt
	}
	return res
}

// AllLegalMoves returns a map from piece Coord -> legal StepOptions for player p.
// Under traditional "soplar" (huffing) rules:
//   - If ChainPiece is active, ONLY that piece may continue jumping (or player may EndChain).
//   - Otherwise, ALL quiet moves AND ALL capture moves are legal (no forced capture lock).
func (b *Board) AllLegalMoves(p PlayerID) map[Coord][]StepOption {
	result := make(map[Coord][]StepOption)
	if b.IsOver() || p == Empty {
		return result
	}

	if b.ChainPiece != nil {
		cp := *b.ChainPiece
		piece := b.Cells[cp.Row][cp.Col]
		if piece.Owner == p {
			caps := b.rawCaptureSteps(cp, piece, b.ChainVisited)
			if len(caps) > 0 {
				result[cp] = caps
			}
		}
		return result
	}

	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			piece := b.Cells[r][c]
			if piece.Owner != p {
				continue
			}
			from := Coord{Row: r, Col: c}
			var opts []StepOption
			opts = append(opts, b.rawCaptureSteps(from, piece, nil)...)
			opts = append(opts, b.rawQuietMoves(from, piece)...)
			if len(opts) > 0 {
				result[from] = opts
			}
		}
	}
	return result
}

func forwardRowDir(p PlayerID) int {
	if p == Player1 {
		return -1 // Rojas move upward (row 7 -> row 0)
	}
	return 1 // Blancas move downward (row 0 -> row 7)
}

func promotionRow(p PlayerID) int {
	if p == Player1 {
		return 0
	}
	return BoardSize - 1
}

func allowedDirs(piece Piece) []Coord {
	if piece.IsKing {
		return diagDirs[:]
	}
	dr := forwardRowDir(piece.Owner)
	return []Coord{
		{Row: dr, Col: -1},
		{Row: dr, Col: 1},
	}
}

func (b *Board) rawQuietMoves(from Coord, piece Piece) []StepOption {
	var opts []StepOption
	dirs := allowedDirs(piece)
	flying := piece.IsKing && b.Variant == VariantSpanish

	for _, d := range dirs {
		r, c := from.Row+d.Row, from.Col+d.Col
		for IsValidCoord(Coord{Row: r, Col: c}) {
			if b.Cells[r][c].Owner != Empty {
				break
			}
			opts = append(opts, StepOption{To: Coord{Row: r, Col: c}})
			if !flying {
				break
			}
			r += d.Row
			c += d.Col
		}
	}
	return opts
}

func (b *Board) rawCaptureSteps(from Coord, piece Piece, excluded map[Coord]bool) []StepOption {
	var opts []StepOption
	dirs := allowedDirs(piece)
	flying := piece.IsKing && b.Variant == VariantSpanish
	enemy := piece.Owner.Opponent()

	for _, d := range dirs {
		if !flying {
			mid := Coord{Row: from.Row + d.Row, Col: from.Col + d.Col}
			dst := Coord{Row: from.Row + 2*d.Row, Col: from.Col + 2*d.Col}
			if !IsValidCoord(mid) || !IsValidCoord(dst) {
				continue
			}
			if b.Cells[mid.Row][mid.Col].Owner == enemy && !excluded[mid] && b.Cells[dst.Row][dst.Col].Owner == Empty {
				capCoord := mid
				opts = append(opts, StepOption{To: dst, Captured: &capCoord})
			}
			continue
		}

		// Flying king (Damas Españolas): scan along diagonal for the first occupied square.
		r, c := from.Row+d.Row, from.Col+d.Col
		for IsValidCoord(Coord{Row: r, Col: c}) && b.Cells[r][c].Owner == Empty {
			r += d.Row
			c += d.Col
		}
		if !IsValidCoord(Coord{Row: r, Col: c}) {
			continue
		}
		mid := Coord{Row: r, Col: c}
		if b.Cells[mid.Row][mid.Col].Owner != enemy || excluded[mid] {
			continue
		}
		lr, lc := mid.Row+d.Row, mid.Col+d.Col
		for IsValidCoord(Coord{Row: lr, Col: lc}) && b.Cells[lr][lc].Owner == Empty {
			capCoord := mid
			opts = append(opts, StepOption{To: Coord{Row: lr, Col: lc}, Captured: &capCoord})
			lr += d.Row
			lc += d.Col
		}
	}
	return opts
}

// piecesWithCapture returns all coordinates of player p's pieces that can capture right now.
func (b *Board) piecesWithCapture(p PlayerID) []Coord {
	var list []Coord
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			piece := b.Cells[r][c]
			if piece.Owner != p {
				continue
			}
			from := Coord{Row: r, Col: c}
			if len(b.rawCaptureSteps(from, piece, nil)) > 0 {
				list = append(list, from)
			}
		}
	}
	return list
}

// MakeMove validates and executes a single step or capture for player from -> to.
// If player misses an available capture, the offending piece(s) are recorded in
// b.Huffable so the opponent can huff one before taking their turn.
func (b *Board) MakeMove(player PlayerID, from, to Coord) (Move, error) {
	if b.IsOver() {
		return Move{}, errors.New("la partida ya terminó")
	}
	if b.Turn != player {
		return Move{}, errors.New("no es tu turno")
	}
	if !IsValidCoord(from) || !IsValidCoord(to) {
		return Move{}, errors.New("coordenada fuera del tablero")
	}
	piece := b.Cells[from.Row][from.Col]
	if piece.Owner != player {
		return Move{}, errors.New("no hay una ficha tuya en esa casilla")
	}

	valid := b.ValidMoves(from)
	opt, ok := valid[to]
	if !ok {
		return Move{}, errors.New("movimiento inválido")
	}

	// Snapshot which pieces had an available capture BEFORE this move (only on first step of turn).
	var hadCapture []Coord
	startingNewTurn := b.ChainPiece == nil
	if startingNewTurn {
		hadCapture = b.piecesWithCapture(player)
	}

	// Any previous huff opportunity and previous huff visual marker expire once 'player' moves.
	b.Huffable = nil
	b.LastHuff = nil

	wasKing := piece.IsKing
	b.Cells[from.Row][from.Col] = Piece{}
	b.Cells[to.Row][to.Col] = piece

	var captured *Coord
	if opt.Captured != nil {
		capC := *opt.Captured
		captured = &capC
		if b.ChainVisited == nil {
			b.ChainVisited = make(map[Coord]bool)
		}
		b.ChainVisited[capC] = true
		b.Cells[capC.Row][capC.Col] = Piece{}
		if player == Player1 {
			b.CapturedByPlayer1++
		} else {
			b.CapturedByPlayer2++
		}
	}

	// Check promotion (crown to King / Dama).
	promoted := false
	if !piece.IsKing && to.Row == promotionRow(player) {
		piece.IsKing = true
		b.Cells[to.Row][to.Col] = piece
		promoted = true
	}

	// Check if a capture chain can continue from 'to'.
	chainGoing := false
	if captured != nil && !promoted {
		further := b.rawCaptureSteps(to, piece, b.ChainVisited)
		if len(further) > 0 {
			chainGoing = true
			cp := to
			b.ChainPiece = &cp
		}
	}

	mv := Move{
		Player:     player,
		From:       from,
		To:         to,
		Captured:   captured,
		Promoted:   promoted,
		ChainGoing: chainGoing,
	}
	b.LastMove = &mv

	if startingNewTurn || b.LastTurn == nil || b.LastTurn.Player != player {
		trace := &TurnTrace{
			TurnNum:  b.MoveCount + 1,
			Player:   player,
			Path:     []Coord{from, to},
			Promoted: promoted,
		}
		if captured != nil {
			trace.Captured = []Coord{*captured}
		}
		b.LastTurn = trace
	} else {
		b.LastTurn.Path = append(b.LastTurn.Path, to)
		if captured != nil {
			b.LastTurn.Captured = append(b.LastTurn.Captured, *captured)
		}
		if promoted {
			b.LastTurn.Promoted = true
		}
	}

	if !chainGoing {
		// Record huffable pieces if player had a capture available and did NOT capture.
		if captured == nil && len(hadCapture) > 0 {
			b.Huffable = make(map[Coord]bool, len(hadCapture))
			for _, c := range hadCapture {
				if c == from {
					// Player moved the capturing piece quietly — track its new position!
					b.Huffable[to] = true
				} else {
					b.Huffable[c] = true
				}
			}
		}

		b.finishTurn(player, captured != nil || !wasKing)
	}

	return mv, nil
}

// EndChain lets the active player stop a multi-jump early. Because another jump
// was available, that piece becomes huffable by the opponent on their turn!
func (b *Board) EndChain(player PlayerID) error {
	if b.IsOver() {
		return errors.New("la partida ya terminó")
	}
	if b.Turn != player || b.ChainPiece == nil {
		return errors.New("no hay un salto múltiple activo")
	}
	cp := *b.ChainPiece
	b.Huffable = map[Coord]bool{cp: true}
	b.finishTurn(player, true)
	return nil
}

func (b *Board) finishTurn(player PlayerID, resetQuiet bool) {
	b.ChainPiece = nil
	b.ChainVisited = nil
	b.MoveCount++

	if resetQuiet {
		b.QuietMoves = 0
	} else {
		b.QuietMoves++
	}

	opp := player.Opponent()
	if b.PieceCount(opp) == 0 || len(b.AllLegalMoves(opp)) == 0 {
		b.Winner = player
	} else if b.QuietMoves >= 40 {
		b.IsDraw = true
	} else {
		b.Turn = opp
	}
}

// Huff executes the "soplar" penalty: if the opponent missed a capture on the
// previous turn with the piece at 'target', that piece is removed from the board
// and 'player' keeps their turn to move normally.
func (b *Board) Huff(player PlayerID, target Coord) (HuffEvent, error) {
	if b.IsOver() {
		return HuffEvent{}, errors.New("la partida ya terminó")
	}
	if b.Turn != player {
		return HuffEvent{}, errors.New("solo puedes soplar en tu turno")
	}
	if b.ChainPiece != nil {
		return HuffEvent{}, errors.New("no puedes soplar en medio de un salto")
	}
	if !IsValidCoord(target) {
		return HuffEvent{}, errors.New("coordenada fuera del tablero")
	}

	opp := player.Opponent()
	piece := b.Cells[target.Row][target.Col]
	if piece.Owner != opp {
		return HuffEvent{}, errors.New("coloca el cursor sobre una ficha rival para soplar")
	}
	if !b.Huffable[target] {
		return HuffEvent{}, errors.New("esa ficha no omitió ninguna captura")
	}

	// Remove the huffed piece!
	b.Cells[target.Row][target.Col] = Piece{}
	b.Huffable = nil // Only one huff allowed per missed-capture turn.
	b.QuietMoves = 0
	if player == Player1 {
		b.CapturedByPlayer1++
	} else {
		b.CapturedByPlayer2++
	}

	ev := HuffEvent{
		ByPlayer: player,
		Target:   target,
		WasKing:  piece.IsKing,
	}
	b.LastHuff = &ev

	if b.PieceCount(opp) == 0 {
		b.Winner = player
	}

	return ev, nil
}

// MovablePieces returns all coordinates of pieces belonging to p that have at least one legal move.
func (b *Board) MovablePieces(p PlayerID) []Coord {
	all := b.AllLegalMoves(p)
	var list []Coord
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			coord := Coord{Row: r, Col: c}
			if len(all[coord]) > 0 {
				list = append(list, coord)
			}
		}
	}
	return list
}

// MoveCursor moves a cursor on the 8x8 board (staying inside bounds).
func MoveCursor(cur Coord, dir string) Coord {
	switch dir {
	case "up":
		if cur.Row > 0 {
			cur.Row--
		}
	case "down":
		if cur.Row < BoardSize-1 {
			cur.Row++
		}
	case "left":
		if cur.Col > 0 {
			cur.Col--
		}
	case "right":
		if cur.Col < BoardSize-1 {
			cur.Col++
		}
	}
	return cur
}
