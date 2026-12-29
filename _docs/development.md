# 開発

本体は `_cmd/mockrock`（独立 Go モジュール）にある Wails v3 のアプリです。

> 旧コンソール版・Web サーバ版・transcribe CLI は GUI 版へ統合したため削除しました（git 履歴から復元可能です）。

## 起動・ビルド

```
cd _cmd/mockrock
wails3 generate bindings -ts   # bindings 生成（クローン直後・サービス変更後）
wails3 dev                     # 開発モード
wails3 build                   # ビルド
```

`frontend/bindings/` は自動生成コードのため Git 管理外です。

## 版上げ・ローカルデプロイ

版上げ・ビルド情報の反映・普段使う場所へのコピーは、`_cmd/build.go` 1 本で行います（リポジトリのどこから呼んでも動きます）。

```
go run ./_cmd/build.go deploy          # 版上げ → コミット → ビルド → コピー → タグ
go run ./_cmd/build.go deploy minor    # マイナーを上げて出す（major・1.2.3 も）
go run ./_cmd/build.go install         # 出さずに試す（版もタグも変えない。表示は 次の版+Local）
go run ./_cmd/build.go version -all    # 今の版、タグの有無、上がる先
go run ./_cmd/build.go versionup       # 版上げとコミットだけ（minor・major・1.2.3 も）
go run ./_cmd/build.go sync            # 版を上げずにビルド情報だけ反映する（コミットしない）
go run ./_cmd/build.go check           # ビルド情報が version にそろっているか見る
go run ./_cmd/build.go dist            # 配布用の zip を dist/ に作る
go run ./_cmd/build.go audit           # npm audit fix をして package.json・lock だけコミットする（-check は見るだけ）
```

コピー先は環境ごとに異なるため、Git 管理外の `_cmd/local.env` に各自で書きます（`-dest <ディレクトリ>` でその場で変えられます）。

```
DEPLOY_DEST=D:/Program Files/mockrock
```

`deploy` の流れ:

1. 記録していない変更があるとき、コピー先が決まっていないときは、何も変えずに止まります
2. 現在のバージョンのタグ（`v` + `version` の値）があれば、パッチバージョンを 1 つ上げます（例 `0.2.5` → `0.2.6`）。無ければ今の値のままです
3. `_cmd/mockrock/version` の値を `build/config.yml`・`frontend/package.json`・`package-lock.json` に反映し、`build/config.yml` の `info:`（アプリ名・バージョン・著作権など）を各 OS のビルドアセットへ展開して、変わったビルド情報のファイルだけを `chore: Mockrock x.y.z のビルド情報を反映する` としてコミットします
4. ビルドし、起動中の Mockrock を終了させてからコピーします
5. 最後に HEAD へ `v` + バージョンのタグを打ちます。push はしません

途中で失敗したとき（Ctrl+C で止めたときも）は、3 のコミットを取り消して元のバージョンに戻します。タグも付きません。原因を直してから、同じ引数でもう一度動かしてください。取り消せないとき（ビルド中に別のコミットをした、版上げのファイルを編集したなど）は、その理由を出して止まります。先に `versionup` でコミットしておいたものは取り消しません。

`minor`・`major` は、最後にタグを打ったバージョンから数えます。まだ出していないバージョンがすでにそこまで上がっていれば、そのまま使います（やり直しても 2 回は上がりません）。

`install` も起動中の Mockrock を終了させます。`deploy`・`install`・`dist`・`audit`（`-check` を除く）は git worktree では動きません（`wails3 build` が `node_modules` のリンクを壊すため）。メインのチェックアウトで実行してください。

ウィンドウのタイトルの版は、`wails3 dev` では `0.4.2+DEV`、`install` では `0.4.2+Local` のように、次の版に印を付けて出します。`deploy` と素の `wails3 build` では `version` の値そのままです。

## ツール群（_cmd）

`_cmd` 直下の main 群は単体実行するツール集です。パッケージとしてビルドせず `go run <ファイル名>` で個別に実行します。

| ファイル | 役割 | 実行例 |
|----------|------|--------|
| `_cmd/build.go` | 版上げ・ビルド情報の反映・ローカルデプロイ・配布物づくり（上記「版上げ・ローカルデプロイ」参照） | `go run ./_cmd/build.go version -all` |
| `_cmd/mp4split.go` | MP4 等の動画から台詞のある区間だけを WAV として切り出し、`list.tsv` を出力する（[動画からの台詞切り出し](movie-import.md) を参照） | `go run _cmd/mp4split.go -m <model.bin> <動画ファイル>` |

## パッケージ構成

- `audio/` — TSV リストファイル管理（`ListFile` / `Transcription`）。SHA-256 ハッシュでファイルを識別しリネームを追跡
- `transcribe/` — whisper.cpp / ffmpeg の実行（OGG→WAV 変換、文字起こし、台詞区間の検出、無音検出、区間の切り出し）と、Mockrock が用意するツールの取得（`install.go`）
- `fetch/` — 用意する環境の取得・展開の共通部分（ハッシュの確認、途中からの再開、zip の展開）
- `tts/` — Irodori-TTS（Gradio API）クライアント、人物（`Person`）の保存、uv 経由のサーバ起動・停止、生成中の負荷の検出（GPU メモリのあふれ・他のアプリの GPU / CPU 使用）
- `split/` — 上記を組み合わせて動画を WAV 群と `list.tsv` に書き出す（CLI・アプリ共通）
- `_cmd/mockrock/` — Wails v3 アプリ本体（独立モジュール、上記パッケージを利用）
