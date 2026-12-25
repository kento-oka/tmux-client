package tmux

import (
	"errors"
	"os"
	"os/exec"
	"testing"
)

// isolate は、普段使いのtmuxに触れないよう、専用のサーバーで動かす。
func isolate(t *testing.T) string {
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
	return dir
}

func mustList(t *testing.T) []Session {
	t.Helper()
	sessions, err := Client{}.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	return sessions
}

func mustCreate(t *testing.T, name, dir string) string {
	t.Helper()
	id, err := Client{}.Create(name, dir)
	if err != nil {
		t.Fatalf("Create(%q): %v", name, err)
	}
	return id
}

func TestSessionLifecycle(t *testing.T) {
	dir := isolate(t)
	c := Client{}

	if got := mustList(t); len(got) != 0 {
		t.Fatalf("サーバーがないときの一覧 = %v, want 空", got)
	}

	unnamed := mustCreate(t, "", dir)
	japanese := mustCreate(t, "日本語", dir)
	if err := c.Rename(unnamed, "renamed"); err != nil {
		t.Fatalf("Rename: %v", err)
	}

	byID := map[string]Session{}
	for _, s := range mustList(t) {
		byID[s.ID] = s
	}
	if len(byID) != 2 || byID[unnamed].Name != "renamed" || byID[japanese].Name != "日本語" {
		t.Fatalf("一覧 = %+v, want renamed と 日本語", byID)
	}

	if err := c.Kill(byID[unnamed]); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	if got := mustList(t); len(got) != 1 || got[0].ID != japanese {
		t.Fatalf("終了後の一覧 = %+v, want 日本語だけ", got)
	}
}

func TestKillSkipsStaleSession(t *testing.T) {
	dir := isolate(t)
	mustCreate(t, "keep", dir)

	stale := mustList(t)[0]
	stale.Created-- // サーバーの再起動で、同じIDが別のセッションに振られた状態
	if err := (Client{}).Kill(stale); !errors.Is(err, ErrStale) {
		t.Fatalf("Kill = %v, want ErrStale", err)
	}
	if got := mustList(t); len(got) != 1 {
		t.Fatalf("一覧 = %+v, want keepが残っている", got)
	}
}
