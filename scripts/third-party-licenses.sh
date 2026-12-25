#!/bin/sh
# 配布するバイナリに含まれるライブラリとGo本体のライセンス文を、1つのファイルにまとめる。
# ライセンス文が見つからないものがあれば失敗する。
set -eu

out=$1
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT

add() { # 名前、ライセンスのあるディレクトリ
	found=
	for f in "$2"/LICENSE* "$2"/LICENCE* "$2"/COPYING* "$2"/NOTICE*; do
		[ -f "$f" ] || continue
		case $f in */NOTICE*) ;; *) found=1 ;; esac
		printf '%s\n%s\n\n' "================ $1" "$(cat "$f")" >>"$tmp"
	done
	if [ -z "$found" ]; then
		echo "ライセンス文が見つかりません: $1 ($2)" >&2
		exit 1
	fi
}

add "Go $(go env GOVERSION)" "$(go env GOROOT)"

mods=$(for os in linux darwin; do
	GOOS=$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/tm
done | sort -u)
while read -r path version dir; do
	add "$path $version" "$dir"
done <<EOF
$mods
EOF

mv "$tmp" "$out"
chmod 644 "$out"
trap - EXIT
