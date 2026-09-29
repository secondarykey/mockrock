# 人物・参照音声・生成結果の扱い

## 人物（`tts.Person`）

| 項目 | 内容 |
|------|------|
| `id` | UUID v7（`tts.NewUUIDv7`、外部ライブラリなし）。作成時に採番 |
| `name` | 表示名。必須 |
| `caption` | 声質の説明。生成時は「人物の caption + 改行 + 今回の caption」をサーバへ送る |
| `seed` | 空ならランダム。生成結果のシード（ボタン）を押すと、使われたシードをその人物に固定できる。既に別のシードがあるときは確認してから置き換える |
| `refWavs` | 参照音声 `[{path, hash, size}]`。指定するとその声に寄せる |
| `created` / `updated` | Go 側で付ける。**フロントからは送らない**（空文字は `time.Time` に変換できず失敗する。`toPayload` で除いている） |

`PersonStore` はファイルを持たず、変更のたびに渡された `save`（アプリでは `settings.json` の `persons` へ書く。一時ファイル経由）を呼ぶ。`List` / `Get` は `RefWavs` まで複製して返す
（呼び出し側での変更がストアへ漏れないように）。

## 参照音声とリネーム追跡

参照音声は **パス・内容の SHA-256・サイズ** で持つ。ハッシュは `list.tsv` と同じ `audio.CreateHash`。

- 旧形式（`"refWavs": ["C:\\...wav"]`）も `RefWav.UnmarshalJSON` で読める。起動時（`fillRefHashes`）と保存時（`SavePerson`）にハッシュ・サイズを補う
- **Rename Files（一覧）**: `FileService.RenameFiles` がリネーム前後のフルパス対応を作り、
  `onRenamed` → `VoiceService.applyRenames` → `PersonStore.ReplaceRefPaths` で置き換える。途中で失敗してもリネーム済みの分は反映
- **外部でのリネーム・移動**: 生成時（`resolveRefWavs`）にパスが無ければ、ハッシュで次の順に探す
  1. 開いている一覧（`FileService.pathByHash`）
  2. 元のディレクトリの `list.tsv`（ヒットしたらハッシュを再計算して確認）
  3. 元のディレクトリの音声ファイルのうち **サイズが同じもの** だけハッシュを計算して照合
  見つかったら人物へ保存して `persons-changed`。見つからなければ `reference audio not found: <名前>`
- パスの比較は `filepath.Clean` 後、Windows では大文字小文字を無視（`pathKey`）

参照音声の追加は人物ダイアログの **Select...**（開いている一覧から。`RefPicker`）と
**Import...**（ファイル選択）。フロントは `{path, hash: '', size: 0}` で渡し、Go が補う。

## 生成結果

- `writeVoice` が出力先へ `YYYYMMDD_HHMMSSmmm_人物_台詞.wav` で保存（名前・台詞は禁止文字と空白を除いて切り詰め）
- `FileService.mediaURL` で配信許可リストへ登録し、フロントの `<audio>` で再生する
- 生成したパスは `VoiceService.generated` に記録。これが削除できる範囲になる

### 一覧へ追加（Add to list）

`FileService.AddFile(src, text)` → `audio.ListFile.Add`:

1. `src` のハッシュが一覧に既にあれば `ErrAlreadyListed`
2. 一覧のディレクトリへ **コピー**（同名があれば `_2`, `_3` ...）
3. `LoadTranscription` して `Text` に生成テキストを入れ、`Lines` の末尾に追加
4. `LostFiles` が無ければ保存（あるときは保存しない。保存すると欠落分の記録が消えるため）
5. `list-changed` を送り、App が一覧を読み直す

ボタンは一覧を開いていないと押せない。追加後はカードが「Listed」になる。

### 削除（×）

`VoiceService.DeleteVoice(path)`: このセッションで生成したパス以外は拒否。
ファイルは `moveToTrash`（Windows: `SHFileOperationW` + `FOF_ALLOWUNDO`）でごみ箱へ。
一覧へはコピーで追加しているので、一覧側のファイルは消えない。
