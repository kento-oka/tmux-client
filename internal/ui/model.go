// Package ui は、セッション一覧の画面とキー操作を扱う。
package ui

import (
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kento-oka/tmux-client/internal/tmux"
)

const refreshInterval = 2 * time.Second

type Backend interface {
	List() ([]tmux.Session, error)
	Create(name, dir string) (id string, err error)
	Rename(id, name string) error
	Kill(s tmux.Session) error
	Switch(id string) error
	AttachCmd(id string) *exec.Cmd
}

// Model は一覧画面の状態を持つ。
// tmuxの呼び出しは短時間で終わるので、Updateの中で直接行う。
type Model struct {
	backend   Backend
	currentID string // 空でなければ、tmuxの中で起動している
	dir       string // 新規作成するときのディレクトリ

	sessions   []tmux.Session
	selectedID string
	cursor     int // selectedIDが一覧から消えたとき、近い行を選び直すために持つ

	listErr error
	message string

	width, height int
}

type tickMsg struct{}
type detachedMsg struct{ err error }

func New(b Backend, currentID, dir string) Model {
	m := Model{backend: b, currentID: currentID, dir: dir, selectedID: currentID}
	m.refresh()
	return m
}

func (m Model) Init() tea.Cmd { return tick() }

func tick() tea.Cmd {
	return tea.Tick(refreshInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		m.refresh()
		return m, tick()
	case detachedMsg:
		if msg.err != nil {
			m.message = "アタッチできませんでした: " + msg.err.Error()
		}
		m.refresh()
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.message = ""
		return m.updateList(msg)
	}
	return m, nil
}

func (m Model) updateList(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "enter":
		if s, ok := m.selected(); ok {
			return m.enter(s.ID)
		}
	}
	return m, nil
}

// enter はセッションに入る。tmuxの中では入れ子になるのを避け、切り替えて終了する。
func (m Model) enter(id string) (tea.Model, tea.Cmd) {
	if m.currentID == "" {
		return m, tea.ExecProcess(m.backend.AttachCmd(id), func(err error) tea.Msg {
			return detachedMsg{err}
		})
	}
	if err := m.backend.Switch(id); err != nil {
		m.message = "切り替えられませんでした: " + err.Error()
		return m, nil
	}
	return m, tea.Quit
}

func (m *Model) refresh() {
	sessions, err := m.backend.List()
	m.listErr = err
	if err == nil {
		m.sessions = sessions
		m.reselect()
	}
}

// reselect は、一覧が変わっても同じセッションを選び続ける。なくなっていれば近い行を選ぶ。
func (m *Model) reselect() {
	visible := m.visible()
	i := slices.IndexFunc(visible, func(s tmux.Session) bool { return s.ID == m.selectedID })
	if i < 0 {
		i = max(0, min(m.cursor, len(visible)-1))
	}
	m.cursor, m.selectedID = i, ""
	if i < len(visible) {
		m.selectedID = visible[i].ID
	}
}

func (m *Model) move(delta int) {
	visible := m.visible()
	if len(visible) == 0 {
		return
	}
	m.cursor = max(0, min(m.cursor+delta, len(visible)-1))
	m.selectedID = visible[m.cursor].ID
}

func (m Model) selected() (tmux.Session, bool) {
	visible := m.visible()
	if m.cursor >= len(visible) {
		return tmux.Session{}, false
	}
	return visible[m.cursor], true
}

func (m Model) visible() []tmux.Session { return m.sessions }

func shortPath(path, home string) string {
	if home != "" && (path == home || strings.HasPrefix(path, home+"/")) {
		return "~" + path[len(home):]
	}
	return path
}
