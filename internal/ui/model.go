package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/dufferx/damas-ssh/internal/ai"
	"github.com/dufferx/damas-ssh/internal/game"
	"github.com/dufferx/damas-ssh/internal/protocol"
)

type phase int

const (
	phaseMenu phase = iota
	phaseWaiting
	phasePlaying
	phaseGameOver
)

type dotTickMsg struct{}

type flashTickMsg struct {
	seq int
}

const (
	flashTotalFrames = 6 // 3 golden pulses (~1.08s)
	flashInterval    = 180 * time.Millisecond
	sidePanelMinW    = 78
)

type historyEntry struct {
	turnNum int
	player  game.PlayerID
	text    string
	isHuff  bool
}

const logoArt = `
 ____    _    __  __    _    ____    ___       ___
|  _ \  / \  |  \/  |  / \  / ___|  ( _ )__  _( _ )
| | | |/ _ \ | |\/| | / _ \ \___ \  / _ \\ \/ / _ \
| |_| / ___ \| |  | |/ ___ \ ___) || (_) |>  < (_) |
|____/_/   \_\_|  |_/_/   \_\____/  \___//_/\_\___/
`

// Model is the root Bubbletea model for one SSH player session.
type Model struct {
	phase      phase
	playerName string
	dispatch   func(protocol.PlayerAction)
	keys       KeyMap

	width  int
	height int

	// Menu state
	soloMode   bool
	menuCursor int
	variant    game.Variant
	difficulty ai.Difficulty
	inputMode  bool
	codeInput  textinput.Model
	errText    string

	// Waiting state
	roomCode string
	dots     int

	// Playing state
	board        *game.Board
	yourRole     game.PlayerID
	opponentName string
	cursor       game.Coord
	selected     *game.Coord
	validMoves   map[game.Coord]game.StepOption
	statusText   string
	pendingBell  bool
	history      []historyEntry
	flashSeq     int
	flashFrames  int

	// Game over state
	winner      game.PlayerID
	isDraw      bool
	winnerName  string
	overReason  string
	canRematch  bool
	overChoices []string
	overCursor  int
}

// NewModel creates the initial TUI model in the main menu.
func NewModel(playerName string, dispatch func(protocol.PlayerAction)) Model {
	ti := textinput.New()
	ti.Placeholder = "ABCD"
	ti.CharLimit = 4
	ti.Width = 6
	ti.Prompt = "> "

	return Model{
		phase:      phaseMenu,
		playerName: playerName,
		dispatch:   dispatch,
		keys:       DefaultKeyMap(),
		variant:    game.VariantSpanish,
		difficulty: ai.DifficultyMedium,
		codeInput:  ti,
		cursor:     game.Coord{Row: 5, Col: 2},
	}
}

// ConfigureSolo configures the model for offline single-player mode (--solo).
func (m *Model) ConfigureSolo(diff ai.Difficulty, variant game.Variant) {
	m.soloMode = true
	m.difficulty = diff
	m.variant = variant
}

func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.pendingBell = false

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case dotTickMsg:
		if m.phase == phaseWaiting {
			m.dots = (m.dots + 1) % 4
			return m, tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg {
				return dotTickMsg{}
			})
		}
		return m, nil

	case flashTickMsg:
		if msg.seq == m.flashSeq && m.flashFrames > 0 {
			m.flashFrames--
			if m.flashFrames > 0 {
				seq := m.flashSeq
				return m, tea.Tick(flashInterval, func(time.Time) tea.Msg {
					return flashTickMsg{seq: seq}
				})
			}
		}
		return m, nil

	case protocol.GameCreatedMsg:
		m.phase = phaseWaiting
		m.roomCode = msg.Code
		m.variant = msg.Variant
		m.dots = 0
		m.errText = ""
		m.inputMode = false
		return m, tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg {
			return dotTickMsg{}
		})

	case protocol.GameStartMsg:
		m.phase = phasePlaying
		m.roomCode = msg.Code
		m.yourRole = msg.YourRole
		m.opponentName = msg.OpponentName
		m.board = msg.Board
		m.variant = msg.Board.Variant
		m.selected = nil
		m.validMoves = nil
		m.errText = ""
		m.inputMode = false
		m.statusText = ""
		m.history = nil
		m.flashFrames = 0
		if msg.YourRole == game.Player1 {
			m.cursor = game.Coord{Row: 5, Col: 2} // C3 (Rojas front row)
			m.pendingBell = true
		} else {
			m.cursor = game.Coord{Row: 2, Col: 5} // F6 (Blancas front row)
		}
		return m, nil

	case protocol.BoardUpdateMsg:
		m.board = msg.Board
		m.errText = ""

		extra := ""
		if msg.Move.Promoted {
			extra = " ★ ¡CORONÓ DAMA!"
		} else if msg.Move.ChainGoing {
			extra = " (salto múltiple...)"
		}
		if msg.Move.Captured != nil {
			m.statusText = fmt.Sprintf("%s capturó en %s (%s → %s)%s",
				msg.Move.Player.ColorName(),
				game.FormatCoord(*msg.Move.Captured),
				game.FormatCoord(msg.Move.From),
				game.FormatCoord(msg.Move.To),
				extra,
			)
		} else {
			m.statusText = fmt.Sprintf("%s movió %s → %s%s",
				msg.Move.Player.ColorName(),
				game.FormatCoord(msg.Move.From),
				game.FormatCoord(msg.Move.To),
				extra,
			)
		}

		m.recordTurnHistory()

		// If we can continue a multi-jump chain, auto-select the jumping piece
		// (player can keep jumping or press 'x' / 'esc' to stop early and risk being huffed).
		if m.board.ChainPiece != nil && m.board.Turn == m.yourRole {
			cp := *m.board.ChainPiece
			m.selected = &cp
			m.validMoves = m.board.ValidMoves(cp)
			m.cursor = cp
		} else {
			m.selected = nil
			m.validMoves = nil
			if m.board.Turn == m.yourRole && !m.board.IsOver() {
				m.pendingBell = true
			}
		}

		// Flash the board trail when the opponent moves so our eyes catch it immediately.
		if msg.Move.Player != m.yourRole {
			return m, m.startFlash()
		}
		return m, nil

	case protocol.HuffMsg:
		m.board = msg.Board
		m.selected = nil
		m.validMoves = nil
		m.errText = ""
		m.pendingBell = true
		if msg.Event.ByPlayer == m.yourRole {
			m.statusText = fmt.Sprintf("¡SOPLADA! Eliminaste la ficha en %s — sigue tu turno",
				game.FormatCoord(msg.Event.Target))
		} else {
			m.statusText = fmt.Sprintf("¡SOPLADA! %s te sopló la ficha en %s por no comer",
				msg.ByName, game.FormatCoord(msg.Event.Target))
		}
		m.history = append(m.history, historyEntry{
			player: msg.Event.ByPlayer,
			text:   fmt.Sprintf("sopló %s", game.FormatCoord(msg.Event.Target)),
			isHuff: true,
		})
		return m, m.startFlash()

	case protocol.ChainEndedMsg:
		m.board = msg.Board
		m.selected = nil
		m.validMoves = nil
		m.errText = ""
		m.statusText = fmt.Sprintf("%s terminó su turno", msg.ByRole.ColorName())
		if m.board.Turn == m.yourRole && !m.board.IsOver() {
			m.pendingBell = true
		}
		return m, nil

	case protocol.GameOverMsg:
		m.phase = phaseGameOver
		m.winner = msg.Winner
		m.isDraw = msg.IsDraw
		m.yourRole = msg.YourRole
		m.winnerName = msg.WinnerName
		m.board = msg.Board
		m.overReason = msg.Reason
		m.canRematch = msg.CanRematch
		m.selected = nil
		m.validMoves = nil
		m.overCursor = 0
		m.pendingBell = true
		if msg.CanRematch {
			m.overChoices = []string{"Revancha (cambiar colores)", "Menú principal", "Salir"}
		} else {
			m.overChoices = []string{"Menú principal", "Salir"}
		}
		return m, nil

	case protocol.ErrorMsg:
		m.errText = msg.Text
		return m, nil

	case tea.KeyMsg:
		switch m.phase {
		case phaseMenu:
			return m.updateMenu(msg)
		case phaseWaiting:
			return m.updateWaiting(msg)
		case phasePlaying:
			return m.updatePlaying(msg)
		case phaseGameOver:
			return m.updateGameOver(msg)
		}
	}

	return m, nil
}

type menuEntry struct {
	id    string
	label string
}

func (m Model) menuEntries() []menuEntry {
	if m.soloMode {
		return []menuEntry{
			{id: "cpu", label: "Jugar contra CPU"},
			{id: "difficulty", label: fmt.Sprintf("Dificultad CPU: %s", m.difficulty.String())},
			{id: "variant", label: fmt.Sprintf("Reglas: %s", m.variant.String())},
			{id: "quit", label: "Salir"},
		}
	}
	return []menuEntry{
		{id: "create", label: "Crear partida"},
		{id: "join", label: "Unirse con código"},
		{id: "quick", label: "Partida rápida"},
		{id: "cpu", label: "Jugar contra CPU"},
		{id: "difficulty", label: fmt.Sprintf("Dificultad CPU: %s", m.difficulty.String())},
		{id: "variant", label: fmt.Sprintf("Reglas: %s", m.variant.String())},
		{id: "quit", label: "Salir"},
	}
}

func (m Model) updateMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.inputMode {
		switch {
		case key.Matches(msg, m.keys.Back):
			m.inputMode = false
			m.codeInput.Blur()
			m.codeInput.SetValue("")
			m.errText = ""
			return m, nil
		case key.Matches(msg, m.keys.Select):
			code := strings.ToUpper(strings.TrimSpace(m.codeInput.Value()))
			if len(code) != 4 {
				m.errText = "El código debe tener 4 caracteres"
				return m, nil
			}
			m.errText = ""
			m.sendAction(protocol.JoinGameAction{Code: code})
			return m, nil
		case msg.String() == "ctrl+c":
			return m, tea.Quit
		}
		var cmd tea.Cmd
		m.codeInput, cmd = m.codeInput.Update(msg)
		return m, cmd
	}

	entries := m.menuEntries()
	if m.menuCursor >= len(entries) {
		m.menuCursor = len(entries) - 1
	}
	currentID := entries[m.menuCursor].id

	switch {
	case key.Matches(msg, m.keys.Up):
		if m.menuCursor > 0 {
			m.menuCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.menuCursor < len(entries)-1 {
			m.menuCursor++
		}
	case key.Matches(msg, m.keys.Left):
		if currentID == "variant" {
			m.toggleVariant()
		} else if currentID == "difficulty" {
			m.difficulty = m.difficulty.Prev()
		}
	case key.Matches(msg, m.keys.Right):
		if currentID == "variant" {
			m.toggleVariant()
		} else if currentID == "difficulty" {
			m.difficulty = m.difficulty.Next()
		}
	case key.Matches(msg, m.keys.Select):
		m.errText = ""
		switch currentID {
		case "create":
			m.sendAction(protocol.CreateGameAction{Variant: m.variant})
		case "join":
			m.inputMode = true
			m.codeInput.SetValue("")
			m.codeInput.Focus()
			return m, textinput.Blink
		case "quick":
			m.sendAction(protocol.QuickMatchAction{Variant: m.variant})
		case "cpu":
			m.sendAction(protocol.StartCPUGameAction{Variant: m.variant, Difficulty: m.difficulty})
		case "difficulty":
			m.difficulty = m.difficulty.Next()
		case "variant":
			m.toggleVariant()
		case "quit":
			return m, tea.Quit
		}
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) toggleVariant() {
	if m.variant == game.VariantSpanish {
		m.variant = game.VariantEnglish
	} else {
		m.variant = game.VariantSpanish
	}
}

func (m Model) updateWaiting(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Back):
		m.sendAction(protocol.LeaveLobbyAction{})
		m.phase = phaseMenu
		m.errText = ""
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) updatePlaying(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Flip cursor directions when viewing board rotated 180° (Player 2 / Blancas)
	// so arrows/WASD always match visual screen directions.
	flipped := m.yourRole == game.Player2
	dirFor := func(d string) string {
		if !flipped {
			return d
		}
		switch d {
		case "up":
			return "down"
		case "down":
			return "up"
		case "left":
			return "right"
		case "right":
			return "left"
		}
		return d
	}

	switch {
	case key.Matches(msg, m.keys.Up):
		m.cursor = game.MoveCursor(m.cursor, dirFor("up"))
	case key.Matches(msg, m.keys.Down):
		m.cursor = game.MoveCursor(m.cursor, dirFor("down"))
	case key.Matches(msg, m.keys.Left):
		m.cursor = game.MoveCursor(m.cursor, dirFor("left"))
	case key.Matches(msg, m.keys.Right):
		m.cursor = game.MoveCursor(m.cursor, dirFor("right"))
	case key.Matches(msg, m.keys.Cycle):
		m.cycleCursor()
	case key.Matches(msg, m.keys.Select):
		m.handleSelect()
	case key.Matches(msg, m.keys.Huff):
		m.handleHuff()
	case key.Matches(msg, m.keys.EndChain):
		if m.board != nil && m.board.ChainPiece != nil && m.board.Turn == m.yourRole {
			m.selected = nil
			m.validMoves = nil
			m.sendAction(protocol.EndChainAction{})
		}
	case key.Matches(msg, m.keys.Back):
		if m.board != nil && m.board.ChainPiece != nil && m.board.Turn == m.yourRole {
			m.selected = nil
			m.validMoves = nil
			m.sendAction(protocol.EndChainAction{})
		} else if m.selected != nil {
			m.selected = nil
			m.validMoves = nil
			m.errText = ""
		} else {
			m.sendAction(protocol.LeaveLobbyAction{})
			m.phase = phaseMenu
			m.errText = ""
		}
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) cycleCursor() {
	if m.board == nil {
		return
	}
	// If a piece is selected, cycle through its valid destination squares.
	if m.selected != nil && len(m.validMoves) > 0 {
		targets := make([]game.Coord, 0, len(m.validMoves))
		for dst := range m.validMoves {
			targets = append(targets, dst)
		}
		sort.Slice(targets, func(i, j int) bool {
			if targets[i].Row != targets[j].Row {
				return targets[i].Row < targets[j].Row
			}
			return targets[i].Col < targets[j].Col
		})
		for i, c := range targets {
			if c == m.cursor {
				m.cursor = targets[(i+1)%len(targets)]
				return
			}
		}
		m.cursor = targets[0]
		return
	}

	// Otherwise, cycle through movable pieces (auto-filtered to mandatory captures if any).
	pieces := m.board.MovablePieces(m.yourRole)
	if len(pieces) == 0 {
		return
	}
	for i, c := range pieces {
		if c == m.cursor {
			m.cursor = pieces[(i+1)%len(pieces)]
			return
		}
	}
	m.cursor = pieces[0]
}

func (m *Model) handleSelect() {
	if m.board == nil || m.board.IsOver() {
		return
	}
	if m.board.Turn != m.yourRole {
		m.errText = "Espera tu turno"
		return
	}

	m.errText = ""

	// If a piece is already selected:
	if m.selected != nil {
		if *m.selected == m.cursor {
			if m.board.ChainPiece != nil {
				m.errText = "Elige otro salto ◆ o pulsa x/Esc para terminar turno"
				return
			}
			m.selected = nil
			m.validMoves = nil
			return
		}
		if _, ok := m.validMoves[m.cursor]; ok {
			from := *m.selected
			to := m.cursor
			m.selected = nil
			m.validMoves = nil
			m.sendAction(protocol.MovePieceAction{From: from, To: to})
			return
		}
		// Allow switching to another of our pieces unless mid-chain.
		if m.board.ChainPiece == nil && m.board.Cells[m.cursor.Row][m.cursor.Col].Owner == m.yourRole {
			m.trySelectAt(m.cursor)
			return
		}
		m.errText = "Casilla inválida — elige una casilla verde (◎/◆) o Esc para cancelar"
		return
	}

	// No piece selected yet.
	if m.board.Cells[m.cursor.Row][m.cursor.Col].Owner == m.yourRole {
		m.trySelectAt(m.cursor)
		return
	}

	m.errText = fmt.Sprintf("Selecciona una ficha %s con Enter (o pulsa f sobre una rival para soplar)", m.yourRole.ColorName())
}

func (m *Model) handleHuff() {
	if m.board == nil || m.board.IsOver() {
		return
	}
	if m.board.Turn != m.yourRole {
		m.errText = "Solo puedes soplar cuando es tu turno"
		return
	}
	if m.board.ChainPiece != nil {
		m.errText = "No puedes soplar en medio de un salto"
		return
	}
	m.errText = ""
	m.sendAction(protocol.HuffAction{Target: m.cursor})
}

func (m *Model) trySelectAt(c game.Coord) {
	moves := m.board.ValidMoves(c)
	if len(moves) == 0 {
		m.errText = "Esa ficha no tiene movimientos legales"
		return
	}
	cp := c
	m.selected = &cp
	m.validMoves = moves
}

func (m Model) updateGameOver(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.overCursor > 0 {
			m.overCursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.overCursor < len(m.overChoices)-1 {
			m.overCursor++
		}
	case key.Matches(msg, m.keys.Select):
		choice := m.overChoices[m.overCursor]
		switch choice {
		case "Revancha (cambiar colores)":
			m.sendAction(protocol.RematchAction{})
		case "Menú principal":
			m.sendAction(protocol.LeaveLobbyAction{})
			m.phase = phaseMenu
			m.errText = ""
		case "Salir":
			return m, tea.Quit
		}
	case key.Matches(msg, m.keys.Back):
		m.sendAction(protocol.LeaveLobbyAction{})
		m.phase = phaseMenu
		m.errText = ""
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) sendAction(a protocol.PlayerAction) {
	if m.dispatch != nil {
		m.dispatch(a)
	}
}

func (m Model) View() string {
	var content string
	switch m.phase {
	case phaseMenu:
		content = m.viewMenu()
	case phaseWaiting:
		content = m.viewWaiting()
	case phasePlaying:
		content = m.viewPlaying()
	case phaseGameOver:
		content = m.viewGameOver()
	}

	if m.width > 0 && m.height > 0 {
		content = lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
	}
	if m.pendingBell {
		content = "\a" + content
	}
	return content
}

func (m Model) viewMenu() string {
	var b strings.Builder

	if m.width == 0 || m.width >= 60 {
		b.WriteString(titleStyle.Render(logoArt))
	} else {
		b.WriteString(titleStyle.Render("♛ DAMAS 8×8 SSH ♛"))
	}
	b.WriteString("\n\n")
	if m.soloMode {
		b.WriteString(subtitleStyle.Render(fmt.Sprintf("Hola, %s — Modo 1 jugador vs CPU", m.playerName)))
	} else {
		b.WriteString(subtitleStyle.Render(fmt.Sprintf("Hola, %s — Damas clásicas 8×8 (2 jugadores o vs CPU)", m.playerName)))
	}
	b.WriteString("\n\n")

	if m.inputMode {
		b.WriteString(normalStyle.Render("Ingresa el código de 4 caracteres de la sala:"))
		b.WriteString("\n\n")
		b.WriteString("  " + m.codeInput.View())
		b.WriteString("\n\n")
		if m.errText != "" {
			b.WriteString(errorStyle.Render("  " + m.errText))
			b.WriteString("\n\n")
		}
		b.WriteString(helpStyle.Render("  enter unirse   esc volver"))
		return b.String()
	}

	for i, e := range m.menuEntries() {
		if i == m.menuCursor {
			b.WriteString("  " + selectedStyle.Render("> "+e.label) + "\n")
		} else {
			b.WriteString("    " + normalStyle.Render(e.label) + "\n")
		}
	}

	if m.errText != "" {
		b.WriteString("\n" + errorStyle.Render("  "+m.errText) + "\n")
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("  ↑/↓ navegar   ←/→ opciones   enter elegir   q salir"))
	return b.String()
}

func (m Model) viewWaiting() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Esperando al segundo jugador"))
	b.WriteString("\n")
	b.WriteString(subtitleStyle.Render(m.variant.String()))
	b.WriteString("\n\n")

	if m.roomCode == "RÁPIDA" {
		b.WriteString(subtitleStyle.Render("Buscando a alguien en Partida rápida..."))
	} else {
		b.WriteString(subtitleStyle.Render("Comparte este código con tu amigo:"))
		b.WriteString("\n\n")
		b.WriteString("  " + codeBoxStyle.Render(m.roomCode))
	}

	b.WriteString("\n\n")
	dots := strings.Repeat(".", m.dots+1) + strings.Repeat(" ", 3-m.dots)
	b.WriteString(selectedStyle.Render("  Esperando rival" + dots))
	b.WriteString("\n\n")
	b.WriteString(helpStyle.Render("  esc cancelar   q salir"))
	return b.String()
}

func (m Model) viewPlaying() string {
	if m.board == nil {
		return ""
	}
	var b strings.Builder

	p1Left := m.board.PieceCount(game.Player1)
	p2Left := m.board.PieceCount(game.Player2)

	youTag := redStyle.Render("● Rojas (tú)")
	oppTag := whiteStyle.Render(fmt.Sprintf("● Blancas (%s)", m.opponentName))
	if m.yourRole == game.Player2 {
		youTag = whiteStyle.Render("● Blancas (tú)")
		oppTag = redStyle.Render(fmt.Sprintf("● Rojas (%s)", m.opponentName))
	}

	var turnBanner string
	if m.board.Turn == m.yourRole {
		if m.board.ChainPiece != nil {
			turnBanner = selectedStyle.Render("★ PUEDES SEGUIR SALTANDO (x terminar)")
		} else {
			turnBanner = turnStyle.Render("★ TU TURNO")
		}
	} else {
		turnBanner = waitTurnStyle.Render(fmt.Sprintf("Turno de %s...", m.opponentName))
	}

	b.WriteString(fmt.Sprintf("%s  │  %s %d  ·  %s %d\n",
		turnBanner,
		redStyle.Render("Rojas"), p1Left,
		whiteStyle.Render("Blancas"), p2Left,
	))
	shortVariant := "Españolas"
	if m.board.Variant == game.VariantEnglish {
		shortVariant = "Inglesas"
	}
	if m.roomCode == "CPU" {
		b.WriteString(fmt.Sprintf("%s  vs  %s  │  %s\n",
			youTag, oppTag, shortVariant,
		))
	} else {
		b.WriteString(fmt.Sprintf("%s  vs  %s  │  Sala %s (%s)\n",
			youTag, oppTag, m.roomCode, shortVariant,
		))
	}

	compact := m.height > 0 && m.height < 26
	flashOn := m.flashFrames > 0 && m.flashFrames%2 == 0
	boardStr := RenderBoard(m.board, m.cursor, m.selected, m.validMoves, m.yourRole, true, compact, flashOn)

	if m.width == 0 || m.width >= sidePanelMinW {
		maxHist := 10
		if compact {
			maxHist = 6
		}
		histPanel := m.renderHistoryPanel(maxHist)
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, boardStr, "  ", histPanel))
	} else {
		b.WriteString(boardStr)
	}
	b.WriteString("\n")

	// Status / feedback line.
	if m.errText != "" {
		b.WriteString(errorStyle.Render("  " + m.errText))
	} else if m.selected != nil {
		destWord := "destinos"
		if len(m.validMoves) == 1 {
			destWord = "destino"
		}
		b.WriteString(selectedStyle.Render(fmt.Sprintf("  Ficha %s seleccionada (%d %s) — mueve a ◎/◆ y pulsa Enter, o Tab",
			game.FormatCoord(*m.selected), len(m.validMoves), destWord)))
	} else if m.statusText != "" {
		b.WriteString(subtitleStyle.Render("  " + m.statusText))
	} else if m.board.Turn == m.yourRole {
		b.WriteString(subtitleStyle.Render("  Elige una ficha con Enter (o pulsa Tab para saltar entre tus fichas)"))
	} else {
		b.WriteString(subtitleStyle.Render("  Esperando el movimiento de tu rival..."))
	}
	b.WriteString("\n")

	legend := fmt.Sprintf("  %s Peón  %s Dama  %s Paso  %s Captura  %s Origen  %s Comida  │ %s",
		redStyle.Render("●"),
		whiteStyle.Render("♛"),
		stepStyle.Render("◎"),
		captureStyle.Render("◆"),
		originStyle.Render("○"),
		capMarkerStyle.Render("✕"),
		game.FormatCoord(m.cursor),
	)
	b.WriteString(legend + "\n")
	b.WriteString(helpStyle.Render("  ↑↓←→/wasd mover  tab ciclar  enter elegir  f soplar  esc cancelar  q salir"))

	return b.String()
}

func (m *Model) startFlash() tea.Cmd {
	m.flashSeq++
	m.flashFrames = flashTotalFrames
	seq := m.flashSeq
	return tea.Tick(flashInterval, func(time.Time) tea.Msg {
		return flashTickMsg{seq: seq}
	})
}

func (m *Model) recordTurnHistory() {
	if m.board == nil || m.board.LastTurn == nil {
		return
	}
	tr := m.board.LastTurn
	entry := historyEntry{
		turnNum: tr.TurnNum,
		player:  tr.Player,
		text:    formatTurnTrace(tr),
	}
	// If this is a continuation hop of the same turn, update the latest entry in-place.
	if len(m.history) > 0 {
		last := &m.history[len(m.history)-1]
		if !last.isHuff && last.turnNum == tr.TurnNum && last.player == tr.Player {
			*last = entry
			return
		}
	}
	m.history = append(m.history, entry)
}

func formatTurnTrace(tr *game.TurnTrace) string {
	if len(tr.Path) < 2 {
		return ""
	}
	var text string
	if len(tr.Path) <= 3 {
		parts := make([]string, len(tr.Path))
		for i, c := range tr.Path {
			parts[i] = game.FormatCoord(c)
		}
		text = strings.Join(parts, "→")
	} else {
		// Compact format for 3+ jumps so it always fits inside the side panel.
		text = fmt.Sprintf("%s→…→%s", game.FormatCoord(tr.Path[0]), game.FormatCoord(tr.Path[len(tr.Path)-1]))
	}
	if len(tr.Captured) > 0 {
		text += fmt.Sprintf(" ×%d", len(tr.Captured))
	}
	if tr.Promoted {
		text += " ♛"
	}
	return text
}

func (m Model) renderHistoryPanel(maxRows int) string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Últimas jugadas"))
	b.WriteString("\n")
	b.WriteString(helpStyle.Render(strings.Repeat("─", 22)))
	b.WriteString("\n")

	if len(m.history) == 0 {
		b.WriteString(helpStyle.Render("Sin jugadas aún"))
		return historyBoxStyle.Render(b.String())
	}

	start := 0
	if len(m.history) > maxRows {
		start = len(m.history) - maxRows
	}
	slice := m.history[start:]

	for i, e := range slice {
		isLatest := i == len(slice)-1

		var badge string
		if e.isHuff {
			badge = capMarkerStyle.Render("✕")
		} else if e.player == game.Player1 {
			badge = redStyle.Render("●")
		} else {
			badge = whiteStyle.Render("●")
		}

		prefix := "   "
		if !e.isHuff {
			prefix = helpStyle.Render(fmt.Sprintf("%2d.", e.turnNum))
		}

		lineText := normalStyle.Render(e.text)
		suffix := ""
		if isLatest {
			if e.isHuff {
				lineText = capMarkerStyle.Render(e.text)
			} else {
				lineText = selectedStyle.Render(e.text)
			}
			suffix = " " + selectedStyle.Render("◀")
		}

		b.WriteString(fmt.Sprintf("%s %s %s%s", prefix, badge, lineText, suffix))
		if i < len(slice)-1 {
			b.WriteString("\n")
		}
	}

	return historyBoxStyle.Render(b.String())
}

func (m Model) viewGameOver() string {
	var b strings.Builder

	if m.isDraw {
		b.WriteString(selectedStyle.Render("★ EMPATE (TABLAS) ★"))
	} else if m.winner == m.yourRole {
		b.WriteString(turnStyle.Render("★ ¡GANASTE LA PARTIDA! ★"))
	} else {
		b.WriteString(errorStyle.Render(fmt.Sprintf("Ganó %s (%s)", m.winnerName, m.winner.ColorName())))
	}
	b.WriteString("\n\n")

	if m.overReason != "" {
		b.WriteString(subtitleStyle.Render("Motivo: " + m.overReason))
		b.WriteString("\n\n")
	}

	if m.board != nil {
		b.WriteString(fmt.Sprintf("  %s: %d fichas  │  %s: %d fichas  │  Jugadas: %d\n\n",
			redStyle.Render("Rojas"), m.board.PieceCount(game.Player1),
			whiteStyle.Render("Blancas"), m.board.PieceCount(game.Player2),
			m.board.MoveCount,
		))
	}

	for i, c := range m.overChoices {
		if i == m.overCursor {
			b.WriteString("  " + selectedStyle.Render("> "+c) + "\n")
		} else {
			b.WriteString("    " + normalStyle.Render(c) + "\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("  ↑/↓ navegar   enter elegir   q salir"))
	return b.String()
}
