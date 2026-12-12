---
name: mockrock-tts
description: >
  mockrock の音声作成（TTS）機能の概要と実装地図。Irodori-TTS（Gradio）サーバとの通信、
  uv 経由のサーバ起動・停止とログ収集、人物（Person）と参照音声の管理（UUID v7・ハッシュによる
  リネーム追跡）、生成結果の一覧（list.tsv）への追加・ごみ箱への削除、TTS 画面（ツールバーの TTS タブ）の
  React 構成を扱う。mockrock の TTS / 音声作成 / Irodori / 人物 / 参照音声 / VoiceService /
  VoiceView / tts パッケージに触れる作業、生成速度の調査、Gradio の引数変更への追従を行うときは
  必ずこの Skill を参照すること。
---

# mockrock TTS（音声作成）

mockrock に後付けした音声合成機能。ツールバーの **TTS** タブの画面から、
mockrock 側で管理する「人物」を選び、テキストとキャプションを指定して
[Irodori-TTS](https://github.com/Aratako/Irodori-TTS) の Gradio サーバに音声を作らせる。
作った音声は試聴し、必要なものを開いている一覧（`list.tsv`）へ追加する。

コード上の名前は `voice`（`VoiceService` / `VoiceView` / `voice-*` イベント）、画面表示は `TTS`。

## 前提

- Irodori-TTS の **VoiceDesign 版 Gradio アプリ** `gradio_app_voicedesign.py`（既定 `127.0.0.1:7861`）
- モデル `Aratako/Irodori-TTS-v4.1-Small`、`cuda` / `fp32` 固定で呼んでいる
- サーバは mockrock から起動してもよいし、別途起動済みのものに接続してもよい（Running (external)）
- Irodori-TTS の用意は 2 通り（設定 `voice.managed`）。詳細は [references/server-process.md](references/server-process.md)
  - **managed**（新規の既定）: ⚙ の **準備** で mockrock が `%LOCALAPPDATA%\mockrock\tts` に一式を用意する
    （`tts/install.go`。Irodori-TTS はタグ v4 に固定。main は v5 で互換が無い）
  - **手動**: 自分で用意したディレクトリと uv を指定する。`Documents\Irodori-TTS` があればこちらが既定
- ユーザ環境は手動（Irodori-TTS は `%USERPROFILE%\Documents\Irodori-TTS`、uv は winget 版
  `%LOCALAPPDATA%\Microsoft\WinGet\Packages\astral-sh.uv_*\uv.exe`、PATH には無いことがある）

## 全体像

```
[VoiceView (React)] ──bindings──> [VoiceService (Go)] ──> tts.Client ──HTTP──> Irodori-TTS (Gradio)
      │                                     │                                  ▲
      │  PersonDialog / ServerDialog        ├─> tts.PersonStore (settings.json)  │
      │  RefPicker（一覧から参照音声）      ├─> tts.Server ──uv run──────────────┘
      │                                     │     （Job Object で子孫ごと管理）
      └─ FileService.AddFile ────────────── └─> FileService（一覧・配信許可・Rename 通知）
```

## ファイル地図

| 場所 | 役割 |
|------|------|
| `tts/client.go` | Gradio API クライアント（生成・参照音声アップロード・WAV 取得・Ping・キャッシュ破棄）、`ServerURL`、`Model` / `Device` / `Precision` |
| `tts/person.go` | `Person` / `RefWav`（旧形式の読み込み）/ `PersonStore`（JSON・UUID v7・パス置換） |
| `tts/gpu*.go` | `Watch`（生成中に、サーバのメモリのあふれ・他のプロセスの GPU / CPU 使用を判定。Windows のみ）、`MemorySummary`（ログ用）、`LookupProcess`（サーバ画面の表示用） |
| `tts/server.go` | `uv run` / `uv sync` の起動・停止、ログ収集（`Log` で mockrock からの行も足せる）、起動完了検出、uv の探索 |
| `tts/install.go` | managed の環境（`Install`）: 取得する版の固定、準備（`Server.Setup`）、取得・展開、`setup.json` |
| `tts/proc_windows.go` / `proc_other.go` | 子孫プロセスをまとめて殺す仕組み（Job Object / プロセスグループ） |
| `_cmd/mockrock/voice_service.go` | Wails サービス。設定（settings.json の voice）、人物 CRUD、生成、削除、サーバ操作 |
| `_cmd/mockrock/refwav.go` | 参照音声のハッシュ補完・引き当て直し・Rename Files の反映 |
| `_cmd/mockrock/trash_*.go` | ごみ箱へ移す（Windows は `SHFileOperationW`） |
| `_cmd/mockrock/file_service.go` | `AddFile`（一覧へ追加）、`mediaURL`（配信許可）、`pathByHash`、`onRenamed` |
| `audio/file.go` | `ListFile.Add`（コピー・重複拒否・連番） |
| `frontend/src/components/VoiceView.tsx` | TTS 画面本体（人物選択・入力・サーバ操作・生成結果） |
| `frontend/src/components/{PersonDialog,ServerDialog,RefPicker,Modal}.tsx` | ダイアログ群（ServerDialog は状態・サーバの情報・コンソールのみ） |
| `frontend/src/components/EmojiPalette.tsx` | Text に入れる絵文字（Irodori-TTS の演技・効果音の指示）のパレット |
| `frontend/src/components/ServerState.tsx` | サーバ状態のバッジ（入力欄の下と ServerDialog の見出しで共有） |
| `frontend/src/components/SettingsDialog.tsx` | アプリ全体の設定（⚙）。TTS のサーバ設定（voice）もここ |
| `frontend/src/components/{useServer.ts,useSetup.ts,voice.ts}` | サーバ状態・準備の状態の購読、共有型 |
| `frontend/src/volume.tsx` | アプリ全体のマスタ音量（TTS の再生も従う） |

## 保存データ（`%APPDATA%\mockrock\`）

設定はアプリ全体で `settings.json` の 1 ファイル（`_cmd/mockrock/settings.go`）。TTS が使うのは次のセクション。
以前の `persons.json` / `voice.json` は、`settings.json` が無いときに取り込んで `.bak` に改名する。

| 場所 | 内容 |
|----------|------|
| `settings.json` の `persons` | 人物の配列。`refWavs` は `{path, hash, size}`（旧形式はパス文字列で、読み込み時に変換・起動時にハッシュ補完） |
| `settings.json` の `voice` | `host` / `port` / `outDir` / `managed` / `serverDir` / `uv` / `syncExtra` / `autoRelease` / `autoReleaseMinutes`（既定 ON・30 分）。変更時のみ書き込む（初回は存在しない） |
| `voices\` | 生成した WAV の既定の出力先。`YYYYMMDD_HHMMSSmmm_人物_台詞.wav` |

ブラウザ側 `localStorage`: `mockrock.volume`（マスタ音量）、`mockrock.voice.person`（選択中の人物）。

## Go ↔ フロントの契約

- `VoiceService` の公開メソッド: `GetConfig` `SetConfig` `CheckServer` `ListPersons` `SavePerson`
  `DeletePerson` `Generate` `StopGenerate` `IsRunning` `DeleteVoice` `ClearCache` `StartServer` `StopServer`
  `SyncServer` `GetServerStatus` `GetServerInfo` `GetServerLog` `GetSetupStatus` `Setup` `CancelSetup` `Select*`（ダイアログ）
- イベント

| イベント | 発生元 | 内容 |
|----------|--------|------|
| `voice-complete` | 生成終了 | `{result: {path,url,seedUsed,caption,warnings,elapsedMs}}` または `{error}` |
| `voice-warning` | 生成を遅くしているものを見つけた（種類ごとに 1 回の生成で最大 1 回） | `{kind: spill/gpu/cpu, process, memory}`（memory は spill のとき process が持つ VRAM） |
| `voice-server-log` | サーバ出力1行 | 文字列 |
| `voice-server-state` | 状態変化 | `{state, error}`（stopped/syncing/starting/running/stopping） |
| `persons-changed` | 参照音声のパス更新 | なし（フロントは `ListPersons` し直す） |
| `list-changed` | 一覧へ追加 | なし（App が `GetFiles` し直す） |

Go 側の公開メソッドはすべて bindings になる。内部用は小文字にすること（`applyRenames` など）。

## 守っていること

- **一覧のデータを壊さない**: `AddFile` は `LostFiles` がある間は保存しない（`Refresh` と同じ規則）。
  削除（`DeleteVoice`）は **このセッションで生成したファイルだけ**、しかもごみ箱へ移すだけ。一覧へはコピーで追加するので、カード削除で一覧側は消えない
- **サーバを孤児にしない**: uv → python → python と子孫ができる。uv の PID だけ殺すと残るので Job Object（`KILL_ON_JOB_CLOSE`）でまとめて扱い、mockrock 終了時（`ServiceShutdown`）・異常終了時も消える
- **使っていないサーバを持ち続けない**: 自動解放（⚙ の Auto release、既定 ON・30 分）。最後に **Generate を押した時刻**から
  数えて、このアプリから起動した running のサーバを Stop する（external は止められないので何もしない）。生成中なら終わるまで待つ。
  設定を変えると最後の Generate から数え直し、サーバが止まると数えるのをやめる（次に起動したサーバは Generate するまで止めない）。
  止めたときはコンソールに `[mockrock] auto release: …` を出す
- **ポート衝突を避ける**: 既に応答するサーバがあれば Start しない（external として使う）
- **人物のパスが古くならない**: Rename Files の対応表で置換し、外部でのリネーム・移動は生成時にハッシュで探し直す
- **GPU が足りないときは CPU に落ちない**: `cuda` 指定で CUDA が無ければ Irodori-TTS がエラーを返す。
  遅くなるのは、他のアプリ（軽いゲームでも）が VRAM を使い、NVIDIA ドライバがサーバの分を
  メインメモリに置いたとき（Sysmem Fallback。エラーにならず、実測で 17 秒 → 36〜90 秒）。
  サーバ起動後にゲームを始めても、ゲーム中にサーバを起動しても起きる。**他のアプリを終了しても戻らない**
  （PyTorch が確保したメモリを持ち続けるため）。サーバの再起動か、入力欄の下の **Clear cache**
  （`_clear_runtime_cache` でモデルを破棄 → 次の生成で読み直し）で戻る。実測: 19.5 秒 → 読み直し 8.8 秒 → 2.5 秒。
  VRAM 全体の使用率は満杯の手前（87〜95%）で行き来するので目安にならない。
  他のアプリ（Blender など）も VRAM を使うので、普段の使い方（参照音声あり）でも共有メモリは約 1GB ある
- **あふれの判定**: 生成中 2 秒ごとに、設定のポートで待ち受けているプロセス（`GetExtendedTcpTable`）の
  `\GPU Process Memory(pid_*)\{Dedicated,Shared} Usage`（PDH）を読み、共有 ÷（専用＋共有）が
  22% 以上なら普段よりあふれているとみなす。実測: 普段 16〜19%（約 20 秒）、ゲーム中 24〜35%（36〜90 秒）。
  合計は参照音声などで変わるので絶対量ではなく割合で見る（参照なしの短い台詞だと共有は約 80MB まで減る）。
  比べる相手を持たない（過去の最大値などを覚える方式は、覚えた値自体があふれた状態のことがあり不可）。
  モデルが無いとき（Clear cache 直後。専用 約 200MB に対し共有 約 80MB で約 30%）と読み込み中は
  割合が大きく出るので、専用＋共有が 1GB 未満のときと、専用メモリが前回（2 秒前）から 64MB 超
  変わったときは判定しない（`Watch` は生成ごとに作り直す）。external のサーバにも効く
- **他のプロセスとの取り合い**: GPU は時分割で共有されるので、他のプロセスが GPU を使い続けると
  あふれが無くても極端に遅くなる（実測: 普段 約 10 秒 → Blender の Cycles GPU レンダリング中 800 秒）。
  同じクエリを開いたまま 2 秒ごとに `\GPU Engine(*)\Utilization Percentage`（engtype が 3D / compute / cuda。
  CUDA / OptiX も 3D に出る。大文字小文字は環境で違うので小文字化して比べる）と
  `\Processor(_Total)\% Processor Time`・`\Process(*)\{% Processor Time,ID Process}` を読む。
  サーバ以外の 1 プロセスが、サーバと同じ GPU（LUID）を 50% 以上 → `gpu`、CPU 全体が 90% 以上 → `cpu`。
  一瞬の負荷（ビューポートの再描画など）を除くため 2 回続いたときだけ。原因のプロセス名も出す。
  Cycles の GPU レンダリング中の Blender は CPU を約 4% しか使わない（CPU では検出できない）
- **Clear cache しても戻らないとき**: VRAM は先に確保した側が持ち続けるので、他のアプリが VRAM を
  持ったままだと、読み直したモデルがまたあふれる（注意は正しい）。実例: Blender の 3D ビューポートが
  Rendered だと Cycles がシーンを VRAM に載せたまま（1.4GB）で、GPU 全体 7.8 / 8.2GB。Blender を 1 つ閉じても
  戻らず、ビューポートを Solid にしてから Clear cache で戻った（その後 Rendered に戻してもサーバは VRAM に残る）。
  そのため spill の注意には、サーバと同じ GPU の VRAM を最も持っている他のアプリ（同名は合計、256MB 以上、
  dwm・csrss は除く。dwm のカウンタは実際より大きく出る）を載せ、それを空けてから Clear cache するよう伝える。
  保護されたプロセス（dwm など）は OpenProcess できないので、名前はプロセスのスナップショットから引く
- **遅かった理由をログに残す**: 生成ごとに `[mockrock] generate …`（サーバのメモリと最大の割合、他のプロセスの
  GPU / CPU の最大）、警告時に `[mockrock] warning …`、Clear cache で破棄前後のメモリを
  サーバのコンソール（ServerDialog）に出す（`Server.Log`）。あふれが戻らないときはここを見る
- UI には操作説明を書かない（ユーザ規約）。補足はツールチップ（`title`）に留める

## 詳細

- [references/irodori-api.md](references/irodori-api.md) — Gradio API の呼び方、引数順、ログの読み方、速度の計測結果（bf16・ステップ数）
- [references/server-process.md](references/server-process.md) — サーバの起動・停止・状態遷移・ログ収集、Windows の注意点
- [references/persons-and-refs.md](references/persons-and-refs.md) — 人物・参照音声のデータとリネーム追跡、一覧への追加・削除
- [references/ui.md](references/ui.md) — TTS 画面の構成、ダイアログ、マスタ音量

## 動作確認のしかた

- ライブラリ: `go vet ./tts ./audio`、アプリ: `cd _cmd/mockrock && go vet . && wails3 generate bindings -ts && (cd frontend && npx tsc --noEmit -p .)`
- 実機: `wails3 build` → `bin/mockrock.exe`。**再ビルドで mockrock を落とすと起動中のサーバも止まる**ので、TTS 画面の入力欄の下の Start で起動し直す
- サーバだけ試すなら別ポート（例 7862）で `tts.Server` を起動するスクラッチプログラムを作ると、ユーザのサーバと衝突しない
- テストファイルはリポジトリに置かない方針。必要なら一時的な `_test.go` を作って実行後に消す

## 未対応・次の候補

- 精度（fp32 / bf16）の選択。bf16 で `sample_rf` が約 4 割短くなった（音質は未確認）
- Num Steps の指定（既定 40。20 で約半分の時間）
- 起動後のモデル先読み（`/_describe_runtime` を呼ぶ）。初回だけ約 8 秒かかる
- 生成履歴はアプリを閉じると消える（永続化していない。タブの切り替えでは消えない）
