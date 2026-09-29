# Irodori-TTS（Gradio）API

実装は `tts/client.go`。サーバは FastAPI + Gradio（VoiceDesign 版）で、
話者の登録・命名の API は **無い**（だから人物は mockrock 側で持つ）。

## エンドポイント

API の一覧と引数は `GET /gradio_api/info` で確認できる（`Ping` もこれを叩く）。

| 名前 | 用途 |
|------|------|
| `/_run_generation` | 生成（使っているのはこれだけ） |
| `/_describe_runtime` | モデルの読み込み・状態確認（先読みに使える。未使用） |
| `/_clear_runtime_cache` | 読み込んだモデルの破棄（`torch.cuda.empty_cache()` まで呼ぶ）。引数なし。Clear cache で使う |

## 呼び出し手順（call API）

1. `POST /gradio_api/call/_run_generation` に `{"data": [...]}` → `{"event_id": "..."}`
2. `GET /gradio_api/call/_run_generation/{event_id}` を SSE で読む。
   `event: complete` の次の `data:` 行が結果（`event: error` なら失敗）
3. 結果は出力コンポーネントの配列。先頭が音声 `{"value": {"url": ".../gradio_api/file=C:\\...\\sample_....wav"}}`、
   末尾から 2 番目が Run Log、末尾が Timing

**URL の罠**: 返る `url` は Windows パスの `\` をそのまま含む。`/gradio_api/file=` 以降を
`url.PathEscape` し直してから GET する（`download`）。

## 参照音声のアップロード

`POST /gradio_api/upload`（multipart、フィールド名 `files`）→ サーバ側パスの配列。
生成の `ref_wavs` には `{"path": <サーバ側パス>, "orig_name": ..., "meta": {"_type": "gradio.FileData"}}` の配列を渡す。
複数渡すと **表示順に連結** される（`RefPicker` が一覧の並び順で返すのはこのため）。
生成のたびにアップロードしている（ローカルなので 7 本でも 60ms 程度）。

## `/_run_generation` の引数（位置引数・順番が重要）

サーバ側の更新で順番が変わると壊れる。変わったら `/gradio_api/info` を見て `Generate` の `data` を直す。

| # | 名前 | 既定 / mockrock が渡す値 |
|---|------|-------------------------|
| 0 | checkpoint | `Aratako/Irodori-TTS-v4.1-Small` |
| 1-4 | model_device / model_precision / codec_device / codec_precision | `cuda` `fp32` `cuda` `fp32` |
| 5 | text | 台詞 |
| 6 | caption | 人物のキャプション + 改行 + 今回のキャプション |
| 7 | ref_wavs | 参照音声（空配列なら参照なし） |
| 8 | num_steps | `""`（= 40） |
| 9 | num_candidates | `1` |
| 10 | seed_raw | 人物のシード（空ならランダム） |
| 11 | seconds_raw | 画面の Seconds（空なら自動） |
| 12 | duration_scale | `1.0` |
| 13-14 | t_schedule_mode / sway_coeff | `linear` / `-1.0` |
| 15 | cfg_guidance_mode | `independent`（`joint` は参照音声ありで失敗した） |
| 16-18 | cfg_scale_text / caption / speaker | `3.0` / `4.0` / `5.0` |
| 19 | cfg_scale_raw | `""` |
| 20-21 | cfg_min_t / cfg_max_t | `0.5` / `1.0` |
| 22 | context_kv_cache | `true` |
| 23-29 | speaker_kv_scale_raw ほか `*_raw` | すべて `""` |

## Run Log / Timing

- Run Log の `seed_used: <数値>` を拾って `Result.SeedUsed` にする（生成結果のシードのボタンで人物のシードにする元）
- サーバの標準出力には `[runtime] prepare_reference: ... ms` `[runtime] sample_rf: ... ms` などが出る
  （TTS 画面のサーバダイアログのログで見える）

## 速度の計測結果（RTX 環境、同じ台詞、各 2 回平均）

| 条件 | prepare_reference | sample_rf | 全体 |
|------|------------------|-----------|------|
| 参照なし | 0 ms | 約 1150 ms | 1.7 s |
| 参照 1 本 3.8 秒 | 約 70 ms | 約 1770 ms | 2.4 s |
| 参照 3 本 計 9.6 秒 | 約 170 ms | 約 1760 ms | 2.5 s |
| 参照 7 本 計 37.4 秒 | 約 550 ms | 約 1980 ms | 3.2 s |

- ファイル数そのものの影響は 1 本あたり 20〜30 ms。効くのは参照音声の合計長（約 14 ms/秒）
- 参照音声の有無で `sample_rf` が約 0.6 秒増える（話者条件の CFG 分）。長さにはほぼ依存しない
- `sample_rf` はステップ数に比例: 40 → 約 1950 ms、20 → 約 1030 ms、10 → 約 560 ms
- `bf16` にすると（慣らし後）参照 7 本で `sample_rf` 約 1130 ms・全体 2.1 s（fp32 は 3.1 s）
- 精度などの設定を変えるとモデルを読み直す（約 8〜10 秒）。読み直し直後の数回は遅い
- GPU を他のアプリ（ゲーム・Blender）と取り合うと数値が大きく揺れる

## 環境変数

`IRODORI_PRELOAD` のような先読みの設定は **存在しない**（ソースに無い）。
`IRODORI_ATTENTION_BACKEND=sdpa` は FA3 を無効にするだけで速くはならない。
モデルは最初のリクエストで読み込まれ、以降はキャッシュされる。
