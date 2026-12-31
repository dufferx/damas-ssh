package server

import (
	"crypto/rand"
	"fmt"
	"math/big"
	mrand "math/rand"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dufferx/damas-ssh/internal/ai"
	"github.com/dufferx/damas-ssh/internal/game"
	"github.com/dufferx/damas-ssh/internal/protocol"
)

const (
	codeCharset     = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	codeLength      = 4
	defaultCPUDelay = 550 * time.Millisecond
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

// Player represents one connected player session (SSH or local solo).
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

// Lobby manages a single 2-player (human vs human or human vs CPU) Checkers match.
type Lobby struct {
	Code    string
	Variant game.Variant
	Board   *game.Board
	Players [2]*Player // index 0 = Player1 (Rojas), index 1 = Player2 (Blancas)

	// Single-player CPU settings.
	IsCPU    bool
	CPURole  game.PlayerID
	CPUDiff  ai.Difficulty
	CPUName  string
	cpuDelay time.Duration
	cpuGen   uint64
	rng      *mrand.Rand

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

func (l *Lobby) nameForRole(role game.PlayerID) string {
	if l.IsCPU && role == l.CPURole {
		return l.CPUName
	}
	if p := l.playerForRole(role); p != nil {
		return p.Name
	}
	return role.ColorName()
}

func (l *Lobby) finishReasonLocked() string {
	if l.Board.Winner != game.Empty {
		opp := l.Board.Winner.Opponent()
		if l.Board.PieceCount(opp) == 0 {
			return "todas las fichas capturadas"
		}
		return "rival sin movimientos legales"
	}
	if l.Board.IsDraw {
		return "tablas (40 jugadas sin captura ni avance de peón)"
	}
	return ""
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
	if winner != game.Empty {
		winnerName = l.nameForRole(winner)
	}
	reason := l.finishReasonLocked()

	shouldScheduleCPU := l.IsCPU && !isOver && l.Board.Turn == l.CPURole
	var gen uint64
	if shouldScheduleCPU {
		l.cpuGen++
		gen = l.cpuGen
	}
	l.mu.Unlock()

	if p1 != nil {
		p1.Send(protocol.BoardUpdateMsg{Board: snap1, Move: mv})
	}
	if p2 != nil {
		p2.Send(protocol.BoardUpdateMsg{Board: snap2, Move: mv})
	}

	if isOver {
		l.sendGameOver(p1, p2, winner, isDraw, winnerName, reason, snap1, snap2, true)
		return
	}

	if shouldScheduleCPU {
		go l.runCPUTurn(gen)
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
		l.sendGameOver(p1, p2, winner, false, winnerName, "última ficha soplada", snap1, snap2, true)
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

	shouldScheduleCPU := l.IsCPU && !isOver && l.Board.Turn == l.CPURole
	var gen uint64
	if shouldScheduleCPU {
		l.cpuGen++
		gen = l.cpuGen
	}
	l.mu.Unlock()

	if p1 != nil {
		p1.Send(protocol.ChainEndedMsg{Board: snap1, ByName: p.Name, ByRole: role})
	}
	if p2 != nil {
		p2.Send(protocol.ChainEndedMsg{Board: snap2, ByName: p.Name, ByRole: role})
	}

	if isOver {
		l.sendGameOver(p1, p2, winner, false, winnerName, "rival sin movimientos legales", snap1, snap2, true)
		return
	}

	if shouldScheduleCPU {
		go l.runCPUTurn(gen)
	}
}

func (l *Lobby) runCPUTurn(gen uint64) {
	l.mu.Lock()
	delay := l.cpuDelay
	l.mu.Unlock()

	if delay > 0 {
		time.Sleep(delay)
	}

	// Step 1: Check whether CPU catches a missed capture and huffs the human.
	l.mu.Lock()
	if l.cpuGen != gen || l.Board.IsOver() || l.Board.Turn != l.CPURole {
		l.mu.Unlock()
		return
	}
	human := l.playerForRole(l.CPURole.Opponent())
	if human == nil {
		l.mu.Unlock()
		return
	}

	if target, ok := ai.ChooseHuff(l.Board, l.CPURole, l.CPUDiff, l.rng); ok {
		ev, err := l.Board.Huff(l.CPURole, target)
		if err == nil {
			snap := l.Board.Clone()
			isOver := l.Board.IsOver()
			winner := l.Board.Winner
			cpuName := l.CPUName
			humanRole := l.CPURole.Opponent()
			l.mu.Unlock()

			human.Send(protocol.HuffMsg{Board: snap, Event: ev, ByName: cpuName})
			if isOver {
				human.Send(protocol.GameOverMsg{
					Winner:     winner,
					YourRole:   humanRole,
					WinnerName: cpuName,
					Board:      snap.Clone(),
					Reason:     "última ficha soplada",
					CanRematch: true,
				})
				return
			}
			// Give the player a brief moment to see the huff flash before CPU moves.
			if delay > 0 {
				time.Sleep(delay + 150*time.Millisecond)
			}
		} else {
			l.mu.Unlock()
		}
	} else {
		l.mu.Unlock()
	}

	// Step 2: Execute CPU move (or step-by-step multi-jump chain).
	for {
		l.mu.Lock()
		if l.cpuGen != gen || l.Board.IsOver() || l.Board.Turn != l.CPURole {
			l.mu.Unlock()
			return
		}
		human := l.playerForRole(l.CPURole.Opponent())
		if human == nil {
			l.mu.Unlock()
			return
		}

		step, ok := ai.ChooseMove(l.Board, l.CPURole, l.CPUDiff, l.rng)
		if !ok {
			l.mu.Unlock()
			return
		}

		mv, err := l.Board.MakeMove(l.CPURole, step.From, step.To)
		if err != nil {
			l.mu.Unlock()
			return
		}

		snap := l.Board.Clone()
		isOver := l.Board.IsOver()
		winner := l.Board.Winner
		isDraw := l.Board.IsDraw
		winnerName := ""
		if winner != game.Empty {
			winnerName = l.nameForRole(winner)
		}
		reason := l.finishReasonLocked()
		humanRole := l.CPURole.Opponent()
		chainGoing := mv.ChainGoing
		l.mu.Unlock()

		human.Send(protocol.BoardUpdateMsg{Board: snap, Move: mv})

		if isOver {
			human.Send(protocol.GameOverMsg{
				Winner:     winner,
				IsDraw:     isDraw,
				YourRole:   humanRole,
				WinnerName: winnerName,
				Board:      snap.Clone(),
				Reason:     reason,
				CanRematch: true,
			})
			return
		}

		if !chainGoing {
			return
		}
		if delay > 0 {
			time.Sleep(delay)
		}
	}
}

func (l *Lobby) sendGameOver(
	p1, p2 *Player,
	winner game.PlayerID,
	isDraw bool,
	winnerName, reason string,
	snap1, snap2 *game.Board,
	canRematch bool,
) {
	if p1 != nil {
		p1.Send(protocol.GameOverMsg{
			Winner:     winner,
			IsDraw:     isDraw,
			YourRole:   game.Player1,
			WinnerName: winnerName,
			Board:      snap1.Clone(),
			Reason:     reason,
			CanRematch: canRematch,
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
			CanRematch: canRematch,
		})
	}
}

func (l *Lobby) handleRematch() {
	l.mu.Lock()
	if l.IsCPU {
		human := l.playerForRole(l.CPURole.Opponent())
		if human == nil {
			l.mu.Unlock()
			return
		}
		// Swap human and CPU sides so CPU opens as Rojas on even games!
		newHumanRole := l.CPURole
		newCPURole := newHumanRole.Opponent()
		l.Players[0], l.Players[1] = nil, nil
		if newHumanRole == game.Player1 {
			l.Players[0] = human
		} else {
			l.Players[1] = human
		}
		l.CPURole = newCPURole
		human.setLobby(l, newHumanRole)
		l.Board = game.NewBoard(l.Variant)
		l.cpuGen++
		gen := l.cpuGen
		snap := l.Board.Clone()
		cpuName := l.CPUName
		code := l.Code
		cpuStarts := l.Board.Turn == l.CPURole
		l.mu.Unlock()

		human.Send(protocol.GameStartMsg{
			Code:         code,
			YourRole:     newHumanRole,
			OpponentName: cpuName,
			Board:        snap,
		})
		if cpuStarts {
			go l.runCPUTurn(gen)
		}
		return
	}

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
	l.cpuGen++ // Cancel any pending CPU goroutine.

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
	CPUDelay time.Duration

	mu      sync.Mutex
	nextID  atomic.Uint64
	lobbies map[string]*Lobby
	queue   []queueEntry
}

// NewManager creates a fresh lobby manager.
func NewManager() *Manager {
	return &Manager{
		CPUDelay: defaultCPUDelay,
		lobbies:  make(map[string]*Lobby),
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

// CreateLobby creates a new 2-player room and assigns host as Player1.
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

// CreateCPULobby starts an immediate 1-player match against the AI.
func (m *Manager) CreateCPULobby(human *Player, variant game.Variant, diff ai.Difficulty) {
	m.LeaveLobby(human)

	m.mu.Lock()
	delay := m.CPUDelay
	l := newLobby("CPU", variant)
	l.IsCPU = true
	l.CPURole = game.Player2
	l.CPUDiff = diff
	l.CPUName = fmt.Sprintf("CPU %s", diff.String())
	l.cpuDelay = delay
	l.rng = mrand.New(mrand.NewSource(time.Now().UnixNano()))
	l.Players[0] = human
	human.setLobby(l, game.Player1)
	snap := l.Board.Clone()
	cpuName := l.CPUName
	m.mu.Unlock()

	human.Send(protocol.GameStartMsg{
		Code:         "CPU",
		YourRole:     game.Player1,
		OpponentName: cpuName,
		Board:        snap,
	})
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

	case protocol.StartCPUGameAction:
		m.CreateCPULobby(p, a.Variant, a.Difficulty)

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
	if l != nil && !l.IsCPU {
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
