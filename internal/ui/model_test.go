package ui

import (
	"os/exec"
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kento-oka/tmux-client/internal/tmux"
)

type fakeBackend struct {
	sessions []tmux.Session
	killed   []tmux.Session
}

func (f *fakeBackend) List() ([]tmux.Session, error)             { return f.sessions, nil }
func (f *fakeBackend) Create(string) (tmux.Session, error)       { return tmux.Session{}, nil }
func (f *fakeBackend) Rename(tmux.Session, string) error         { return nil }
func (f *fakeBackend) Kill(s tmux.Session) error                 { f.killed = append(f.killed, s); return nil }
func (f *fakeBackend) Switch(tmux.Session) error                 { return nil }
func (f *fakeBackend) AttachCmd(tmux.Session) (*exec.Cmd, error) { return exec.Command("true"), nil }

func TestKillNeedsConfirmation(t *testing.T) {
	first := tmux.Session{ID: "$0", Name: "0", Created: 1}
	second := tmux.Session{ID: "$1", Name: "1", Created: 2}
	backend := &fakeBackend{sessions: []tmux.Session{first, second}}

	var m tea.Model = New(backend, "")
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m, _ = m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if len(backend.killed) != 0 {
		t.Fatalf("xだけで終了した: %+v", backend.killed)
	}
	m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if want := []tmux.Session{second}; !reflect.DeepEqual(backend.killed, want) {
		t.Fatalf("終了したセッション = %+v, want %+v", backend.killed, want)
	}
}
