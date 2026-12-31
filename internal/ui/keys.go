package ui

import "github.com/charmbracelet/bubbles/key"

// KeyMap holds all case-insensitive bindings for the TUI.
type KeyMap struct {
	Up       key.Binding
	Down     key.Binding
	Left     key.Binding
	Right    key.Binding
	Select   key.Binding
	Cycle    key.Binding
	Huff     key.Binding
	EndChain key.Binding
	Back     key.Binding
	Quit     key.Binding
}

// DefaultKeyMap returns key bindings supporting arrows, WASD, hjkl, huff ('f'), and end-chain ('x').
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up: key.NewBinding(
			key.WithKeys("up", "w", "W", "k", "K"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "s", "S", "j", "J"),
		),
		Left: key.NewBinding(
			key.WithKeys("left", "a", "A", "h", "H"),
		),
		Right: key.NewBinding(
			key.WithKeys("right", "d", "D", "l", "L"),
		),
		Select: key.NewBinding(
			key.WithKeys("enter", " "),
		),
		Cycle: key.NewBinding(
			key.WithKeys("tab"),
		),
		Huff: key.NewBinding(
			key.WithKeys("f", "F"),
		),
		EndChain: key.NewBinding(
			key.WithKeys("x", "X"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "Q", "ctrl+c"),
		),
	}
}
