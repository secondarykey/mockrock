# mockrock

音声ファイルを文字起こしするツールです。

## transcribe コマンド（自動文字起こし）

whisper.cpp を使って、ディレクトリ内の OGG ファイルを一括で文字起こしし、TSV ファイルを生成します。

### 必要なもの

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

### ビルド

```
go build -o transcribe.exe ./_cmd/transcribe/
```

### 実行

```
transcribe -model <モデルファイル> <OGGファイルのディレクトリ>
```

#### オプション

| フラグ | デフォルト | 説明 |
|--------|-----------|------|
| `-model` | (必須) | whisper モデルファイルのパス |
| `-whisper` | `whisper-cli` | whisper.cpp CLI バイナリのパス |
| `-lang` | `ja` | 言語コード |
| `-output` | `<dir>/list.tsv` | 出力 TSV ファイルのパス |

#### 例

```
transcribe -model C:\whisper\ggml-medium-q5_0.bin -whisper C:\whisper\whisper-cli.exe C:\voice\data
```

出力される `list.tsv` は mockrock のコンソールモードでそのまま読み込めます。

---

## mockrock コマンド（対話型文字起こし）

音声を再生しながら手動で文字起こしを行う対話型ツールです。

### 実行

```
mockrock [ディレクトリ]
```

### モード切替

```
list.tsv> tran    # transcriptionモードに変更
tran> quit        # コマンドモードに戻る
```

### コマンドモード

| コマンド | 説明 |
|----------|------|
| `ls` | 一覧表示 |
| `save` | 現在のファイルを保存 |
| `create <ファイル名>` | 新しい文字起こしファイルを作成 |
| `change <ファイル名>` | 処理する文字起こしファイルを変更 |
| `rename` | 現在の値でファイル名を一括変更 |
| `refresh` | ファイルシステムとの差分を反映 |
| `current [= N]` | 現在位置の表示・設定 |
| `autosave [= true/false]` | 自動保存の設定 |
| `loop [= N]` | ループ再生回数の設定 |
| `continue [= true/false]` | 連続入力の設定 |

### 文字起こしモード

| 入力 | 説明 |
|------|------|
| テキスト入力 | 現在のファイルに値を設定して次へ |
| `n` / Enter | 次のファイルへ |
| `p` | 前のファイルへ |
| `r` | 現在のファイルを再生 |

## リストファイル形式

TSV（タブ区切り）4カラム：

```
Hash[Tab]FileName[Tab]Value[Tab]Description
```


