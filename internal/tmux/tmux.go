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

// パスにはタブが入り得るので、最後の列に置く。
const listFormat = "#{session_id}\t#{session_created}\t#{session_activity}\t" +
	"#{session_name}\t#{pane_current_command}\t#{pane_current_path}"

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
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), "\t", 6)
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

// Create は、アタッチせずにセッションを作り、IDを返す。nameが空ならtmuxが番号を付ける。
func (Client) Create(name, dir string) (string, error) {
	args := []string{"new-session", "-d", "-P", "-F", "#{session_id}", "-c", dir}
	if name != "" {
		args = append(args, "-s", name)
	}
	out, err := run(args...)
	return strings.TrimSpace(out), err
}

func (Client) Rename(id, name string) error {
	// 「-」で始まる名前がオプションと解釈されないように、-- を挟む。
	_, err := run("rename-session", "-t", id, "--", name)
	return err
}

// Kill は、sが今も同じセッションを指しているときだけ終了する。
// IDはサーバーが起動し直すと$0から振り直されるので、作成時刻も比べる。
func (c Client) Kill(s Session) error {
	sessions, err := c.List()
	if err != nil {
		return err
	}
	for _, now := range sessions {
		if now.ID == s.ID && now.Created == s.Created {
			_, err := run("kill-session", "-t", s.ID)
			return err
		}
	}
	return ErrStale
}

// Switch は、tmuxの中から別のセッションに切り替える。
func (Client) Switch(id string) error {
	_, err := run("switch-client", "-t", id)
	return err
}

func (Client) AttachCmd(id string) *exec.Cmd {
	return exec.Command("tmux", "attach-session", "-t", id)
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
