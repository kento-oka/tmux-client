#!/bin/sh
# tmの最新版を ~/.local/bin に入れる。置き場所は TM_INSTALL_DIR で変えられる。
set -eu

fail() {
	echo "tm: $1" >&2
	exit 1
}

main() {
	dir=${TM_INSTALL_DIR:-$HOME/.local/bin}
	base=https://github.com/kento-oka/tmux-client/releases/latest/download

	case $(uname -s) in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) fail "対応していないOSです: $(uname -s)" ;;
	esac
	case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) fail "対応していないCPUです: $(uname -m)" ;;
	esac
	file=tm_${os}_${arch}.tar.gz

	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	curl -fsSL -o "$tmp/$file" "$base/$file" || fail "ダウンロードできませんでした: $base/$file"
	curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" || fail "チェックサムを取得できませんでした"

	want=$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/checksums.txt")
	if command -v sha256sum >/dev/null; then
		got=$(sha256sum "$tmp/$file")
	else
		got=$(shasum -a 256 "$tmp/$file")
	fi
	[ -n "$want" ] && [ "$want" = "${got%% *}" ] || fail "チェックサムが一致しません"

	tar -xzf "$tmp/$file" -C "$tmp" tm
	mkdir -p "$dir"
	# 実行中のtmがあっても置き換えられるよう、同じ場所に置いてから名前を変える。
	cp "$tmp/tm" "$dir/.tm.new"
	chmod 755 "$dir/.tm.new"
	mv -f "$dir/.tm.new" "$dir/tm"

	echo "$("$dir/tm" --version) を $dir/tm に入れました"
	case ":$PATH:" in
	*":$dir:"*) ;;
	*) echo "$dir がPATHに入っていません。シェルの設定に追加してください" ;;
	esac
	command -v tmux >/dev/null || echo "tmuxが見つかりません。使うにはtmuxが必要です"
}

# 途中までしかダウンロードできなかったときに実行されないよう、最後に呼ぶ。
main
