# TODO

状態: ⬜ 未着手 / 🔧 作業中(済んだら行を消す)

| | 課題 | 詳細 | 資料 |
|---|---|---|---|
| ⬜ | 版上げ・デプロイを wails3 の標準に移す | 版上げ・ローカルデプロイを wails3 スキルの標準に移す(2026-12-20):`_cmd/version.go` と `_cmd/mockrock/Taskfile.local.yml` を、`_cmd/build.go`(`ciTags = false`)と Git 管理外の `_cmd/local.env`(`DEPLOY_DEST`)に置き換える。`build/<OS>/Taskfile.yml` の `BUILD_INFO` は `go run ./_cmd/build.go ldflags` にする。`_cmd/mp4split.go` は別の道具なので残す。GitHub で公開しているので、CI でリリースする(release.yml を置く)かも決める | wails3 スキルの `references/build-go.md`(ひな形は `templates/`。実例は brender) |
| ✅ | README の冒頭を「何ができるか」の文章にする | 今はアプリの説明が2行あるだけで、すぐビルドと版上げの手順になる。最初の段落を、使う人に向けて「こういうことができます」と伝える文章にする。ビルド・版上げの話は後ろに回す。 | `README.md` |
| ⬜ | CI(GitHub Actions) でビルドを行う | | |
