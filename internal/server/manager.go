package server

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dufferx/damas-ssh/internal/game"
	"github.com/dufferx/damas-ssh/internal/protocol"
)

const (
	codeCharset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	codeLength  = 4
)

// Config holds SSH server settings.
type Config struct {
	Host        string
	Port        int
	HostKeyPath string
}

// DefaultConfig returns LAN-ready defaults.
func DefaultConfig() Config {
	return Config{
		Host:        "0.0.0.0",
		Port:        23235,
		HostKeyPath: ".ssh/host_key",
	}
}

// Player represents one connected SSH session.
type Player struct {
	ID   uint64
	Name string

	mu      sync.Mutex
	program *tea.Program
	lobby   *Lobby
	role    game.PlayerID
}

// SetProgram attaches or clears the Bubbletea program for this player.
func (p *Player) SetProgram(prog *tea.Program) {
	p.mu.Lock()
	p.program = prog
	p.mu.Unlock()
}

// Send delivers a message to the player's TUI if still connected.
func (p *Player) Send(msg tea.Msg) {
	p.mu.Lock()
	prog := p.program
	p.mu.Unlock()

	if prog != nil {
		prog.Send(msg)
	}
}

func (p *Player) setLobby(l *Lobby, role game.PlayerID) {
	p.mu.Lock()
	p.lobby = l
	p.role = role
	p.mu.Unlock()
}

func (p *Player) getLobby() (*Lobby, game.PlayerID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lobby, p.role
}

func (p *Player) clearLobby() {
	p.mu.Lock()
	p.lobby = nil
	p.role = game.Empty
	p.mu.Unlock()
}

// Lobby manages a single 2-player Checkers (Damas 8x8) match.
type Lobby struct {
	Code    string
	Variant game.Variant
	Board   *game.Board
	Players [2]*Player // index 0 = Player1 (Rojas), index 1 = Player2 (Blancas)

	mu sync.Mutex
}

func newLobby(code string, variant game.Variant) *Lobby {
	return &Lobby{
		Code:    code,
		Variant: variant,
		Board:   game.NewBoard(variant),
	}
}

func (l *Lobby) playerForRole(role game.PlayerID) *Player {
	if role == game.Player1 {
		return l.Players[0]
	}
	if role == game.Player2 {
		return l.Players[1]
	}
	return nil
}

func (l *Lobby) handleMove(p *Player, from, to game.Coord) {
	l.mu.Lock()
	var role game.PlayerID
	switch p {
	case l.Players[0]:
		role = game.Player1
	case l.Players[1]:
		role = game.Player2
	default:
		l.mu.Unlock()
		return
	}

	mv, err := l.Board.MakeMove(role, from, to)
	if err != nil {
		l.mu.Unlock()
		p.Send(protocol.ErrorMsg{Text: err.Error()})
		return
	}

	snap1 := l.Board.Clone()
	snap2 := l.Board.Clone()
	p1, p2 := l.Players[0], l.Players[1]
	isOver := l.Board.IsOver()
	winner := l.Board.Winner
	isDraw := l.Board.IsDraw
	winnerName := ""
	reason := ""
	if winner != game.Empty {
		if wp := l.playerForRole(winner); wp != nil {
			winnerName = wp.Name
		}
		opp := winner.Opponent()
		if l.Board.PieceCount(opp) == 0 {
			reason = "todas las fichas capturadas"
		} else {
			reason = "rival sin movimientos legales"
		}
	} else if isDraw {
		reason = "tablas (40 jugadas sin captura ni avance de peón)"
	}
	l.mu.Unlock()

	if p1 != nil {
		p1.Send(protocol.BoardUpdateMsg{Board: snap1, Move: mv})
	}
	if p2 != nil {
		p2.Send(protocol.BoardUpdateMsg{Board: snap2, Move: mv})
	}

	if isOver {
		if p1 != nil {
			p1.Send(protocol.GameOverMsg{
				Winner:     winner,
				IsDraw:     isDraw,
				YourRole:   game.Player1,
				WinnerName: winnerName,
				Board:      snap1.Clone(),
				Reason:     reason,
				CanRematch: true,
			})
		}
		if p2 != nil {
			p2.Send(protocol.GameOverMsg{
				Winner:     winner,
				IsDraw:     isDraw,
				YourRole:   game.Player2,
				WinnerName: winnerName,
				Board:      snap2.Clone(),
				Reason:     reason,
				CanRematch: true,
			})
		}
	}
}

func (l *Lobby) handleHuff(p *Player, target game.Coord) {
	l.mu.Lock()
	var role game.PlayerID
	switch p {
	case l.Players[0]:
		role = game.Player1
	case l.Players[1]:
		role = game.Player2
	default:
		l.mu.Unlock()
		return
	}

	ev, err := l.Board.Huff(role, target)
	if err != nil {
		l.mu.Unlock()
		p.Send(protocol.ErrorMsg{Text: err.Error()})
		return
	}

	snap1 := l.Board.Clone()
	snap2 := l.Board.Clone()
	p1, p2 := l.Players[0], l.Players[1]
	isOver := l.Board.IsOver()
	winner := l.Board.Winner
	winnerName := p.Name
	l.mu.Unlock()

	if p1 != nil {
		p1.Send(protocol.HuffMsg{Board: snap1, Event: ev, ByName: p.Name})
	}
	if p2 != nil {
		p2.Send(protocol.HuffMsg{Board: snap2, Event: ev, ByName: p.Name})
	}

	if isOver {
		reason := "última ficha soplada"
		if p1 != nil {
			p1.Send(protocol.GameOverMsg{
				Winner:     winner,
				YourRole:   game.Player1,
				WinnerName: winnerName,
				Board:      snap1.Clone(),
				Reason:     reason,
				CanRematch: true,
			})
		}
		if p2 != nil {
			p2.Send(protocol.GameOverMsg{
				Winner:     winner,
				YourRole:   game.Player2,
				WinnerName: winnerName,
				Board:      snap2.Clone(),
				Reason:     reason,
				CanRematch: true,
			})
		}
	}
}

func (l *Lobby) handleEndChain(p *Player) {
	l.mu.Lock()
	var role game.PlayerID
	switch p {
	case l.Players[0]:
		role = game.Player1
	case l.Players[1]:
		role = game.Player2
	default:
		l.mu.Unlock()
		return
	}

	if err := l.Board.EndChain(role); err != nil {
		l.mu.Unlock()
		p.Send(protocol.ErrorMsg{Text: err.Error()})
		return
	}

	snap1 := l.Board.Clone()
	snap2 := l.Board.Clone()
	p1, p2 := l.Players[0], l.Players[1]
	isOver := l.Board.IsOver()
	winner := l.Board.Winner
	winnerName := p.Name
	l.mu.Unlock()

	if p1 != nil {
		p1.Send(protocol.ChainEndedMsg{Board: snap1, ByName: p.Name, ByRole: role})
	}
	if p2 != nil {
		p2.Send(protocol.ChainEndedMsg{Board: snap2, ByName: p.Name, ByRole: role})
	}

	if isOver {
		reason := "rival sin movimientos legales"
		if p1 != nil {
			p1.Send(protocol.GameOverMsg{
				Winner:     winner,
				YourRole:   game.Player1,
				WinnerName: winnerName,
				Board:      snap1.Clone(),
				Reason:     reason,
				CanRematch: true,
			})
		}
		if p2 != nil {
			p2.Send(protocol.GameOverMsg{
				Winner:     winner,
				YourRole:   game.Player2,
				WinnerName: winnerName,
				Board:      snap2.Clone(),
				Reason:     reason,
				CanRematch: true,
			})
		}
	}
}

func (l *Lobby) handleRematch() {
	l.mu.Lock()
	p1, p2 := l.Players[0], l.Players[1]
	if p1 == nil || p2 == nil {
		l.mu.Unlock()
		return
	}
	// Swap sides so the other player plays Rojas (goes first) on rematch.
	l.Players[0], l.Players[1] = p2, p1
	l.Players[0].setLobby(l, game.Player1)
	l.Players[1].setLobby(l, game.Player2)
	l.Board = game.NewBoard(l.Variant)

	newP1, newP2 := l.Players[0], l.Players[1]
	code := l.Code
	b1 := l.Board.Clone()
	b2 := l.Board.Clone()
	l.mu.Unlock()

	newP1.Send(protocol.GameStartMsg{
		Code:         code,
		YourRole:     game.Player1,
		OpponentName: newP2.Name,
		Board:        b1,
	})
	newP2.Send(protocol.GameStartMsg{
		Code:         code,
		YourRole:     game.Player2,
		OpponentName: newP1.Name,
		Board:        b2,
	})
}

func (l *Lobby) handleLeave(p *Player) {
	l.mu.Lock()
	var opponent *Player
	var oppRole game.PlayerID

	switch p {
	case l.Players[0]:
		l.Players[0] = nil
		opponent = l.Players[1]
		oppRole = game.Player2
	case l.Players[1]:
		l.Players[1] = nil
		opponent = l.Players[0]
		oppRole = game.Player1
	default:
		l.mu.Unlock()
		return
	}

	alreadyOver := l.Board.IsOver()
	if !alreadyOver && opponent != nil {
		l.Board.Winner = oppRole
	}
	snap := l.Board.Clone()
	l.mu.Unlock()

	if opponent != nil && !alreadyOver {
		opponent.Send(protocol.GameOverMsg{
			Winner:     oppRole,
			YourRole:   oppRole,
			WinnerName: opponent.Name,
			Board:      snap,
			Reason:     "tu rival abandonó la partida",
			CanRematch: false,
		})
	}
}

type queueEntry struct {
	player  *Player
	variant game.Variant
}

// Manager coordinates active lobbies, players, and quick-match queueing.
type Manager struct {
	mu      sync.Mutex
	nextID  atomic.Uint64
	lobbies map[string]*Lobby
	queue   []queueEntry
}

// NewManager creates a fresh lobby manager.
func NewManager() *Manager {
	return &Manager{
		lobbies: make(map[string]*Lobby),
	}
}

// NewPlayer registers a new unique player session.
func (m *Manager) NewPlayer(name string) *Player {
	id := m.nextID.Add(1)
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("jugador%d", id)
	}
	return &Player{
		ID:   id,
		Name: name,
	}
}

// CreateLobby creates a new room and assigns host as Player1.
func (m *Manager) CreateLobby(host *Player, variant game.Variant) string {
	m.LeaveLobby(host)

	m.mu.Lock()
	code := m.generateCode()
	l := newLobby(code, variant)
	l.Players[0] = host
	host.setLobby(l, game.Player1)
	m.lobbies[code] = l
	m.mu.Unlock()

	return code
}

// JoinLobby adds joiner as Player2 to an existing waiting lobby and starts the match.
func (m *Manager) JoinLobby(joiner *Player, code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	m.LeaveLobby(joiner)

	m.mu.Lock()
	l, ok := m.lobbies[code]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("sala %q no encontrada", code)
	}
	m.mu.Unlock()

	l.mu.Lock()
	if l.Players[0] == nil {
		l.mu.Unlock()
		return fmt.Errorf("la sala %q ya no está disponible", code)
	}
	if l.Players[1] != nil {
		l.mu.Unlock()
		return fmt.Errorf("la sala %q ya está llena", code)
	}
	if l.Players[0].ID == joiner.ID {
		l.mu.Unlock()
		return fmt.Errorf("ya estás en esta sala")
	}

	l.Players[1] = joiner
	joiner.setLobby(l, game.Player2)
	p1 := l.Players[0]
	b1 := l.Board.Clone()
	b2 := l.Board.Clone()
	l.mu.Unlock()

	p1.Send(protocol.GameStartMsg{
		Code:         code,
		YourRole:     game.Player1,
		OpponentName: joiner.Name,
		Board:        b1,
	})
	joiner.Send(protocol.GameStartMsg{
		Code:         code,
		YourRole:     game.Player2,
		OpponentName: p1.Name,
		Board:        b2,
	})
	return nil
}

// QuickMatch pairs the player with another waiting player or queues them.
func (m *Manager) QuickMatch(p *Player, variant game.Variant) (string, bool) {
	m.LeaveLobby(p)

	m.mu.Lock()
	var opponent *Player
	var matchedVariant game.Variant
	for i, entry := range m.queue {
		if entry.player.ID != p.ID {
			opponent = entry.player
			matchedVariant = entry.variant
			m.queue = append(m.queue[:i], m.queue[i+1:]...)
			break
		}
	}

	if opponent == nil {
		m.queue = append(m.queue, queueEntry{player: p, variant: variant})
		m.mu.Unlock()
		return "RÁPIDA", false
	}

	code := m.generateCode()
	l := newLobby(code, matchedVariant)
	l.Players[0] = opponent
	l.Players[1] = p
	opponent.setLobby(l, game.Player1)
	p.setLobby(l, game.Player2)
	m.lobbies[code] = l
	b1 := l.Board.Clone()
	b2 := l.Board.Clone()
	m.mu.Unlock()

	opponent.Send(protocol.GameStartMsg{
		Code:         code,
		YourRole:     game.Player1,
		OpponentName: p.Name,
		Board:        b1,
	})
	p.Send(protocol.GameStartMsg{
		Code:         code,
		YourRole:     game.Player2,
		OpponentName: opponent.Name,
		Board:        b2,
	})
	return code, true
}

// HandleAction routes an in-game action from a player.
func (m *Manager) HandleAction(p *Player, action protocol.PlayerAction) {
	switch a := action.(type) {
	case protocol.CreateGameAction:
		code := m.CreateLobby(p, a.Variant)
		p.Send(protocol.GameCreatedMsg{Code: code, Variant: a.Variant})

	case protocol.JoinGameAction:
		if err := m.JoinLobby(p, a.Code); err != nil {
			p.Send(protocol.ErrorMsg{Text: err.Error()})
		}

	case protocol.QuickMatchAction:
		code, matched := m.QuickMatch(p, a.Variant)
		if !matched {
			p.Send(protocol.GameCreatedMsg{Code: code, Variant: a.Variant})
		}

	case protocol.MovePieceAction:
		l, _ := p.getLobby()
		if l != nil {
			l.handleMove(p, a.From, a.To)
		}

	case protocol.HuffAction:
		l, _ := p.getLobby()
		if l != nil {
			l.handleHuff(p, a.Target)
		}

	case protocol.EndChainAction:
		l, _ := p.getLobby()
		if l != nil {
			l.handleEndChain(p)
		}

	case protocol.RematchAction:
		l, _ := p.getLobby()
		if l != nil {
			l.handleRematch()
		}

	case protocol.LeaveLobbyAction:
		m.LeaveLobby(p)
	}
}

// LeaveLobby removes a player from the quick-match queue and any active lobby.
func (m *Manager) LeaveLobby(p *Player) {
	m.mu.Lock()
	for i, qe := range m.queue {
		if qe.player.ID == p.ID {
			m.queue = append(m.queue[:i], m.queue[i+1:]...)
			break
		}
	}
	l, _ := p.getLobby()
	p.clearLobby()
	if l != nil {
		delete(m.lobbies, l.Code)
	}
	m.mu.Unlock()

	if l != nil {
		l.handleLeave(p)
	}
}

// Disconnect cleans up when a player's SSH session closes.
func (m *Manager) Disconnect(p *Player) {
	p.SetProgram(nil)
	m.LeaveLobby(p)
}

func (m *Manager) generateCode() string {
	for {
		buf := make([]byte, codeLength)
		for i := range buf {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeCharset))))
			if err != nil {
				buf[i] = codeCharset[0]
				continue
			}
			buf[i] = codeCharset[n.Int64()]
		}
		code := string(buf)
		if _, exists := m.lobbies[code]; !exists {
			return code
		}
	}
}
