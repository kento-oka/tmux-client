# tm

tmuxのセッション一覧を開き、アタッチ、作成、リネーム、終了をキー1つで行うTUIツールです。

```
tm  3セッション
   名前        実行中  最終操作  ディレクトリ
>  0           claude  5分前     ~/workspace/api
   1           vim     1時間前   ~/notes
   api-server  go      3日前     ~/workspace/api

Enter アタッチ  n 新規  r リネーム  x 終了  / 絞り込み  q 閉じる
```

- セッションに名前を付けていなくても、実行中のコマンドとディレクトリで見分けられます
- `Ctrl-b` `d` でデタッチすると、一覧に戻ります
- セッションの終了は、確認してから行います

## インストール

LinuxとmacOSで動きます。tmuxが必要です。

```sh
curl -fsSL https://raw.githubusercontent.com/kento-oka/tmux-client/main/install.sh | sh
```

`~/.local/bin/tm` に入ります。別の場所に入れるときは、`sh` の前に `TM_INSTALL_DIR=/path/to/bin` を付けてください。更新するときも同じコマンドを実行します。

miseやGoでも入れられます。

```sh
mise use -g github:kento-oka/tmux-client
go install github.com/kento-oka/tmux-client/cmd/tm@latest
```

[Releases](https://github.com/kento-oka/tmux-client/releases)のファイルが、このリポジトリのGitHub Actionsで作られたことは、GitHub CLIで確かめられます（v0.1.1以降）。

```sh
gh attestation verify tm_linux_amd64.tar.gz --repo kento-oka/tmux-client
```

アンインストールするときは、`tm` のファイルを消してください。設定ファイルなどは作りません。

## 使い方

`tm` で一覧を開きます。

| キー | 操作 |
|---|---|
| `↑` `↓` / `k` `j` | 選択を移動 |
| `Enter` | アタッチ |
| `n` | 今いるディレクトリで新規作成してアタッチ（名前が空なら番号が付く） |
| `r` | リネーム |
| `x` | 終了（`y` で実行） |
| `/` | 名前、実行中のコマンド、ディレクトリで絞り込み（`Esc` で解除） |
| `q` | 閉じる |

tmuxの中で起動した場合は、選んだセッションに切り替えて `tm` は終了します。今いるセッションには `*` が付きます。

## ライセンス

[MIT License](LICENSE)

配布しているバイナリに含まれるライブラリのライセンスは、同梱の `THIRD_PARTY_LICENSES` にあります。
