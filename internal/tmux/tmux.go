// Package tmux は、tmuxコマンドを実行してセッションを操作する。
//
// セッションは名前ではなくID（$3など）で指定する。
// 名前での指定は前方一致でも通り、別のセッションに当たることがあるため。
package tmux

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Session struct {
	ID, Name, Command, Path string
	Created                 int64 // UNIX時刻（秒）
	Activity                time.Time
}

type Client struct{}

// ErrStale は、一覧を取った後に対象のセッションがなくなったか、別物に変わったことを表す。
var ErrStale = errors.New("対象のセッションが見つかりません")

// プログラム名とディレクトリ名には改行やタブが入り得る。
// そのまま出力させると偽の行を作られ、別のセッションを操作してしまうので「?」に置き換える。
const listFormat = "#{session_id}\t#{session_created}\t#{session_activity}\t#{session_name}\t" +
	"#{s/[\n\t]/?/:pane_current_command}\t#{s/[\n\t]/?/:pane_current_path}"

// List は、tmuxのサーバーが動いていなければ空の一覧を返す。
func (Client) List() ([]Session, error) {
	out, err := run("list-sessions", "-F", listFormat)
	if err != nil {
		if noServer(err) {
			return nil, nil
		}
		return nil, err
	}
	var sessions []Session
	for line := range strings.Lines(out) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) != 6 {
			return nil, fmt.Errorf("tmuxの出力を読み取れません: %q", line)
		}
		created, err1 := strconv.ParseInt(f[1], 10, 64)
		activity, err2 := strconv.ParseInt(f[2], 10, 64)
		if err := errors.Join(err1, err2); err != nil {
			return nil, fmt.Errorf("tmuxの出力を読み取れません: %w", err)
		}
		sessions = append(sessions, Session{
			ID: f[0], Name: f[3], Command: f[4], Path: f[5],
			Created: created, Activity: time.Unix(activity, 0),
		})
	}
	return sessions, nil
}

// Create は、アタッチせずに今いるディレクトリでセッションを作る。nameが空ならtmuxが番号を付ける。
// 返り値にはIDと作成時刻だけが入る。
func (Client) Create(name string) (Session, error) {
	// ディレクトリを -c で渡すと「#(...)」がコマンドとして実行されるので、
	// 指定せず、tmuxに今いるディレクトリを使わせる。
	args := []string{"new-session", "-d", "-P", "-F", "#{session_id}\t#{session_created}"}
	if name != "" {
		args = append(args, "-s", literal(name))
	}
	out, err := run(args...)
	if err != nil {
		return Session{}, err
	}
	id, created, _ := strings.Cut(strings.TrimSpace(out), "\t")
	s := Session{ID: id}
	s.Created, err = strconv.ParseInt(created, 10, 64)
	return s, err
}

func (c Client) Rename(s Session, name string) error {
	// 「-」で始まる名前がオプションと解釈されないように、-- を挟む。
	return c.runOn(s, "rename-session", "-t", s.ID, "--", literal(name))
}

func (c Client) Kill(s Session) error {
	return c.runOn(s, "kill-session", "-t", s.ID)
}

// Switch は、tmuxの中から別のセッションに切り替える。
func (c Client) Switch(s Session) error {
	return c.runOn(s, "switch-client", "-t", s.ID)
}

// AttachCmd は、アタッチするコマンドを返す。実行は呼び出し側で行う。
func (c Client) AttachCmd(s Session) (*exec.Cmd, error) {
	if err := c.check(s); err != nil {
		return nil, err
	}
	return exec.Command("tmux", "attach-session", "-t", s.ID), nil
}

// runOn は、sが今も同じセッションを指しているときだけコマンドを実行する。
func (c Client) runOn(s Session, args ...string) error {
	if err := c.check(s); err != nil {
		return err
	}
	_, err := run(args...)
	return err
}

// check は、sが今も同じセッションを指しているか調べる。
// IDはサーバーが起動し直すと$0から振り直されるので、作成時刻も比べる。
// 名前などの外から決められる値は使わず、tmuxが決める値だけで判断する。
func (Client) check(s Session) error {
	out, err := run("list-sessions", "-F", "#{session_id}\t#{session_created}")
	if err != nil && !noServer(err) {
		return err
	}
	want := fmt.Sprintf("%s\t%d", s.ID, s.Created)
	for line := range strings.Lines(out) {
		if strings.TrimSuffix(line, "\n") == want {
			return nil
		}
	}
	return ErrStale
}

// literal は、tmuxが名前の「#S」や「#(...)」を展開しないようにする。
func literal(name string) string {
	return strings.ReplaceAll(name, "#", "##")
}

// CurrentID は、今いるセッションのIDを返す。tmuxの外なら空文字を返す。
func (Client) CurrentID() (string, error) {
	if os.Getenv("TMUX") == "" {
		return "", nil
	}
	out, err := run("display-message", "-p", "#{session_id}")
	return strings.TrimSpace(out), err
}

func run(args ...string) (string, error) {
	// -u がないと、ロケールがUTF-8でない環境でタブや日本語が「_」に置き換わる。
	cmd := exec.Command("tmux", append([]string{"-u"}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if msg := strings.TrimSpace(stderr.String()); err != nil && msg != "" {
		return "", errors.New(msg)
	}
	return string(out), err
}

func noServer(err error) bool {
	msg := err.Error()
	return strings.HasPrefix(msg, "no server running on ") ||
		strings.HasPrefix(msg, "error connecting to ") && strings.Contains(msg, "No such file or directory")
}
