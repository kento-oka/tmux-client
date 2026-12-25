package tmux

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// isolate は、普段使いのtmuxに触れないよう、専用のサーバーで動かす。
func isolate(t *testing.T) {
	t.Helper()
	// macOSのt.TempDir()はソケットのパス長の上限を超えるので、/tmpの直下に作る。
	dir, err := os.MkdirTemp("/tmp", "tm-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMUX_TMPDIR", dir)
	t.Setenv("HOME", dir)
	t.Setenv("TMUX", "")
	t.Cleanup(func() {
		exec.Command("tmux", "kill-server").Run()
		os.RemoveAll(dir)
	})
}

func mustList(t *testing.T) []Session {
	t.Helper()
	sessions, err := Client{}.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	return sessions
}

func mustCreate(t *testing.T, name string) Session {
	t.Helper()
	s, err := Client{}.Create(name)
	if err != nil {
		t.Fatalf("Create(%q): %v", name, err)
	}
	return s
}

func TestSessionLifecycle(t *testing.T) {
	isolate(t)
	c := Client{}

	// 改行とタブで、一覧に偽の行を足そうとするディレクトリ名
	hostile := filepath.Join(os.Getenv("HOME"), "x\n$99\t1\t1\tforged\tbash\ty")
	if err := os.Mkdir(hostile, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(hostile)

	if got := mustList(t); len(got) != 0 {
		t.Fatalf("サーバーがないときの一覧 = %v, want 空", got)
	}

	unnamed := mustCreate(t, "")
	japanese := mustCreate(t, "日本語#S") // #Sはtmuxの書式。展開されずに残ること
	if err := c.Rename(unnamed, "-renamed#(echo x)"); err != nil {
		t.Fatalf("Rename: %v", err)
	}

	names := map[string]string{}
	for _, s := range mustList(t) {
		names[s.ID] = s.Name
	}
	if len(names) != 2 || names[unnamed.ID] != "-renamed#(echo x)" || names[japanese.ID] != "日本語#S" {
		t.Fatalf("一覧 = %q, want -renamed#(echo x) と 日本語#S", names)
	}

	if err := c.Kill(unnamed); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	if got := mustList(t); len(got) != 1 || got[0].ID != japanese.ID {
		t.Fatalf("終了後の一覧 = %+v, want 日本語#Sだけ", got)
	}
}

func TestStaleSessionIsLeftAlone(t *testing.T) {
	isolate(t)
	stale := mustCreate(t, "keep")
	stale.Created-- // サーバーの再起動で、同じIDが別のセッションに振られた状態

	c := Client{}
	if err := c.Kill(stale); !errors.Is(err, ErrStale) {
		t.Errorf("Kill = %v, want ErrStale", err)
	}
	if err := c.Rename(stale, "changed"); !errors.Is(err, ErrStale) {
		t.Errorf("Rename = %v, want ErrStale", err)
	}
	if _, err := c.AttachCmd(stale); !errors.Is(err, ErrStale) {
		t.Errorf("AttachCmd = %v, want ErrStale", err)
	}
	if got := mustList(t); len(got) != 1 || got[0].Name != "keep" {
		t.Errorf("一覧 = %+v, want keepがそのまま残っている", got)
	}
}
