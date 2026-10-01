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

## 確認のしかた

`tts.Server` を直接使うスクラッチプログラムで、ポート 7862 などで Start → running を待つ →
`tasklist /FI "IMAGENAME eq python.exe"` で子孫を確認 → Stop → 消えたことを確認、が手早い。
