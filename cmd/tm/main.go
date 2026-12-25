package main

import (
	"fmt"
	"os"
	"runtime/debug"
)

// version はリリースビルド時に -ldflags で埋め込む。
var version string

const usage = `tm - tmuxのセッションを一覧から操作する

使い方:
  tm            一覧を開く
  tm --help     この説明を表示する
  tm --version  バージョンを表示する
`

func main() {
	if len(os.Args) > 1 {
		switch {
		case len(os.Args) == 2 && os.Args[1] == "--help":
			fmt.Print(usage)
		case len(os.Args) == 2 && os.Args[1] == "--version":
			fmt.Println("tm " + versionString())
		default:
			fmt.Fprintf(os.Stderr, "tm: 使えない引数です: %q\n\n%s", os.Args[1:], usage)
			os.Exit(2)
		}
		return
	}
	fmt.Fprintln(os.Stderr, "tm: 一覧画面はまだ開発中です")
	os.Exit(1)
}

func versionString() string {
	if version != "" {
		return version
	}
	// go install で入れた場合は、モジュールのバージョンが記録されている。
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
