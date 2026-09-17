# mockrock

音声ファイル（OGG/Vorbis・WAV）を文字起こしするデスクトップアプリです。

> 旧コンソール版・Web サーバ版・transcribe CLI は GUI 版へ統合したため削除しました（git 履歴から復元可能です）。

## アプリ本体（Wails v3 GUI）

`_cmd/mockrock`（独立 Go モジュール）にある本体アプリです。

### 起動・ビルド

```
cd _cmd/mockrock
wails3 generate bindings -ts   # bindings 生成（クローン直後・サービス変更後）
wails3 dev                     # 開発モード
wails3 build                   # ビルド
```

`frontend/bindings/` は自動生成コードのため Git 管理外です。

### 機能

- **Open Directory** — `list.tsv` を読み込み、ファイルシステムと自動照合（リネームはハッシュで追跡し、文字起こし済みの値を引き継ぐ）
- **Refresh** — ファイルの追加・削除・リネームを再取り込み。新規・欠落の件数をツールバーに表示。欠落ファイルがある場合は自動保存されず、次に保存するまで TSV に記録が残る
- **自動保存** — テキスト編集・お気に入り・文字起こし結果は操作ごとに保存される（Save ボタンは手動保存用に残置）
- **Movie Split** — 右パネルから MP4 等の動画を選び、台詞区間を WAV として切り出す（whisper の設定は Whisper Settings のものを使用）。完了後はそのディレクトリを自動で開く
- **Rename Files** — 文字起こしテキストを元に `00001_テキスト.拡張子` 形式へ一括リネーム（拡張子は元のまま。誤操作防止のため2度押しで確定。Windows で使えない文字は `_` に置換）
- whisper.cpp による一括／個別の自動文字起こし、連続入力モード（ループ再生）、自動再生、検索フィルタ・ソート・お気に入り

### 自動文字起こしに必要なもの（whisper.cpp）

パスはアプリ内の Transcribe パネルで指定します。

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

## ツール群（_cmd）

`_cmd` 直下の main 群は単体実行するツール集です。同一ディレクトリに複数の `main()` が同居しているため、パッケージとしてビルドせず `go run <ファイル名>` で個別に実行します。

| ファイル | 役割 | 実行例 |
|----------|------|--------|
| `_cmd/mp4split.go` | MP4 等の動画から台詞のある区間だけを WAV として切り出し、`list.tsv` を出力する | `go run _cmd/mp4split.go -m <model.bin> <動画ファイル>` |

### mp4split の出力

`-o` を省略した場合、入力した動画と同じ場所に `<動画名>_wav` ディレクトリを作成し、その中に以下を出力します。

```
sample.mp4
sample_wav/
  000002112_おはようございます。.wav
  000010570_ちょっと待って。.wav
  list.tsv
```

ファイル名の接頭辞は動画内での開始位置で、`HHMMSSmmm`（時・分・秒・ミリ秒）の9桁です。`000002112` なら 0時0分2秒112。辞書順と時系列が一致し、どこが抜けているかも分かります。従来どおりの連番にする場合は `-seq` を付けてください。

無音や BGM だけの区間に対して直前の台詞がそのまま繰り返されることがあるため、既定で whisper へ `-mc 0` を渡し、直前の認識結果を次の窓へ引き継がないようにしています（`-keep-context` で従来動作）。それでも直前と同一のテキストが並ぶ場合は警告を表示し、`-dedup` を付けると取り除きます。

実行中は「音声の取り出し」「文字起こし（whisper の進捗率）」「無音検出」の各段階が表示されます。実行時の `output:` 行に出力先の絶対パスが表示されます。`-n`（ドライラン）では検出結果を表示するだけで何も書き出しません。whisper と ffmpeg のログは `-v` を付けたときのみ表示されます。

## パッケージ構成

- `audio/` — TSV リストファイル管理（`ListFile` / `Transcription`）。SHA-256 ハッシュでファイルを識別しリネームを追跡
- `transcribe/` — whisper.cpp 連携（OGG→WAV 変換・実行・結果取得）。動画からの台詞区間検出・切り出しも担当
- `split/` — 動画から台詞区間を切り出し、`list.tsv` 付きのディレクトリとして書き出す（CLI・アプリ共通）
- `_cmd/mockrock/` — Wails v3 アプリ本体（独立モジュール、上記パッケージを利用）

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
旧形式（5カラム以下、旧 transcribe コマンドのヘッダー付き3カラム）もそのまま読み込め、保存時に新形式へ移行されます。
