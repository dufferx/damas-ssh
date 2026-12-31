package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"os/user"
	"strings"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/log"
	"github.com/charmbracelet/ssh"
	"github.com/charmbracelet/wish"
	"github.com/charmbracelet/wish/bubbletea"
	"github.com/muesli/termenv"

	"github.com/dufferx/damas-ssh/internal/ai"
	"github.com/dufferx/damas-ssh/internal/game"
	"github.com/dufferx/damas-ssh/internal/protocol"
	"github.com/dufferx/damas-ssh/internal/server"
	"github.com/dufferx/damas-ssh/internal/ui"
)

func main() {
	solo := flag.Bool("solo", false, "Jugar offline contra la CPU directamente en esta terminal (sin servidor SSH)")
	diffFlag := flag.String("dificultad", "medio", "Dificultad inicial para --solo: facil, medio o dificil")
	rulesFlag := flag.String("reglas", "espanolas", "Reglas iniciales para --solo: espanolas o inglesas")
	flag.Parse()

	// Ensure lipgloss emits TrueColor ANSI sequences to SSH clients even when
	// the server process itself runs without a TTY (background, systemd, Docker).
	lipgloss.SetColorProfile(termenv.TrueColor)

	if *solo {
		runSolo(parseDifficulty(*diffFlag), parseVariant(*rulesFlag))
		return
	}

	runSSHServer()
}

func runSolo(diff ai.Difficulty, variant game.Variant) {
	name := "jugador"
	if u, err := user.Current(); err == nil && u.Username != "" {
		name = u.Username
	}

	manager := server.NewManager()
	player := manager.NewPlayer(name)

	dispatch := func(action protocol.PlayerAction) {
		go manager.HandleAction(player, action)
	}

	m := ui.NewModel(player.Name, dispatch)
	m.ConfigureSolo(diff, variant)

	p := tea.NewProgram(m, tea.WithAltScreen())
	player.SetProgram(p)
	defer manager.Disconnect(player)

	if _, err := p.Run(); err != nil {
		log.Fatal("Error en modo solo", "error", err)
	}
}

func runSSHServer() {
	cfg := server.DefaultConfig()
	if port := os.Getenv("PORT"); port != "" {
		fmt.Sscanf(port, "%d", &cfg.Port)
	}
	if host := os.Getenv("HOST"); host != "" {
		cfg.Host = host
	}
	if keyPath := os.Getenv("HOST_KEY_PATH"); keyPath != "" {
		cfg.HostKeyPath = keyPath
	}

	manager := server.NewManager()

	srv, err := wish.NewServer(
		wish.WithAddress(fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)),
		wish.WithHostKeyPath(cfg.HostKeyPath),
		wish.WithMiddleware(
			bubbletea.MiddlewareWithProgramHandler(func(sess ssh.Session) *tea.Program {
				player := manager.NewPlayer(sess.User())
				pty, _, _ := sess.Pty()

				dispatch := func(action protocol.PlayerAction) {
					go manager.HandleAction(player, action)
				}

				m := ui.NewModel(player.Name, dispatch)
				m.SetSize(pty.Window.Width, pty.Window.Height)

				p := tea.NewProgram(m,
					tea.WithInput(sess),
					tea.WithOutput(sess),
					tea.WithAltScreen(),
				)

				player.SetProgram(p)

				go func() {
					<-sess.Context().Done()
					manager.Disconnect(player)
				}()

				return p
			}, termenv.TrueColor),
		),
	)
	if err != nil {
		log.Fatal("No se pudo crear el servidor SSH", "error", err)
	}

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)

	log.Info("Servidor Damas 8x8 SSH iniciado", "host", cfg.Host, "port", cfg.Port)
	go func() {
		if err := srv.ListenAndServe(); err != nil {
			log.Error("Error en servidor SSH", "error", err)
		}
	}()

	<-done
	log.Info("Cerrando servidor...")
	if err := srv.Shutdown(context.Background()); err != nil {
		log.Fatal("Error al cerrar", "error", err)
	}
}

func parseDifficulty(s string) ai.Difficulty {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "facil", "fácil", "easy":
		return ai.DifficultyEasy
	case "dificil", "difícil", "hard":
		return ai.DifficultyHard
	default:
		return ai.DifficultyMedium
	}
}

func parseVariant(s string) game.Variant {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "inglesas", "english":
		return game.VariantEnglish
	default:
		return game.VariantSpanish
	}
}
