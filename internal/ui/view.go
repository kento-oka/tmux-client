package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/kento-oka/tmux-client/internal/tmux"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true)
	faintStyle    = lipgloss.NewStyle().Faint(true)
	selectedStyle = lipgloss.NewStyle().Reverse(true)
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Red)
)

// 一覧以外の行数（タイトル、見出し、空行、メッセージ、キーの説明）
const chromeHeight = 5

func (m Model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	if m.width == 0 {
		return v
	}

	visible := m.visible()
	rows := max(1, m.height-chromeHeight)
	table := newTable(visible, m.width, m.home)

	lines := []string{
		titleStyle.Render(fit(m.titleText(len(visible)), m.width)),
		faintStyle.Render(table.header()),
	}
	// 選択行が必ず見えるようにずらす。
	offset := max(0, m.cursor-rows+1)
	for i := offset; i < min(offset+rows, len(visible)); i++ {
		line := table.row(visible[i], i == m.cursor, visible[i].ID == m.currentID)
		if i == m.cursor {
			line = selectedStyle.Render(line)
		}
		lines = append(lines, line)
	}
	if len(visible) == 0 {
		lines = append(lines, fit("   "+m.emptyText(), m.width))
	}
	for len(lines) < rows+3 {
		lines = append(lines, "")
	}
	status := m.statusLine()
	if m.inputting() {
		label := m.inputLabel()
		m.input.SetWidth(max(1, m.width-lipgloss.Width(label)-1))
		status = label + m.input.View()
		if c := m.input.Cursor(); c != nil {
			c.X += lipgloss.Width(label)
			c.Y = len(lines)
			v.Cursor = c
		}
	}
	lines = append(lines, status, faintStyle.Render(fit(m.helpText(), m.width)))
	v.SetContent(strings.Join(lines, "\n"))
	return v
}

func (m Model) titleText(count int) string {
	title := fmt.Sprintf("tm  %dセッション", count)
	if m.filter != "" && m.mode != modeFilter {
		title += "  絞り込み: " + m.filter + "（Escで解除）"
	}
	return title
}

func (m Model) emptyText() string {
	if m.filter != "" {
		return "該当するセッションがありません"
	}
	return "セッションがありません。nで新規作成"
}

func (m Model) inputLabel() string {
	switch m.mode {
	case modeCreate:
		return "名前（空なら番号）: "
	case modeRename:
		return "新しい名前: "
	}
	return "絞り込み: "
}

func (m Model) statusLine() string {
	switch {
	case m.mode == modeConfirmKill:
		s := m.target
		name := s.Name
		if s.ID == m.currentID {
			name += "（今いるセッション）"
		}
		return errorStyle.Render(fit(fmt.Sprintf("%s を終了しますか？ y/n  %s  %s",
			name, s.Command, shortPath(s.Path, m.home)), m.width))
	case m.message != "":
		return errorStyle.Render(fit(m.message, m.width))
	case m.listErr != nil:
		return errorStyle.Render(fit("一覧を取得できません: "+m.listErr.Error(), m.width))
	}
	return ""
}

func (m Model) helpText() string {
	switch {
	case m.mode == modeConfirmKill:
		return "y 終了する  ほかのキー 取り消し"
	case m.inputting():
		return "Enter 決定  Esc 取り消し"
	}
	return "Enter アタッチ  n 新規  r リネーム  x 終了  / 絞り込み  q 閉じる"
}

// table は、端末の幅に合わせた一覧の列幅を持つ。幅が0の列は表示しない。
type table struct {
	width, name, command, activity, path int
	now                                  time.Time
	home                                 string
}

const (
	markWidth     = 3
	gap           = "  "
	activityWidth = 8
	minPathWidth  = 12
)

func newTable(sessions []tmux.Session, width int, home string) table {
	t := table{width: width, name: 4, command: 6, now: time.Now(), home: home}
	for _, s := range sessions {
		t.name = min(max(t.name, lipgloss.Width(s.Name)), 30)
		t.command = min(max(t.command, lipgloss.Width(s.Command)), 16)
	}
	rest := width - markWidth - t.name - len(gap) - t.command
	if rest >= len(gap)+activityWidth {
		t.activity = activityWidth
		rest -= len(gap) + activityWidth
	}
	if t.activity > 0 && rest >= len(gap)+minPathWidth {
		t.path = rest - len(gap)
	}
	return t
}

func (t table) header() string {
	return t.join("", "名前", "実行中", "最終操作", "ディレクトリ")
}

func (t table) row(s tmux.Session, selected, current bool) string {
	mark := []byte("  ")
	if selected {
		mark[0] = '>'
	}
	if current {
		mark[1] = '*'
	}
	return t.join(string(mark), s.Name, s.Command, ago(t.now.Sub(s.Activity)), shortPath(s.Path, t.home))
}

func (t table) join(mark, name, command, activity, path string) string {
	line := fit(mark, markWidth) + fit(name, t.name) + gap + fit(command, t.command)
	if t.activity > 0 {
		line += gap + fit(activity, t.activity)
	}
	if t.path > 0 {
		line += gap + fit(path, t.path)
	}
	return fit(line, t.width)
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "たった今"
	case d < time.Hour:
		return fmt.Sprintf("%d分前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d時間前", int(d.Hours()))
	}
	return fmt.Sprintf("%d日前", int(d.Hours()/24))
}

// fit は、文字列をちょうどwidth桁にする。長ければ末尾を「…」にし、短ければ空白で埋める。
func fit(s string, width int) string {
	// ディレクトリ名などの制御文字で画面が崩れるのを防ぐ。
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
	if lipgloss.Width(s) > width {
		r := []rune(s)
		for len(r) > 0 && lipgloss.Width(string(r))+1 > width {
			r = r[:len(r)-1]
		}
		s = string(r) + "…"
	}
	return s + strings.Repeat(" ", max(0, width-lipgloss.Width(s)))
}
