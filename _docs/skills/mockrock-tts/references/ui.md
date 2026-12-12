# TTS 画面（フロントエンド）

画面の方針: メイン領域は **入力（左）と生成結果（右）だけ**。人物の管理はダイアログ、サーバの設定は
アプリ全体の設定画面（ツールバーの ⚙ → SettingsDialog の TTS Server）に逃がす（以前は設定類が画面の大半を占めて不評だった）。上のツールバーはアプリ全体のもの
（List / TTS のタブ・音量・設定）で、機能の操作は置かない（置いていたら不評だった。一覧画面も同じ方針で、
操作は一覧の上下・プレイヤーの下に置く）。機能ごとの操作の行は共通の `.action-bar` で作る。
操作説明は画面に書かない（ユーザ規約）。補足は `title` のツールチップのみ。

## 構成

```
App.tsx
 ├─ ツールバー: [List | TTS] タブ ─ <MasterVolume/> ─ ⚙（画面によらずこれだけ）
 ├─ SettingsDialog: タブで 全般 / 文字起こし（ツールの用意・whisper）/ 動画の取り込み（ffmpeg。ツールを Mockrock で用意するなら
 │    用意したパスを変えられない欄で出す）/ 音声作成（TTS サーバ。VoiceView の Start は openSettings('voice') でこのタブを開く）（Host / Port / Irodori-TTS の用意 /
 │    Auto release / Output）。起動の設定は自前のサーバが止まっている間だけ変えられる（Auto release と Output はいつでも）
 │    Irodori-TTS の用意は <select>（Mockrock で用意する / 自分で用意したものを使う）。
 │    managed: 状態（未準備・準備済み・更新があります・GPU が無い）と 準備 / 更新（準備中は Stop で取り消し）、
 │      準備中は段階名とプログレスバー（量の分からない段階は点滅）。状態は useSetup（GetSetupStatus と voice-setup-progress）
 │      状態の行・ボタン・プログレスバーは SetupRow（文字起こしのツールの準備と共通。そちらは useToolsSetup）。
 │      「更新があります」は一度準備を終えた後で版が変わったときだけ（途中で止めた初回は「未準備」）
 │    手動: Directory / uv / Extra（従来どおり）
 └─ voiceMode で切り替え。VoiceView は一度開いたら隠すだけ（active=false で display:none）、一覧画面は List のときだけ描く

VoiceView.tsx
 ├─ 左 .voice-compose（上から）
 │    ├─ 人物 <select>、シード <select>、Persons...、人物のキャプション
 │    │    シードの選択肢は Random と、起動してからその人物に固定したことのあるシード（新しい順。保存しない）。
 │    │    `loadPersons` のたびに各人物の今のシードを足すので、どこで固定しても載る。ランダム生成のシードは載せない。
 │    │    選び直しても元のシードは一覧に残るので確認しない（生成結果のシードのボタンは、固定済みを置き換えるとき確認する）
 │    ├─ Text の見出しの右に絵文字パレット（EmojiPalette）。Irodori-TTS が Text の中で解釈する絵文字を
 │    │    カーソル位置に入れる（外を押すまで開いたまま。同じ絵文字を重ねると効果が強まる）。
 │    │    一覧はモデルの EMOJI_ANNOTATIONS.md に意味が載っている 45 個。duration.py の
 │    │    ALLOWED_ANNOTATION_EMOJIS にはほかに ⏱️🍭🎛️🎭🐱👏💦📄📣🤢🥹 があるが、意味が書かれていないので載せていない
 │    ├─ Text、Caption、Seconds、Generate（生成中は Cancel。Ctrl+Enter。サーバが応答するまで押せない。届かない間は 3 秒ごとに確認し直す）
 │    ├─ .voice-status: プログレスバー・負荷の注意（最大 3 行）・エラー。表示の有無で Generate が動かないよう常に固定の高さ
 │    └─ サーバ状態のバッジ（ServerState。サーバ画面の見出しと同じ部品）、コンソールのアイコン（ServerDialog）、Clear cache（サーバに到達できるときだけ。
 │         モデルを破棄して次の生成で読み直す）、右端に離して Start/Stop。
 │         起動に要るもの（managed なら準備済み、手動なら Directory に Irodori-TTS があり uv が見つかる。VoiceService.GetReadiness を useReadiness('voice') で読む）が無いとき、Start の横に「未準備」を出し、Start は設定画面の音声作成タブを開く（onOpenSettings）
 ├─ 右 .voice-history: 生成結果カード（波形 + 再生・seed（押すと人物のシードにする。人物のシードと同じなら強調表示で押せない）・生成時間・負荷の注意（GPU memory low / GPU busy / CPU busy）・Add to list・×）
 ├─ PersonDialog: 人物一覧 + 編集（Name / Voice caption / Seed / Reference audio）
 │    └─ RefPicker: 開いている一覧から参照音声を選ぶ（検索・★絞り込み・試聴）
 └─ ServerDialog: 状態、Start/Stop/Sync、エラー、サーバの情報（URL・ディレクトリ・モデル・待ち受けているプロセス・
      GPU メモリ。開いている間 2 秒ごとに GetServerInfo）、ログ（コンソール）。設定は持たない。
      managed のときは Sync を出さない（準備に任せる）。準備中の Stop は準備の取り消し
```

- `useServer(host, port, ready)`: `voice-server-*` を購読し、状態・ログ・到達確認をまとめる。
  入力欄の下のサーバ操作と ServerDialog で共有するため VoiceView で 1 回だけ使う
  到達確認の `CheckServer` は bool を返す。届かないのは「起動していない」という状態でエラーではないため
  （error で返すと Wails が呼び出しの失敗として標準出力に書く）。状態を問い合わせるだけのバインディングは、
  状態を error で表さない。一方、生成など操作としてアクセスして失敗したときはエラーとして返す
- `Modal`: 開いた順にスタックを持ち、Esc は最前面だけが受け取る（RefPicker を PersonDialog の上に重ねるため）
- `voice.ts`: `Person` / `RefWav` / `VoiceConfig` の型、`toPayload`（created/updated を除く）
- 設定（`VoiceConfig`）は SettingsDialog が丸ごと state に持ち、変わるたびに `SetConfig` で保存する。
  一部のフィールドだけ送ると他が空で上書きされるので注意。Go は変わったとき `voice-config-changed` を出し、
  VoiceView はそれで自分の `config`（`useServer` のホスト・ポート、Start の可否）を更新する（VoiceView からは保存しない）

## 状態の持ち方

- 生成結果の履歴は VoiceView の state のみ。List タブへ切り替えても残る（VoiceView を隠すだけ）が、アプリを閉じると消える。
  List タブを見ている間に生成が終わっても自動再生しない（見えない所で鳴るため）
- 選択中の人物は `localStorage` の `mockrock.voice.person`
- 人物ダイアログの未保存の変更は、閉じる・別の人物へ移るときに確認する
- 新しく作った人物はメイン画面で自動的に選択する

## マスタ音量（`volume.tsx`）

アプリ全体で 1 つの音量。`VolumeProvider`（main.tsx）→ `useVolume` / `useAudioVolume`。
`<audio>` に `ref` と `onVolumeChange` を渡すと、マスタに従い、ネイティブの音量操作もマスタへ反映される。
ツールバー右端の `MasterVolume` がスライダー。保存は `localStorage` の `mockrock.volume`。
TTS の履歴・RefPicker の試聴・一覧の Player すべてがこれに従う。

## 画面操作での確認の注意

- `open_application` でアプリを前面に出そうとすると **別インスタンスが起動する** ことがある。
  起動は Bash から `bin/mockrock.exe` で行い、前面化は既存ウィンドウのクリックで行う
- 他のアプリ（ゲーム等）がフォーカスを奪うとクリックが届かない。スクリーンショットで状態を確かめてから操作する
