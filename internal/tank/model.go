package tank

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type tickMsg struct{}

// Model is the Bubble Tea model wrapping a Tank.
type Model struct {
	Tank  *Tank
	FPS   int
	ready bool
}

// NewModel returns a Bubble Tea model animating t at fps frames per second.
func NewModel(t *Tank, fps int) Model {
	if fps < 1 {
		fps = 1
	}
	return Model{Tank: t, FPS: fps}
}

func (m Model) tick() tea.Cmd {
	return tea.Tick(time.Second/time.Duration(m.FPS), func(time.Time) tea.Msg { return tickMsg{} })
}

// Init starts the animation loop.
func (m Model) Init() tea.Cmd { return m.tick() }

// SpeedStep is the multiplicative step for +/-.
const SpeedStep = 1.5

// Update handles ticks, keys and resizes.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		m.Tank.Step(1 / float64(m.FPS))
		return m, m.tick()
	case tea.WindowSizeMsg:
		m.Tank.Resize(msg.Width, msg.Height)
		m.ready = true
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case " ", "space", "p":
			m.Tank.Paused = !m.Tank.Paused
		case "+", "=":
			m.Tank.SetSpeed(m.Tank.Speed * SpeedStep)
		case "-", "_":
			m.Tank.SetSpeed(m.Tank.Speed / SpeedStep)
		case "r":
			m.Tank.Restart()
		}
	}
	return m, nil
}

// View renders the current frame.
func (m Model) View() string {
	if !m.ready {
		return ""
	}
	return m.Tank.Render(true)
}
