# mockrock

音声ファイルを文字起こしするツールです。

## ツール群（_cmd）

`_cmd` 配下の main 群は単体実行するツール集です。同一ディレクトリに複数の `main()` が同居しているため、パッケージとしてビルドせず `go run <ファイル名>` で個別に実行します。

| ファイル | 役割 | 実行例 |
|----------|------|--------|
| `_cmd/main.go` | コンソール版 mockrock（対話型文字起こし）の起動 | `go run _cmd/main.go [ディレクトリ]` |
| `_cmd/mockrock/main.go` | Web サーバモード（部分実装） | `go run _cmd/mockrock/main.go -s localhost -p 8080` |
| `_cmd/transcribe/` | whisper.cpp による一括自動文字起こし（通常のパッケージ構成。後述） | `go build -o transcribe.exe ./_cmd/transcribe/` |
| `_cmd/desktop/` | Wails v3 デスクトップ版（独立モジュール） | `_cmd/desktop` 内で `wails3 build` |

## transcribe コマンド（自動文字起こし）

whisper.cpp を使って、ディレクトリ内の OGG ファイルを一括で文字起こしし、TSV ファイルを生成します。

### 必要なもの

1. **whisper.cpp CLI バイナリ**
   - https://github.com/ggml-org/whisper.cpp/releases から Windows 用をダウンロード
   - `whisper-cli.exe` と `whisper.dll` を同じフォルダに配置

2. **GGML モデルファイル**
   - https://huggingface.co/ggerganov/whisper.cpp/tree/main からダウンロード
   - 日本語の場合は `.en` なしの多言語版を選択

   | モデル | サイズ | 備考 |
   |--------|--------|------|
   | `ggml-base.bin` | 142 MB | お試し用 |
   | `ggml-small.bin` | 466 MB | 実用レベル |
   | `ggml-medium-q5_0.bin` | 539 MB | 精度とサイズのバランスが良い |
   | `ggml-large-v3-turbo.bin` | 1.6 GB | 最高精度 |

### ビルド

```
go build -o transcribe.exe ./_cmd/transcribe/
```

### 実行

```
transcribe -model <モデルファイル> <OGGファイルのディレクトリ>
```

#### オプション

| フラグ | デフォルト | 説明 |
|--------|-----------|------|
| `-model` | (必須) | whisper モデルファイルのパス |
| `-whisper` | `whisper-cli` | whisper.cpp CLI バイナリのパス |
| `-lang` | `ja` | 言語コード |
| `-output` | `<dir>/list.tsv` | 出力 TSV ファイルのパス |

#### 例

```
transcribe -model C:\whisper\ggml-medium-q5_0.bin -whisper C:\whisper\whisper-cli.exe C:\voice\data
```

出力される `list.tsv` は mockrock のコンソールモードでそのまま読み込めます。

---

## mockrock コマンド（対話型文字起こし）

音声を再生しながら手動で文字起こしを行う対話型ツールです。

### 実行

```
mockrock [ディレクトリ]
```

### モード切替

```
list.tsv> tran    # transcriptionモードに変更
tran> quit        # コマンドモードに戻る
```

### コマンドモード

| コマンド | 説明 |
|----------|------|
| `ls` | 一覧表示 |
| `save` | 現在のファイルを保存 |
| `create <ファイル名>` | 新しい文字起こしファイルを作成 |
| `change <ファイル名>` | 処理する文字起こしファイルを変更 |
| `rename` | 現在の値でファイル名を一括変更 |
| `refresh` | ファイルシステムとの差分を反映 |
| `copy <ファイル名>` | 現在の内容を別名で保存して切替 |
| `play` | 現在位置から連続再生（再生終了ごとに次へ進む） |
| `stop` | 再生の停止 |
| `current [= N]` | 現在位置の表示・設定 |
| `autosave [= true/false]` | 自動保存の設定 |
| `loop [= N]` | ループ再生回数の設定 |
| `continue [= true/false]` | 連続入力の設定 |

### 文字起こしモード

| 入力 | 説明 |
|------|------|
| テキスト入力 | 現在のファイルに値を設定して次へ |
| `n` / Enter | 次のファイルへ |
| `p` | 前のファイルへ |
| `r` | 現在のファイルを再生 |

## desktop 版（Wails v3 GUI）

コンソール版（mockrock）と transcribe コマンドの機能を統合した GUI 版です（`_cmd/desktop`、独立モジュール）。

- **Open Directory** — `list.tsv` を読み込み、ファイルシステムと自動照合（リネームはハッシュで追跡し、文字起こし済みの値を引き継ぐ）
- **Refresh** — ファイルの追加・削除・リネームを再取り込み。新規・欠落の件数をツールバーに表示。欠落ファイルがある場合は自動保存されず、次に保存するまで TSV に記録が残る
- **自動保存** — テキスト編集・お気に入り・文字起こし結果は操作ごとに保存される（Save ボタンは手動保存用に残置）
- **Rename Files** — 文字起こしテキストを元に `00001_テキスト.OGG` 形式へ一括リネーム（誤操作防止のため2度押しで確定。Windows で使えない文字は `_` に置換）
- whisper.cpp による一括／個別の自動文字起こし、連続入力モード（ループ再生）、自動再生、検索フィルタ・ソート・お気に入り

## リストファイル形式

TSV（タブ区切り）：

```
Hash[Tab]FileName[Tab]Duration[Tab]Favorite[Tab]Text[Tab]Size[Tab]ModTime
```

| カラム | 説明 |
|--------|------|
| Hash | ファイルの SHA-256（リネーム追跡に使用） |
| FileName | 音声ファイル名 |
| Duration | 再生時間（秒） |
| Favorite | お気に入り（`1` = ON） |
| Text | 文字起こしテキスト |
| Size | ファイルサイズ（バイト） |
| ModTime | 更新日時（UnixNano） |

Size / ModTime は起動時のハッシュ再計算をスキップするためのキャッシュです。
旧形式（5カラム以下、transcribe コマンドのヘッダー付き3カラム）もそのまま読み込め、保存時に新形式へ移行されます。


