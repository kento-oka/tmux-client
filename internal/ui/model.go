// Package ui は、セッション一覧の画面とキー操作を扱う。
package ui

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/kento-oka/tmux-client/internal/tmux"
)

const refreshInterval = 2 * time.Second

type Backend interface {
	List() ([]tmux.Session, error)
	Create(name string) (tmux.Session, error)
	Rename(s tmux.Session, name string) error
	Kill(s tmux.Session) error
	Switch(s tmux.Session) error
	AttachCmd(s tmux.Session) (*exec.Cmd, error)
}

type mode int

const (
	modeList mode = iota
	modeCreate
	modeRename
	modeFilter
	modeConfirmKill
)

// Model は一覧画面の状態を持つ。
// tmuxの呼び出しは短時間で終わるので、Updateの中で直接行う。
type Model struct {
	backend   Backend
	currentID string // 空でなければ、tmuxの中で起動している
	home      string // 「~」に縮めて表示するため

	sessions   []tmux.Session
	selectedID string
	cursor     int // selectedIDが一覧から消えたとき、近い行を選び直すために持つ

	mode   mode
	input  textinput.Model
	filter string
	target tmux.Session // リネームか終了の対象。入力中に一覧が変わっても、選んだものを操作する

	listErr error
	message string

	width, height int
}

type tickMsg struct{}
type detachedMsg struct{ err error }

func New(b Backend, currentID string) Model {
	home, _ := os.UserHomeDir()
	input := textinput.New()
	input.Prompt = ""
	// 日本語入力の変換候補が入力欄の位置に出るよう、端末のカーソルを使う。
	input.SetVirtualCursor(false)
	m := Model{backend: b, currentID: currentID, home: home, selectedID: currentID, input: input}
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
			m.message = "tmuxがエラーで終了しました: " + msg.err.Error()
		}
		m.refresh()
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.message = ""
		switch m.mode {
		case modeList:
			return m.updateList(msg)
		case modeConfirmKill:
			return m.updateConfirmKill(msg)
		}
		return m.updateInput(msg)
	case tea.PasteMsg:
		if m.inputting() {
			return m.updateInput(msg)
		}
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
			return m.enter(s)
		}
	case "n":
		return m.startInput(modeCreate, "")
	case "r":
		if s, ok := m.selected(); ok {
			m.target = s
			return m.startInput(modeRename, s.Name)
		}
	case "x":
		if s, ok := m.selected(); ok {
			m.target = s
			m.mode = modeConfirmKill
		}
	case "/":
		return m.startInput(modeFilter, m.filter)
	case "esc":
		m.setFilter("")
	}
	return m, nil
}

func (m Model) updateConfirmKill(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.mode = modeList
	if msg.String() != "y" {
		return m, nil
	}
	if err := m.backend.Kill(m.target); err != nil {
		m.fail("終了", err)
		return m, nil
	}
	m.refresh()
	return m, nil
}

func (m Model) inputting() bool {
	return m.mode == modeCreate || m.mode == modeRename || m.mode == modeFilter
}

func (m Model) startInput(mode mode, value string) (tea.Model, tea.Cmd) {
	m.mode = mode
	m.input.SetValue(value)
	m.input.CursorEnd()
	return m, m.input.Focus()
}

func (m Model) updateInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			if m.mode == modeFilter {
				m.setFilter("")
			}
			m.mode = modeList
			return m, nil
		case "enter":
			return m.submitInput()
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.mode == modeFilter {
		m.setFilter(m.input.Value())
	}
	return m, cmd
}

func (m Model) submitInput() (tea.Model, tea.Cmd) {
	mode, name := m.mode, strings.TrimSpace(m.input.Value())
	m.mode = modeList
	switch mode {
	case modeCreate:
		s, err := m.backend.Create(name)
		if err != nil {
			m.fail("作成", err)
			return m, nil
		}
		m.filter, m.selectedID = "", s.ID
		m.refresh()
		return m.enter(s)
	case modeRename:
		if name == "" || name == m.target.Name {
			return m, nil
		}
		if err := m.backend.Rename(m.target, name); err != nil {
			m.fail("リネーム", err)
			return m, nil
		}
		m.refresh()
	}
	return m, nil
}

func (m *Model) setFilter(filter string) {
	m.filter = filter
	m.reselect()
}

// enter はセッションに入る。tmuxの中では入れ子になるのを避け、切り替えて終了する。
func (m Model) enter(s tmux.Session) (tea.Model, tea.Cmd) {
	if m.currentID == "" {
		cmd, err := m.backend.AttachCmd(s)
		if err != nil {
			m.fail("アタッチ", err)
			return m, nil
		}
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg { return detachedMsg{err} })
	}
	if err := m.backend.Switch(s); err != nil {
		m.fail("切り替え", err)
		return m, nil
	}
	return m, tea.Quit
}

// fail は、操作できなかった理由を表示し、一覧を取り直す。
func (m *Model) fail(action string, err error) {
	m.message = action + "できませんでした: " + err.Error()
	if errors.Is(err, tmux.ErrStale) {
		m.message = "一覧が変わったため、" + action + "しませんでした"
	}
	m.refresh()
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

// visible は、名前、実行中のコマンド、ディレクトリのどれかに絞り込みの文字を含むものを返す。
func (m Model) visible() []tmux.Session {
	query := strings.ToLower(strings.TrimSpace(m.filter))
	if query == "" {
		return m.sessions
	}
	var matched []tmux.Session
	for _, s := range m.sessions {
		text := strings.Join([]string{s.Name, s.Command, shortPath(s.Path, m.home)}, "\n")
		if strings.Contains(strings.ToLower(text), query) {
			matched = append(matched, s)
		}
	}
	return matched
}

func shortPath(path, home string) string {
	if home != "" && (path == home || strings.HasPrefix(path, home+"/")) {
		return "~" + path[len(home):]
	}
	return path
}
