# サーバの起動・停止（tts.Server）

実装は `tts/server.go`、プロセス管理は `tts/proc_windows.go` / `proc_other.go`。
アプリからは `VoiceService.StartServer / StopServer / SyncServer` 経由で使う。

## 実行するコマンド

| 操作 | コマンド（作業ディレクトリは Irodori-TTS） |
|------|------------------------------------------|
| Start | `uv run --no-sync python gradio_app_voicedesign.py --server-name <host> --server-port <port>` |
| Sync | `uv sync --extra <Extra>`（既定 `cu128`。依存の導入・更新で、接続とは無関係） |

- ホスト・ポートは設定の Host / Port をそのまま渡す。接続先 URL も同じ値から `tts.ServerURL` で作る
- Start の前に `gradio_app_voicedesign.py`、Sync の前に `pyproject.toml` の存在を確認する
- Start の前に接続先へ Ping し、応答があれば起動しない（別途起動済みのサーバとポートが衝突するため）
- 環境変数 `PYTHONUNBUFFERED=1` `PYTHONIOENCODING=utf-8` `PYTHONUTF8=1` `NO_COLOR=1` を足す
  （バッファされるとログが出てこない・日本語が化ける）

## uv の探し方（`ResolveUV`）

指定があればそれ。無ければ PATH → `%LOCALAPPDATA%\Microsoft\WinGet\Links\uv.exe`
→ `%LOCALAPPDATA%\Microsoft\WinGet\Packages\astral-sh.uv_*\uv.exe` → `~/.local/bin` → `~/.cargo/bin`。
winget で入れた uv は GUI アプリや Git Bash の PATH に無いことがある。

## 状態遷移

```
stopped ──Start──> starting ──API 応答──> running
   ▲                  │                      │
   │                  └──────Stop────────> stopping ──終了──> stopped
   └──Sync──> syncing ──終了──> stopped
```

- `starting → running` は 1 秒ごとの Ping で判定（`waitReady`）。起動は約 6 秒
- 異常終了時は `voice-server-state` の `error` に理由が入る
- フロントは Go の状態に加えて、stopped でも接続先が応答すれば `external` と表示する（`useServer`）
- 自動解放（`VoiceService.armRelease` / `autoRelease`）: 最後の Generate から `autoReleaseMinutes` 分で `running → stopping`。
  タイマーは Generate・SetConfig・stopped への遷移で掛け直し、発火時にも期限を確かめ直す（掛け直しと同時に発火しても誤って止めない）

## ログ

- stdout と stderr を 1 本のパイプにまとめ、行ごとに `voice-server-log` で送る。直近 2000 行を保持（`GetServerLog`）
- `\r` も行区切りにしている（tqdm などの進捗が 1 行ずつ出る）。ANSI エスケープは除去
- 起動コマンドを `> uv.exe run ...` として先頭に記録し、終了時は `exited` / `exited: <理由>`
- mockrock からも `Server.Log` で `[mockrock] …` の行を足す: 生成ごとの負荷の要約（`generate`）、注意（`warning`）、
  Clear cache の前後のメモリ（`clear cache`）、自動解放（`auto release`）。external のサーバでも同じ所に出る（ログはプロセスではなく `Server` が持つ）

## Windows でのプロセス管理

uv は python を子として起動し、venv のランチャーがさらに孫の python を作る。
uv の PID だけ Kill すると **サーバが残って孤児になる**。

- `CreateJobObject` + `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` のジョブに入れ、Stop は `TerminateJobObject`
- ジョブのハンドルを閉じると中身も死ぬので、mockrock が落ちてもサーバは残らない
- `CREATE_NO_WINDOW` でコンソールウィンドウを出さない
- 起動直後からジョブに入れるまでの間にごく短い隙がある（uv が子を作る前に入るので実害は無い想定）
- mockrock の `ServiceShutdown` でも Stop する

Windows 以外は `Setpgid` でプロセスグループを作り、`kill(-pgid)` で止める。

## Mockrock が用意する環境（managed、`tts/install.go`）

取得・展開（ハッシュの確認、zip の展開と入れ替え）は `fetch` パッケージ（文字起こしのツールの準備 `transcribe/install.go` と共通）。

設定 `voice.managed` が true なら、`serverConfig()` は `Install.Config` を返し、起動に使うディレクトリ・uv・環境変数が
すべて `%LOCALAPPDATA%\mockrock\tts`（`Install.Base`）の下になる。⚙ の **準備** が `VoiceService.Setup` → `Server.Setup` を呼ぶ。

```
tts\
  git\        MinGit（PC に git が無いときだけ取得）
  uv\         uv.exe
  irodori\    Irodori-TTS のソース（タグ v4 の zip）と .venv
  python\     uv が入れる Python（UV_PYTHON_INSTALL_DIR）
  cache\      uv のキャッシュ（UV_CACHE_DIR。準備の最後に uv cache clean で空にする）
  hf\         モデル（HF_HOME）
  setup.json  済んだ段階と取得した版
```

段階: `gpu`（nvidia-smi）→ `git` → `uv` → `irodori` → `sync`（`uv sync --frozen --extra cu128`）→
`model`（`uv run --no-sync python -c …` で huggingface_hub から先に取得）→ `clean`。
状態は準備の間 `settingup`、進み具合は `voice-setup-progress`、出力はサーバのログ（`[mockrock] setup: …`）。

- **版の固定**: `IrodoriCommit`（タグ v4）・`UVVersion`・`GitVersion` と SHA-256 は `install.go` の定数。
  `setup.json` と食い違えば `Ready` が false になり、画面は「更新があります」。GitHub の archive zip はハッシュが
  保証されないので、zip のコメントに入るコミットで確かめる
- **続きから再開**: 段階ごとに `setup.json` を書く。zip は `downloads\*.part` → 確認 → `*.tmp` に展開 → 入れ替え。
  取り消し（`CancelSetup`、準備中の Stop、アプリ終了）は ctx で子孫ごと止め、エラーにしない
- **git が要る**: Irodori-TTS の依存のうち silentcipher（透かし）と dacvae が git から取得される。uv は git コマンドを
  呼ぶので、無い PC では失敗する（`Git executable not found`）。そのため MinGit を取得して PATH の先頭に足す
- **Base の外を書き換えない**: `UV_PYTHON_PREFERENCE=only-managed`（PC の Python を使わない）、
  `UV_PYTHON_INSTALL_BIN=0` / `UV_PYTHON_INSTALL_REGISTRY=0`（`~/.local/bin` の python3.x.exe とレジストリの
  `HKCU\Software\Python\Astral` を作らない）
- **先に取得するモデル**: 本体（`model.safetensors` と `tokenizer/`）、コーデック（`weights.pth`）、透かしの `sony/silentcipher`。
  HF_HOME を分けているので、PC の既定のキャッシュ（`~/.cache/huggingface`）にあっても取り直す
- **GPU**: 生成は `cuda` 固定なので、nvidia-smi で GPU が見つからなければ準備しない（`ErrNoGPU`、画面は状態として表示）
- **Claude Desktop から確かめるときの注意**: アプリ内のシェルは MSIX の仮想化で `%LOCALAPPDATA%` への書き込みが
  `…\Packages\Claude_…\LocalCache\Local` に振り替わり、uv の Python のリンクが壊れる
  （`Missing expected target directory for Python minor version link`）。Terminal パネル（`run_in_terminal`）から実行する

## 確認のしかた

`tts.Server` を直接使うスクラッチプログラムで、ポート 7862 などで Start → running を待つ →
`tasklist /FI "IMAGENAME eq python.exe"` で子孫を確認 → Stop → 消えたことを確認、が手早い。
