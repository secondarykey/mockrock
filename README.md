# Mockrock

音声ファイル（OGG/Vorbis・WAV）を文字起こしするデスクトップアプリです。
動画から台詞のある区間だけを WAV として切り出す機能も備えています。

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

### ローカルデプロイ

ビルド成果物（`bin/`）を普段使うディレクトリへコピーする `local:deploy` タスクを用意できます。コピー先は環境ごとに異なるため、`_cmd/mockrock/Taskfile.local.yml` は Git 管理外です。各自で次の内容で作成してください。

```yaml
version: '3'

vars:
  DEPLOY_DEST: '{{.DEPLOY_DEST | default "D:/Program Files/mockrock"}}'
  # build-info と wails3 build が書き換える Git 管理下のファイル（_cmd/mockrock からの相対パス）
  BUILD_INFO_FILES: >-
    version
    build/config.yml
    build/darwin/Info.plist
    build/darwin/Info.dev.plist
    build/darwin/icons.icns
    build/linux/desktop
    build/linux/nfpm/nfpm.yaml
    build/windows/info.json
    build/windows/icon.ico
    build/windows/nsis/wails_tools.nsh
    build/windows/wails.exe.manifest
    frontend/package.json
    frontend/package-lock.json

tasks:
  deploy:
    desc: Deploy built files locally.
    cmds:
      # 起動中の exe は上書きできないので先に終了させる。
      # 未起動時は Get-Process が失敗し powershell.exe が exit 1 を返すので
      # ignore_error で無視する（起動していないのは正常な状態）。
      - cmd: powershell -Command "Get-Process mockrock -ErrorAction SilentlyContinue | Stop-Process -Force"
        ignore_error: true
      - task: bump-version
      # CI でビルドしないので、バージョンやアプリ情報はここで反映してから焼き込む
      - task: build-info
      - wails3 build
      # ビルドが通ってからコミットする（build 中の npm install が package-lock.json を揃えるので、それも含める）
      - task: commit-build-info
      - task: tag-version
      - powershell -Command "New-Item -ItemType Directory -Force -Path '{{.DEPLOY_DEST}}' | Out-Null"
      - powershell -Command "Copy-Item -Path bin/* -Destination '{{.DEPLOY_DEST}}' -Recurse -Force"

  build-info:
    desc: Propagate version and app info to the build assets.
    cmds:
      - task: sync-version
      # -name / -binaryname は config.yml から読まれず、省略すると空で展開される。
      # -binaryname は Taskfile.yml の APP_NAME と一致させる。
      - wails3 update build-assets -name "{{.APP_NAME}}" -binaryname "{{.APP_NAME}}" -config build/config.yml -dir build

  # version ファイル（唯一の正）を config.yml / package.json に反映する。
  # version.go はリポジトリルートからの相対パスで書かれている。
  sync-version:
    internal: true
    dir: ../..
    cmds:
      - go run _cmd/version.go

  # 現在のバージョンのタグがある（= デプロイ済みなのに version を上げていない）なら
  # patch を 1 つ上げる。タグが無ければ何も上げない。
  bump-version:
    internal: true
    dir: ../..
    cmds:
      - go run _cmd/version.go -auto

  # ビルド情報のファイルに変更があればそれだけをコミットする。
  # パスを指定した git commit はそのファイルだけを対象にするので、
  # 作業中の他の変更（ステージ済みのものも含む）は巻き込まない。変更が無ければ何もしない。
  commit-build-info:
    internal: true
    cmds:
      - |
        if git diff --quiet HEAD -- {{.BUILD_INFO_FILES}}; then
          echo "build info: no changes"
        else
          git commit -m "chore: Mockrock $(< version) のビルド情報を反映する" -m "Glory to mankind." -- {{.BUILD_INFO_FILES}}
        fi

  # ビルドした HEAD に v + バージョンのタグを打つ。
  # 同じバージョンで再 deploy したときは、最初に打ったタグを動かさない。
  tag-version:
    internal: true
    cmds:
      - |
        tag="v$(< version)"
        if git rev-parse -q --verify "refs/tags/$tag" >/dev/null; then
          echo "tag $tag already exists at $(git rev-parse --short "$tag^{commit}")"
        else
          git tag "$tag" && echo "tagged $tag at $(git rev-parse --short HEAD)"
        fi
```

```
wails3 task local:deploy                          # 既定のコピー先へ
wails3 task local:deploy DEPLOY_DEST="D:/tmp/app" # コピー先を指定
wails3 task local:build-info                      # ビルド情報の反映だけ行う
```

`local:deploy` は最初に、現在のバージョンのタグ（`v` + `version` の値）がすでにあるかを見ます。あれば、そのバージョンはデプロイ済みで `version` が更新されていないので、パッチバージョンを 1 つ上げます（例 `0.2.5` → `0.2.6`）。上げた先のタグもすでにある場合は、`version` とタグがずれているので止まります。`version` を手で直してください。

続けてビルドの前に `_cmd/mockrock/version` の値を `build/config.yml`・`frontend/package.json` に反映し、`build/config.yml` の `info:`（アプリ名・バージョン・著作権など）を各 OS のビルドアセットへ展開します。ビルドが通ったら、変わったビルド情報のファイルだけを `chore: Mockrock x.y.z のビルド情報を反映する` としてコミットします（他の作業中の変更は巻き込みません。変更が無ければコミットしません）。続けて HEAD に `v` + バージョンのタグ（例 `v0.2.3`）を打ちます。同じタグがすでにあれば動かしません。push はしません。パッチ以外（マイナー・メジャー）を上げるときは `go run _cmd/version.go -bump` などで `version` を書き換えてから deploy してください。そのバージョンのタグはまだ無いので、自動では上がりません。

ファイルが無い環境では `local:deploy` が現れないだけで、他のタスクには影響しません（`optional: true` な include）。

### 機能

上のツールバーは **TTS** の切り替え、音量、⚙（設定）だけ。その他の操作は機能ごとの場所に置いています。

- **一覧の上** — Open Directory、Movie Import、Refresh、開いているディレクトリ、Search
- **一覧の下** — Rename Files、Delete、Save
- **プレイヤーの下** — Auto Play、Continuous Input
- **右パネル** — 文字起こし（Transcribe）

- **Open Directory** — `list.tsv` を読み込み、ファイルシステムと自動照合（リネームはハッシュで追跡し、文字起こし済みの値を引き継ぐ）
- **Refresh** — ファイルの追加・削除・リネームを再取り込み。新規・欠落の件数を一覧の上に表示。欠落ファイルがある場合は自動保存されず、次に保存するまで TSV に記録が残る
- **自動保存** — テキスト編集・お気に入り・文字起こし結果・ファイル名の変更は操作ごとに保存される。ただし欠落ファイルがある間は、保存すると欠落分の記録が消えるため保存せずに溜める
- **Save** — 欠落ファイルがある間だけ押せて、目立つ色になる。押すと今の一覧で保存し、欠落ファイルの記録を手放す。溜めた編集があるままウィンドウを閉じる・別のディレクトリを開く（動画の取り込み後を含む）と、保存して続けるか・保存せずに続けるか・キャンセルかを確認する
- **Movie Import** — 動画から台詞区間を WAV として切り出して取り込む。ダイアログで動画と出力先を選び、完了するとダイアログを閉じて出力先を Open Directory と同じように開く（詳細は「[動画からの台詞切り出し](#動画からの台詞切り出し)」）
- **Rename Files** — 文字起こしテキストを元に `00001_テキスト.拡張子` 形式へ一括リネーム（拡張子は元のまま。誤操作防止のため2度押しで確定。Windows で使えない文字は `_` に置換）
- **Delete** — 選んでいるファイルをごみ箱へ移し、一覧から外す（2度押しで確定。一括文字起こしの実行中は押せない。ごみ箱から戻すと新規のファイルとして一覧に戻り、テキストやお気に入りは引き継がない）。続けて並び順で次の行を選ぶ
- **TTS** — Irodori-TTS で人物ごとに音声を作成する（詳細は「[音声作成](#音声作成irodori-tts)」）
- **設定（⚙）** — ツールバー右端。**全般**（表示言語・配色）・**文字起こし**（whisper.cpp）・**動画の取り込み**（ffmpeg）・**音声作成**（サーバ）のタブに分かれる。一度決めれば変えないものなので普段は画面に出さない。文字起こし・動画の取り込み・音声作成の準備が済んでいないときは、そのタブで開く（⚙ からは前に開いていたタブ）
- **表示言語** — 英語・日本語。既定は「システムに合わせる」（Windows の表示言語。どちらでもなければ英語）。⚙ の「全般」で切り替えるとすぐに反映される
- **配色** — ライト・ダーク。既定は「システムに合わせる」（Windows のアプリのモード。起動中に Windows 側を切り替えても追従する）。⚙ の「全般」で切り替えるとすぐに反映される
- **マスタ音量** — ツールバー右側の音量がアプリ内のすべての再生（一覧・音声作成の履歴・参照音声の試聴）に効く。各プレイヤーで変えてもマスタに反映され、次回起動時も保持される
- whisper.cpp による一括／個別の自動文字起こし、連続入力モード（ループ再生）、自動再生、検索フィルタ・ソート・お気に入り

### 外部ツール

文字起こし（whisper.cpp とモデル）と Movie Import（ffmpeg）に使うツールは、ツールバーの ⚙ から開く **Settings** の「文字起こし」で「Mockrock で用意する」か「自分で用意したものを使う」かを選びます。初めて使うときは前者が既定で、以前から設定していれば後者のままです。準備が済んでいない（自分で用意したものなら、指定した whisper-cli・モデル・ffmpeg が見つからない）ときは、文字起こしのボタンと Movie Import の Import の横に「未準備」と出て、押すと Settings が開きます。Settings では足りないもののあるタブに印が付き、足りない欄が強調されます。

#### Mockrock で用意する

**準備** を押すと、次のものを `%LOCALAPPDATA%\mockrock\tools` に取得します（版は Mockrock ごとに固定。合わせて約 3 GB、取得中は一時的にさらに約 0.7 GB）。

- whisper.cpp（NVIDIA の GPU があれば CUDA 版、無ければ CPU 版）
- モデル `ggml-large-v3-turbo.bin`
- ffmpeg（gyan.dev の essentials ビルドの `ffmpeg.exe`）

進み具合は設定画面に出ます。途中で止めても、次は取得の途中から続けます。Mockrock の更新で取得する版が変わると「更新があります」と出て、**更新** で入れ替わります。消すときは `%LOCALAPPDATA%\mockrock\tools` を消します（ほかの場所には書きません）。

#### 自分で用意したものを使う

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

### 設定ファイル

アプリの設定はすべて `%APPDATA%\mockrock\settings.json` の 1 ファイルに保存します。

| セクション | 内容 |
|------------|------|
| `ui` | 表示言語・配色（どちらも空ならシステムに合わせる） |
| `transcribe` | ツールを Mockrock で用意するか（`managed`）、whisper.cpp の CLI・モデル・言語 |
| `split` | ffmpeg と Movie Import のオプション |
| `voice` | 音声作成のサーバ設定・出力先 |
| `persons` | 音声作成の人物 |

以前のバージョンの `persons.json` / `voice.json` は、`settings.json` が無いときに一度だけ取り込み、`.bak` に改名して残します。音量と TTS で選択中の人物だけは画面側（WebView の localStorage）に保存しています。

## ツール群（_cmd）

`_cmd` 直下の main 群は単体実行するツール集です。同一ディレクトリに複数の `main()` が同居しているため、パッケージとしてビルドせず `go run <ファイル名>` で個別に実行します。

| ファイル | 役割 | 実行例 |
|----------|------|--------|
| `_cmd/mp4split.go` | MP4 等の動画から台詞のある区間だけを WAV として切り出し、`list.tsv` を出力する（下記「動画からの台詞切り出し」参照） | `go run _cmd/mp4split.go -m <model.bin> <動画ファイル>` |

## 動画からの台詞切り出し

動画の音声を ffmpeg で取り出し、whisper のタイムスタンプ付き結果から台詞区間を検出して、区間ごとに WAV を書き出します。あわせて `list.tsv` も出力するため、そのままアプリで開けます。

アプリの **Movie Import**（一覧の上）と CLI の `_cmd/mp4split.go` は同じ処理（`split` パッケージ）を使うので、結果は同一です。

### 出力

出力先を省略した場合、入力した動画と同じ場所に `<動画名>_wav` ディレクトリを作成します。

```
sample.mp4
sample_wav/
  000002112_おはようございます。.wav
  000010570_ちょっと待って。.wav
  list.tsv
```

ファイル名の接頭辞は**動画内での発話開始位置**で、`HHMMSSmmm`（時・分・秒・ミリ秒）の9桁です。`000002112` なら 0時0分2秒112。辞書順と時系列が一致するため、一覧の並びがそのまま時系列になり、抜けにも気付きやすくなります。連番にする場合は CLI の `-seq`、UI の Sequential numbering を使います。

余白（padding、既定 0.1 秒）は切り出し時に前後へ足します。ファイル名の時刻は余白を含まない発話開始位置なので、その時刻で動画を頭出しすれば台詞の先頭に合います。

**出力先に前回の結果が残っているとエラーになります。** 連番・位置のどちらであっても、複数回の実行が混ざると `list.tsv` が上書きされて対応が取れなくなるためです。置き換える場合は CLI の `-f`、UI は確認ダイアログで許可してください。

### 同じ台詞が繰り返される場合

whisper は既定で直前の認識結果を次の窓へ引き継ぐため、無音や BGM だけの区間で直前の台詞をそのまま出力することがあります。これを抑えるため、既定で whisper へ `-mc 0` を渡しています（CLI の `-keep-context` で従来動作）。

それでも直前と同一のテキストが並ぶ場合は警告を表示します。CLI の `-dedup` / UI の Drop repeated text で取り除けます。効かない場合は whisper 側の VAD（`-vad <silero モデル>`）を試してください。

### CLI（mp4split）

```
go run _cmd/mp4split.go -m <model.bin> [options] <動画ファイル>
```

| オプション | 既定 | 説明 |
|------------|------|------|
| `-m` | （必須） | GGML モデルのパス |
| `-whisper` | `whisper-cli` | whisper-cli の実行パス |
| `-ffmpeg` | `ffmpeg` | ffmpeg の実行パス |
| `-l` | `ja` | 言語 |
| `-o` | `<動画名>_wav` | 出力先ディレクトリ |
| `-n` | off | 検出結果を表示するだけで書き出さない |
| `-f` | off | 出力先に残っている前回の出力を削除してから書き出す |
| `-pad` | `0.1` | 各区間の前後に足す余白（秒） |
| `-min` | `0.2` | これより短い区間を捨てる（秒） |
| `-gap` | `0` | 間隔がこれ以下の隣接区間を結合（秒、0 で結合しない） |
| `-trim` | on | 区間の前後の無音を内側へ詰める |
| `-noise` / `-silence` | `-40` / `0.3` | 無音とみなす音量（dB）と最短の長さ（秒） |
| `-seq` | off | ファイル名の接頭辞を連番にする |
| `-dedup` | off | 直前と同一テキストの区間を捨てる |
| `-keep-context` | off | whisper に文脈を引き継がせる（従来動作） |
| `-vad` | なし | VAD モデルを指定して whisper の VAD を有効化 |
| `-sns` | off | 非発話トークンを抑制する |
| `-v` | off | whisper と ffmpeg のログを表示する |

実行中は「音声の取り出し」「文字起こし（whisper の進捗率）」「無音検出」「書き出し」の各段階が表示されます。出力先の絶対パスは開始時の `output:` 行と終了時に表示されます。

## 音声作成（Irodori-TTS）

ツールバーの **TTS** タブの画面（もう一方の **List** タブが一覧画面）。タブを切り替えても生成結果は残る。[Irodori-TTS](https://github.com/Aratako/Irodori-TTS) の Gradio サーバを使います。

> **声の扱いについて** — 参照音声を指定すると、その声に似せた音声を作れます。本人の同意なく実在の人（声優・著名人を含む）の声を複製したり、その人になりすましたりする目的で使わないでください。人を欺く目的の音声（ディープフェイク）も作らないでください。これは Irodori-TTS のモデルカードの「Ethical Restrictions」に沿ったものです。作った音声の使い方の責任は、使う人にあります。

画面は入力（左）と生成結果（右）だけで、人物とサーバの詳細はダイアログで扱います。サーバの設定はツールバーの ⚙（Settings）で行います。

- **入力欄の上** — 人物の選択、**Persons...**（人物の管理）
- **入力欄の下** — サーバの状態、コンソールのアイコン（サーバ画面）、**Clear cache**、右端に Start / Stop
  - **Clear cache** — サーバに読み込み済みのモデルを破棄させる（サーバに接続できるときだけ表示）。次の生成で読み込み直すため、その 1 回は約 8 秒長くかかる。破棄の前後のサーバの GPU メモリはサーバ画面のコンソールに残る
- **生成** — テキストと今回の演技指示（キャプション）を入れて **Generate**（Ctrl+Enter。サーバが応答するまでは押せない）。サーバへ送るキャプションは「人物のキャプション + 改行 + 今回のキャプション」。生成中は **Cancel** で待つのをやめる（サーバ側の処理は止まらない）。結果は右に積まれ、最新のものが自動で再生される。カードには生成にかかった時間を表示する
  - **負荷の注意**（Windows のみ）— 生成を遅くしているものを見つけたら、生成中の表示と結果カードに注意を出す
    - **GPU memory low** — GPU を使う他のアプリ（ゲーム・Blender など）で VRAM が足りなくなると、NVIDIA ドライバがモデルの一部をメインメモリに置き、エラーにならないまま生成が何倍も遅くなる（CPU に切り替わるわけではない）。VRAM を多く持っている他のアプリが分かれば、その名前と量も出す。そのアプリを終了しても自然には戻らないので、VRAM を空けてから **Clear cache** する。VRAM を持ったまま Clear cache しても、読み直したモデルがまたあふれる（例: Blender の 3D ビューポートが Rendered のままだと約 1.4GB を持ち続ける。Solid にしてから Clear cache すると戻る）
    - **GPU busy** — 他のアプリが GPU を使い続けている（Blender の GPU レンダリングなど）。GPU は取り合いになるので、終わるまで極端に遅くなる（実測 約 10 秒 → 800 秒）
    - **CPU busy** — CPU が使い切られている
    - 生成ごとに、サーバのメモリと他のアプリの GPU / CPU の使用状況をサーバ画面のコンソールに 1 行残す（`[mockrock] generate …`）。遅かった理由を後から確かめられる
  - **Add to list** — Mockrock で開いている一覧のディレクトリへコピーし、生成したテキストを文字起こしとして `list.tsv` に登録する。同じ内容のファイルは重複登録しない。同名ファイルがあれば `_2` などを付ける
  - **×** — カードを消し、音声ファイルはごみ箱へ移す（このセッションで作成したものに限る。一覧へ追加したコピーは消えない）
- **人物（Persons...）** — 名前・声質のキャプション・シード・参照音声を持つ。ID は UUID v7。Irodori-TTS には話者を登録・命名する API が無いため、人物はすべて Mockrock 側で管理する（設定ファイルの `persons`）
  - **シード** — 空ならランダム。生成結果の **Keep seed** でそのとき使われたシードを人物に固定でき、同じ声を再現しやすくなる
  - **参照音声** — 指定するとその声に寄せる（生成のたびにサーバへアップロードする）。**Select...** で Mockrock で開いている一覧から（テキスト検索・お気に入り絞り込み・試聴可）、**Import...** で任意のファイルから追加する
  - 参照音声はパスと内容のハッシュ・サイズで記録する。一覧の **Rename Files** を行うと人物側のパスも自動で置き換わる。エクスプローラ等でリネーム・移動した場合も、生成時に「開いている一覧 → 元のディレクトリの list.tsv → 元のディレクトリの同サイズのファイル」の順にハッシュで探し直してパスを更新する
- **サーバ画面（コンソールのアイコン）** — サーバの状態、**Start** / **Stop** / **Sync**、サーバの情報（URL・ディレクトリ・モデル・待ち受けているプロセス・GPU メモリ）と、サーバの出力（コンソール）
- **サーバの設定（⚙ の TTS Server）** — 接続先は **Host**（既定 `127.0.0.1`）と **Port**（既定 `7861`）。起動時もそのまま `--server-name` / `--server-port` として渡すので、ポートは自由に変えられる
  - **Irodori-TTS の用意** は「Mockrock で用意する」か「自分で用意したものを使う」かを選ぶ。`Documents\Irodori-TTS` があれば後者、無ければ前者が既定
  - **Mockrock で用意する** — **準備** を押すと、Irodori-TTS（タグ v4 に固定）・uv・Python 環境・モデルを `%LOCALAPPDATA%\mockrock\tts` に用意する。PC に git が無ければ MinGit も取得する。Python や uv を自分で入れる必要は無い
    - 必要なもの: NVIDIA の GPU（無ければ準備できない）と、約 9 GB の空き（準備中は一時的にさらに約 5 GB）
    - 進み具合は設定画面、詳しい出力はサーバ画面のコンソールに出る。途中で止めても次は続きから行う
    - Mockrock の更新で取得する版が変わると「更新があります」と出て、**更新** で入れ替わる
    - 消すときは `%LOCALAPPDATA%\mockrock\tts` を消す（ほかの場所には書かない）
  - **自分で用意したものを使う** — Irodori-TTS のディレクトリを指定すると、**Start** で `uv run --no-sync python gradio_app_voicedesign.py` を起動し、**Stop** で子プロセスごと終了する。**Sync** は `uv sync --extra <Extra>`（既定 `cu128`、依存の導入・更新）。標準出力・標準エラーはサーバ画面に表示される。起動の設定（Host / Port / ディレクトリ / uv / Extra）はサーバが止まっている間だけ変えられる
  - 準備が済んでいない（自分で用意したものなら、ディレクトリに Irodori-TTS が無い・uv が見つからない）ときは **Start** の横に「未準備」と出て、押すと設定の音声作成タブが開く
  - Mockrock を終了するとサーバも終了する。別途起動済みのサーバがあればそれをそのまま使う（Running (external) 表示）
  - uv は未指定なら PATH と winget・インストーラの既定の場所から探す（欄には見つかったパスが薄い字で出る）
  - 設定は設定ファイルの `voice` に保存される
- **出力** — `YYYYMMDD_HHMMSSmmm_人物_台詞.wav`（既定 `%APPDATA%\mockrock\voices`、⚙ の TTS Server の Output で変更）

## パッケージ構成

- `audio/` — TSV リストファイル管理（`ListFile` / `Transcription`）。SHA-256 ハッシュでファイルを識別しリネームを追跡
- `transcribe/` — whisper.cpp / ffmpeg の実行（OGG→WAV 変換、文字起こし、台詞区間の検出、無音検出、区間の切り出し）と、Mockrock が用意するツールの取得（`install.go`）
- `fetch/` — 用意する環境の取得・展開の共通部分（ハッシュの確認、途中からの再開、zip の展開）
- `tts/` — Irodori-TTS（Gradio API）クライアント、人物（`Person`）の保存、uv 経由のサーバ起動・停止、生成中の負荷の検出（GPU メモリのあふれ・他のアプリの GPU / CPU 使用）
- `split/` — 上記を組み合わせて動画を WAV 群と `list.tsv` に書き出す（CLI・アプリ共通）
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

## ライセンス

Mockrock は [MIT License](LICENSE) です。

Mockrock は次のものを同梱しません。「Mockrock で用意する」を選んだときに、使う人の PC がそれぞれの配布元から取得します。使うときは、それぞれのライセンスに従ってください。

| もの | 取得元 | ライセンス |
|---|---|---|
| whisper.cpp | [ggml-org/whisper.cpp](https://github.com/ggml-org/whisper.cpp) のリリース | MIT |
| モデル `ggml-large-v3-turbo.bin` | [ggerganov/whisper.cpp](https://huggingface.co/ggerganov/whisper.cpp)（Hugging Face） | MIT |
| ffmpeg | [gyan.dev](https://www.gyan.dev/ffmpeg/builds/) の essentials ビルド | GPLv3（展開した場所に `LICENSE` を残します） |
| Irodori-TTS とそのモデル | [Aratako/Irodori-TTS](https://github.com/Aratako/Irodori-TTS)、[Aratako/Irodori-TTS-v4.1-Small](https://huggingface.co/Aratako/Irodori-TTS-v4.1-Small) | MIT（モデルには上の「声の扱いについて」の制限があります） |
| uv | [astral-sh/uv](https://github.com/astral-sh/uv) のリリース | MIT または Apache-2.0 |
| MinGit（PC に git が無いときだけ） | [git-for-windows/git](https://github.com/git-for-windows/git) のリリース | GPLv2 |

Irodori-TTS が使う Python のパッケージとモデル（PyTorch など）は、Irodori-TTS の準備のときに uv と Irodori-TTS が取得します。
