package protocol

import (
	"github.com/dufferx/damas-ssh/internal/ai"
	"github.com/dufferx/damas-ssh/internal/game"
)

// PlayerAction is sent from a client's TUI to the server.
type PlayerAction interface {
	isPlayerAction()
}

type CreateGameAction struct {
	Variant game.Variant
}
type JoinGameAction struct{ Code string }
type QuickMatchAction struct {
	Variant game.Variant
}
type StartCPUGameAction struct {
	Variant    game.Variant
	Difficulty ai.Difficulty
}
type MovePieceAction struct {
	From game.Coord
	To   game.Coord
}
type HuffAction struct {
	Target game.Coord
}
type EndChainAction struct{}
type RematchAction struct{}
type LeaveLobbyAction struct{}

func (CreateGameAction) isPlayerAction() {}
func (JoinGameAction) isPlayerAction()   {}
func (QuickMatchAction) isPlayerAction()   {}
func (StartCPUGameAction) isPlayerAction() {}
func (MovePieceAction) isPlayerAction()    {}
func (HuffAction) isPlayerAction()       {}
func (EndChainAction) isPlayerAction()   {}
func (RematchAction) isPlayerAction()    {}
func (LeaveLobbyAction) isPlayerAction() {}

// Server -> Client messages (delivered into tea.Program).

type GameCreatedMsg struct {
	Code    string
	Variant game.Variant
}

type GameStartMsg struct {
	Code         string
	YourRole     game.PlayerID
	OpponentName string
	Board        *game.Board
}

type BoardUpdateMsg struct {
	Board *game.Board
	Move  game.Move
}

type HuffMsg struct {
	Board    *game.Board
	Event    game.HuffEvent
	ByName   string
}

type ChainEndedMsg struct {
	Board  *game.Board
	ByName string
	ByRole game.PlayerID
}

type GameOverMsg struct {
	Winner     game.PlayerID
	IsDraw     bool
	YourRole   game.PlayerID
	WinnerName string
	Board      *game.Board
	Reason     string
	CanRematch bool
}

type ErrorMsg struct {
	Text string
}
