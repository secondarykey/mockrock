# 使い方

アプリの画面でできること、文字起こしと動画の取り込みに使うツールの用意、設定とリストのファイルについて。

## 機能

上のツールバーは **TTS** の切り替え、音量、⚙（設定）だけ。その他の操作は機能ごとの場所に置いています。

- **一覧の上** — Open Directory、Movie Import、Refresh、開いているディレクトリ、Search
- **一覧の下** — Rename Files、Delete、Save
- **プレイヤーの下** — Auto Play、Continuous Input
- **右パネル** — 文字起こし（Transcribe）

- **Open Directory** — `list.tsv` を読み込み、ファイルシステムと自動照合（リネームはハッシュで追跡し、文字起こし済みの値を引き継ぐ）
- **Refresh** — ファイルの追加・削除・リネームを再取り込み。新規・欠落の件数を一覧の上に表示。欠落ファイルがある場合は自動保存されず、次に保存するまで TSV に記録が残る
- **自動保存** — テキスト編集・お気に入り・文字起こし結果・ファイル名の変更は操作ごとに保存される。ただし欠落ファイルがある間は、保存すると欠落分の記録が消えるため保存せずに溜める
- **Save** — 欠落ファイルがある間だけ押せて、目立つ色になる。押すと今の一覧で保存し、欠落ファイルの記録を手放す。溜めた編集があるままウィンドウを閉じる・別のディレクトリを開く（動画の取り込み後を含む）と、保存して続けるか・保存せずに続けるか・キャンセルかを確認する
- **Movie Import** — 動画から台詞区間を WAV として切り出して取り込む。ダイアログで動画と出力先を選び、完了するとダイアログを閉じて出力先を Open Directory と同じように開く（詳細は「[動画からの台詞切り出し](movie-import.md)」）
- **Rename Files** — 文字起こしテキストを元に `00001_テキスト.拡張子` 形式へ一括リネーム（拡張子は元のまま。誤操作防止のため2度押しで確定。Windows で使えない文字は `_` に置換）
- **Delete** — 選んでいるファイルをごみ箱へ移し、一覧から外す（2度押しで確定。一括文字起こしの実行中は押せない。ごみ箱から戻すと新規のファイルとして一覧に戻り、テキストやお気に入りは引き継がない）。続けて並び順で次の行を選ぶ
- **TTS** — Irodori-TTS で人物ごとに音声を作成する（詳細は「[音声作成](tts.md)」）
- **設定（⚙）** — ツールバー右端。**全般**（表示言語・配色）・**文字起こし**（whisper.cpp）・**動画の取り込み**（ffmpeg）・**音声作成**（サーバ）のタブに分かれる。一度決めれば変えないものなので普段は画面に出さない。文字起こし・動画の取り込み・音声作成の準備が済んでいないときは、そのタブで開く（⚙ からは前に開いていたタブ）
- **表示言語** — 英語・日本語。既定は「システムに合わせる」（Windows の表示言語。どちらでもなければ英語）。⚙ の「全般」で切り替えるとすぐに反映される
- **配色** — ライト・ダーク。既定は「システムに合わせる」（Windows のアプリのモード。起動中に Windows 側を切り替えても追従する）。⚙ の「全般」で切り替えるとすぐに反映される
- **マスタ音量** — ツールバー右側の音量がアプリ内のすべての再生（一覧・音声作成の履歴・参照音声の試聴）に効く。各プレイヤーで変えてもマスタに反映され、次回起動時も保持される
- whisper.cpp による一括／個別の自動文字起こし、連続入力モード（ループ再生）、自動再生、検索フィルタ・ソート・お気に入り

## 外部ツール

文字起こし（whisper.cpp とモデル）と Movie Import（ffmpeg）に使うツールは、ツールバーの ⚙ から開く **Settings** の「文字起こし」で「Mockrock で用意する」か「自分で用意したものを使う」かを選びます。初めて使うときは前者が既定で、以前から設定していれば後者のままです。準備が済んでいない（自分で用意したものなら、指定した whisper-cli・モデル・ffmpeg が見つからない）ときは、文字起こしのボタンと Movie Import の Import の横に「未準備」と出て、押すと Settings が開きます。Settings では足りないもののあるタブに印が付き、足りない欄が強調されます。

### Mockrock で用意する

**準備** を押すと、次のものを `%LOCALAPPDATA%\mockrock\tools` に取得します（版は Mockrock ごとに固定。合わせて約 3 GB、取得中は一時的にさらに約 0.7 GB）。

- whisper.cpp（NVIDIA の GPU があれば CUDA 版、無ければ CPU 版）
- モデル `ggml-large-v3-turbo.bin`
- ffmpeg（gyan.dev の essentials ビルドの `ffmpeg.exe`）

進み具合は設定画面に出ます。途中で止めても、次は取得の途中から続けます。Mockrock の更新で取得する版が変わると「更新があります」と出て、**更新** で入れ替わります。消すときは `%LOCALAPPDATA%\mockrock\tools` を消します（ほかの場所には書きません）。

### 自分で用意したものを使う

パスは Settings で指定します（whisper.cpp の CLI・モデル・言語、ffmpeg）。一度設定すれば設定ファイル（下記）に保存され、次回以降は設定なしで動きます。

1. **whisper.cpp CLI バイナリ**
   - https://github.com/ggml-org/whisper.cpp/releases から Windows 用をダウンロード
   - `whisper-cli.exe` と `whisper.dll` を同じフォルダに配置
   - 欄を空にしておくと PATH の `whisper-cli` を使う（欄には見つかったパスが薄い字で出る）

2. **GGML モデルファイル**
   - https://huggingface.co/ggerganov/whisper.cpp/tree/main からダウンロード
   - 日本語の場合は `.en` なしの多言語版を選択

   | モデル | サイズ | 備考 |
   |--------|--------|------|
   | `ggml-base.bin` | 142 MB | お試し用 |
   | `ggml-small.bin` | 466 MB | 実用レベル |
   | `ggml-medium-q5_0.bin` | 539 MB | 精度とサイズのバランスが良い |
   | `ggml-large-v3-turbo.bin` | 1.6 GB | 最高精度 |

3. **ffmpeg**（動画の切り出しにのみ必要）
   - https://ffmpeg.org/download.html
   - 欄を空にしておくと PATH の `ffmpeg` を使う（欄には見つかったパスが薄い字で出る）

## 設定ファイル

アプリの設定はすべて `%APPDATA%\mockrock\settings.json` の 1 ファイルに保存します。

| セクション | 内容 |
|------------|------|
| `ui` | 表示言語・配色（どちらも空ならシステムに合わせる） |
| `transcribe` | ツールを Mockrock で用意するか（`managed`）、whisper.cpp の CLI・モデル・言語 |
| `split` | ffmpeg と Movie Import のオプション |
| `voice` | 音声作成のサーバ設定・出力先 |
| `persons` | 音声作成の人物 |

以前のバージョンの `persons.json` / `voice.json` は、`settings.json` が無いときに一度だけ取り込み、`.bak` に改名して残します。音量と TTS で選択中の人物だけは画面側（WebView の localStorage）に保存しています。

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

## 取得するもののライセンス

Mockrock は次のものを同梱しません。「Mockrock で用意する」を選んだときに、使う人の PC がそれぞれの配布元から取得します。使うときは、それぞれのライセンスに従ってください。

| もの | 取得元 | ライセンス |
|---|---|---|
| whisper.cpp | [ggml-org/whisper.cpp](https://github.com/ggml-org/whisper.cpp) のリリース | MIT |
| モデル `ggml-large-v3-turbo.bin` | [ggerganov/whisper.cpp](https://huggingface.co/ggerganov/whisper.cpp)（Hugging Face） | MIT |
| ffmpeg | [gyan.dev](https://www.gyan.dev/ffmpeg/builds/) の essentials ビルド | GPLv3（展開した場所に `LICENSE` を残します） |
| Irodori-TTS とそのモデル | [Aratako/Irodori-TTS](https://github.com/Aratako/Irodori-TTS)、[Aratako/Irodori-TTS-v4.1-Small](https://huggingface.co/Aratako/Irodori-TTS-v4.1-Small) | MIT（モデルには[音声作成](tts.md)の「声の扱いについて」の制限があります） |
| uv | [astral-sh/uv](https://github.com/astral-sh/uv) のリリース | MIT または Apache-2.0 |
| MinGit（PC に git が無いときだけ） | [git-for-windows/git](https://github.com/git-for-windows/git) のリリース | GPLv2 |

Irodori-TTS が使う Python のパッケージとモデル（PyTorch など）は、Irodori-TTS の準備のときに uv と Irodori-TTS が取得します。
