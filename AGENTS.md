# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

## Project Overview

**Mockrock** is a desktop app (Wails v3) for transcribing audio files (OGG/Vorbis and WAV). It lists audio files in a directory, plays them in the browser view, and stores transcription text in a TSV list file. Batch auto-transcription is available via whisper.cpp. It can also split a video file into one WAV per line of dialogue, producing a directory the app can open directly.

The former console REPL mode, web server mode, and transcribe CLI were superseded by the desktop app and removed (recoverable from git history, last present at tag-less commit `1e1a0bd` and earlier).

## Build & Run

```bash
# Desktop app (separate Go module; the main application)
cd _cmd/mockrock && wails3 dev     # development
cd _cmd/mockrock && wails3 build   # production build

# Verify library packages (root module)
go build ./... && go vet ./...

# Frontend bindings are gitignored (generated code). Regenerate after cloning
# and after changing app service methods:
cd _cmd/mockrock && wails3 generate bindings -ts
```

The standalone mains directly under `_cmd/` (mp4split.go, build.go) are run as single files, not built as a package: `go run _cmd/mp4split.go <args>` (see `_docs/development.md` "ツール群"). `build.go` has `//go:build ignore`.

The only tests are `_cmd/mockrock/dialog_test.go` (`cd _cmd/mockrock && go test .`). No linter configuration.

Native dialogs opened from Go must go through `beginDialog(ctx)` (`_cmd/mockrock/dialog.go`): attach the returned window with `AttachToWindow` (Wails does not do it for Go calls, and without a parent the dialog opens at its previous position and is not modal), and pass the result through `dialogPath` / `dialogPaths`.

### Checking the UI without taking over the desktop

Do not drive the real window with desktop automation (it takes the user's mouse, keyboard and screen). Build the Wails Server Build and open it in a browser tab instead — bindings and Go events work there (generic how-to: wails3 skill, `references/ui-check-in-browser.md`):

```bash
cd _cmd/mockrock/frontend && npx vite build && cd ..        # the server build embeds frontend/dist
go build -tags server -o <scratch>/mockrock-server.exe .    # not into bin/ or the repo
APPDATA=<scratch>/appdata-test WAILS_SERVER_PORT=8765 <scratch>/mockrock-server.exe
# open http://localhost:8765/ ; afterwards close the tab and stop only that process (by path)
```

- `APPDATA` must point to a scratch folder: settings (including `persons`) live in `%APPDATA%\mockrock\settings.json`, and the user often has Mockrock running. A fresh folder also shows the first-run defaults. Leave `LOCALAPPDATA` alone unless you need an unprepared `tts` / `tools` setup.
- Not available in the server build (check these in the real app, `wails3 dev`, only after asking the user): the Open Directory / file pickers (type the path into the field instead where there is one), the close confirmation (`WindowClosing` hook), `window-focus` and the IME recovery that depends on it.

## Skills (index)

Project-specific skills live in `_docs/skills/<name>/` (`SKILL.md` + `references/`) and are committed with the code. They are plain Markdown, usable by any agent: read the relevant one before working in its area; keep it updated when the behavior it describes changes.

Agents that load skills from their own directory (e.g. `.claude/skills/`) get a **copy** placed there by a local session-start hook. That directory is not tracked — always edit `_docs/skills/`, never the copy.

| Skill | Covers |
|-------|--------|
| [`mockrock-tts`](_docs/skills/mockrock-tts/SKILL.md) | TTS (voice generation) with Irodori-TTS: Gradio API and argument order, server start/stop via uv (Job Object), persons and reference audio (hash-based rename tracking), adding results to the list / recycle-bin delete, the TTS screen layout, slowdown detection (VRAM spill, GPU/CPU contention), measured performance |

The generic `wails3` skill is not part of this repository: it lives in a separate shared-skills repository outside this one, and changes to it are committed there.

## Architecture

- `audio/` — TSV list file management (`ListFile`, `Transcription`). Files are identified by SHA-256 hash, enabling rename tracking. No playback code here (playback happens in the frontend via `<audio>`).
- `transcribe/` — whisper.cpp and ffmpeg invocation: OGG→WAV conversion (mono, 16 kHz), whisper-cli runs, result capture. For video it also provides dialogue-segment detection (`DetectSegments`), silence trimming (`DetectSilence` / `TrimToSpeech`) and clip cutting (`CutSegment`). `SplitConfig` carries the knobs, a `Progress` callback and a `Ctx` used to kill the child process on cancel. `install.go` is the Mockrock-managed tool set (pinned whisper.cpp build — CUDA when an NVIDIA GPU is found, else CPU —, the `ggml-large-v3-turbo.bin` model and ffmpeg, under `%LOCALAPPDATA%\mockrock\tools`, progress recorded in `setup.json`). Create child processes with `command()` (`proc_windows.go`), not `exec.Command`: it sets `HideWindow` + `CREATE_NO_WINDOW` so no console window flashes up when the GUI app runs whisper/ffmpeg (`tts/proc_windows.go` does the same for uv).
- `fetch/` — download/extract shared by the managed setups (`tts/install.go`, `transcribe/install.go`): SHA-256 check, resume of an interrupted `.part` via HTTP Range, zip extraction into a temp dir swapped in at the end (zip-slip guarded, optional strip/`Only`). Pin a version and its hash; never fetch "latest".
- `split/` — orchestrates the whole video→clips flow on top of `transcribe` + `audio`: guards the output directory, names the files, cuts each clip and writes `list.tsv`. Shared by the CLI (`_cmd/mp4split.go`) and the app (`SplitService`) so both behave identically.
- `tts/` — Irodori-TTS (Gradio) client, persons (`Person` / `RefWav`, UUID v7), the uv-launched server process, the Mockrock-managed install (`install.go`: pinned versions, download/extract, `Server.Setup`), and load detection during generation (`Watch`: VRAM spill, other processes' GPU / CPU use via PDH; Windows only). Details: skill `mockrock-tts`.
- `_cmd/mockrock/` — Wails v3 app, **separate Go module** (`replace`d to the repo root). Go services:
  - `FileService` — directory open/refresh, TSV persistence (every mutation goes through `autosave()`; while files are missing it holds the change instead of saving, see the data preservation rule), favorite/text updates, bulk rename, delete (`DeleteFile`: moves the file to the recycle bin and drops its row; refused while a batch transcription runs, because that writes results by the index snapshot taken at start — `setText` also skips a row whose file name no longer matches), and a local media HTTP server whitelist (`127.0.0.1` + random port + token + path allowlist; audio is streamed to the frontend `<audio>` tag).
  - `TranscribeService` — single/batch whisper transcription in a background goroutine, progress via Wails events (`transcribe-progress`, `transcribe-complete`). All list mutations go through `FileService` lock-guarded helpers (`fileNames`/`setText`) — do not touch `listFile.Lines` directly from goroutines. It also owns the managed tools (`TranscribeConfig.Managed`, default true only when settings.json has no `transcribe` section): `tools()` resolves the whisper/model/ffmpeg actually used (also by `SplitService`) and refuses while unprepared or while `SetupTools` runs (events `tools-setup-progress`, `tools-setup-state`); `SetupTools` refuses while a transcription or split runs.
  - `SplitService` — splits a movie into dialogue WAVs via the `split` package, in a background goroutine, progress via Wails events (`split-progress`, `split-complete`). Cancellable: the context kills the running ffmpeg/whisper process. It reads the whisper binary/model/language from `TranscribeService`.
  - Settings (display language, theme, whisper binary/model/language, ffmpeg, TTS server) are edited only in the `SettingsDialog` (the ⚙ next to the volume in the toolbar; one tab per tool: General / Transcribe / Movie Import / TTS, the tab kept in `App` so ⚙ reopens the last one and `openSettings(tab)` jumps to the one that is not ready) and persisted by the services. They are set once, so the screens don't show them; Whether a feature can start is `GetReadiness()` on `TranscribeService` / `SplitService` / `VoiceService` (`readiness.go`: `Ready` + `Missing` field names; manual paths are checked for existence). Executables follow one rule: an empty field means "auto" — `resolveExe` looks up `whisper-cli` / `ffmpeg` on PATH (`tts.ResolveUV` also checks the winget/installer locations for uv), the resolved absolute path is what runs, and the dialog shows it as the placeholder (`Resolved*` methods). The old defaults `whisper-cli` / `ffmpeg` stored in settings are read as empty. The frontend reads it with `useReadiness` (refetched on `readiness-changed`, setup/server/config events and `window-focus`), shows `NotReady` ("未準備") next to the Transcribe button, Movie Import's Import and the TTS Start, and those buttons stay enabled and open the relevant settings tab instead of running. In the dialog, tabs with something missing get a dot and missing inputs get `.missing`. The managed state and Setup button of both Irodori-TTS and the transcription tools use the shared `SetupRow` component. `VoiceService.SetConfig` emits `voice-config-changed` so the TTS screen picks up host/port changes made there.
  - `VoiceService` — TTS: persons, generation, adding results to the list, deleting them to the recycle bin, and the Irodori-TTS server process (`refwav.go`, `trash_*.go` belong to it). Irodori-TTS is either prepared by Mockrock (`managed`, the default for new installs: the Setup button in Settings fetches git/uv/the pinned Irodori-TTS tag/Python env/models into `%LOCALAPPDATA%\mockrock\tts`, see `tts/install.go`) or a user-provided directory. Details: skill `mockrock-tts`.
  - `UIService` (`ui_service.go`, `i18n.go`) — display language and theme, both saved in the `ui` section; empty means "follow the OS". Language: `locale_windows.go` / `locale_other.go`, falling back to English; it also switches the Go-side translations (`T(key, name, value...)` / `errorT`) used for dialog filter names and error messages returned to the frontend. Theme: `light` / `dark`; resolved in the frontend (`theme.ts`).
  - Settings: everything persistent lives in one file, `%APPDATA%\mockrock\settings.json` (`settings.go`), one section per owner — `ui` (UIService) / `transcribe` / `split` / `voice` / `persons`. Services read their section with `Settings.Load` over their own defaults and write it back with `Settings.Save` (atomic tmp+rename; unknown sections are kept). A broken file is fatal at startup rather than being overwritten with defaults, because `persons` is user data. The old per-section files (`persons.json` etc.) are imported once when `settings.json` does not exist and renamed to `.bak`.
- `_cmd/mockrock/frontend/` — React + Vite. Generated bindings live in `frontend/bindings/` (gitignored; regenerate with `wails3 generate bindings -ts`); import via the `@bindings` alias.
  - `i18n/` — i18next. `locales/<lang>.json` is the one language file per language, **shared with Go** (embedded by `i18n.go`; the `go` section is Go-only). `en.json` is the reference: `i18next.d.ts` types `t()` keys from it and `index.ts` makes a missing key in another language a type error. `main.tsx` asks `UIService` for the language (and theme) before rendering. To add a language, add `locales/<code>.json` and register it in `resources` in `i18n/index.ts` (Go picks up the file automatically).
  - Theme: `theme.ts` sets `<html data-theme="light|dark">` (following `prefers-color-scheme` when the setting is empty). All colors are CSS variables at the top of `app.css` (`:root` = dark, `:root[data-theme="light"]` = light) — never hard-code a color in a rule; add a variable to both. Text on an accent/danger background uses `--on-accent`. Canvas drawing (`Waveform`) reads the variables with `themeColor()` and redraws on `onThemeChange()`.
  - `imeFocus.ts` — Windows IME recovery after the window is re-activated (WebView2 loses the TSF context): `main.go` forwards `windows:WindowSetFocus` as `window-focus`, and the focused text field is re-focused via an off-screen relay input. See the wails3 skill, pitfalls.md.
  - TTS screen (toolbar tabs "List" / "TTS"; code says `voice`; `VoiceView` stays mounted once opened so its history survives tab switches): `VoiceView` + dialogs. App-wide playback volume lives in `volume.tsx`. Details: skill `mockrock-tts`.
- `_cmd/mp4split.go` — thin CLI over `split` (flag parsing and console output only; no logic of its own).
- `_cmd/build.go` — versioning, build info, local deploy and release zips in one script (standard library only; it calls wails3, npm and git). It is the wails3 skill's `templates/build.go`; only the ★ block at the top is specific to this repository, so keep other changes in step with the template. Commands are listed in README.md "版上げ・ローカルデプロイ".
  - `_cmd/mockrock/version` is the single source of truth. Never edit it by hand: `versionup` (or `deploy`) copies it to `build/config.yml`, `frontend/package.json` and `package-lock.json`, regenerates the platform files with `wails3 update build-assets`, and commits only those files. `sync` does the same without bumping or committing (use it after editing `info:` in `build/config.yml`).
  - There is no release CI (`ciTags = false`): `deploy` = versionup → `wails3 build` → copy → tag `v<version>`, never pushed. The tag means "deployed" and decides the next version (patch +1 if it exists), so do not tag by hand after `versionup`.
  - If `deploy` fails after the bump (Ctrl+C included), it undoes its own version commit with `git reset --keep`; rerun it with the same arguments. It does not undo a commit made earlier by `versionup`, nor when HEAD has moved. `minor` / `major` count from the last tagged version, so a retry never bumps twice.
  - `deploy` and `install` force-quit a running Mockrock and overwrite the user's copy: run them only when the user asks. They, `dist` and `audit` refuse to run in a git worktree (`wails3 build` replaces the `node_modules` link).
  - The copy destination is `DEPLOY_DEST=<dir>` in `_cmd/local.env` (not tracked), or `-dest`.
  - If a build rewrote `package-lock.json`, `versionup` and `audit` stop: commit it if intended, otherwise `git checkout -- <path>`.
  - The version shown in the window title is `displayVersion()` in `main.go`: `<next>+DEV` for `wails3 dev`, `<next>+Local` for `install`, the plain version otherwise. `build:native` in `build/<OS>/Taskfile.yml` embeds it with `build.go ldflags`; re-add `BUILD_INFO` / `LDFLAGS` there if the Taskfiles are regenerated. Likewise keep `sources` / `generates` out of `generate:bindings` in `build/Taskfile.yml`: they do not see Go changes outside `_cmd/mockrock` and leave stale bindings.
  - App name, company, copyright etc. live in the `info:` section of `build/config.yml`; `description` is what Windows shows in the taskbar / Task Manager. `-name` / `-binaryname` are not read from there (omitting them expands to empty strings); build.go passes them from its `apps` table.

### Key data flow

`ListFile` is the central data structure: it scans a directory for `*.OGG` / `*.wav` files (extension matched case-insensitively), hashes each file, and maintains a TSV (`list.tsv`) with columns hash / filename / duration / favorite / text / size / modtime. `Refresh()` reconciles the TSV against the current filesystem, preserving transcriptions for files that were renamed (matched by hash), and records diffs in `NewFiles` / `LostFiles`. Size and modtime act as a cache: files whose name/size/modtime are unchanged skip re-hashing. Older TSV layouts (≤5 columns, or the 3-column output of the old transcribe CLI) still load and are migrated on save.

### Movie split pipeline

`split.Run` → ffmpeg extracts a 16 kHz mono WAV → `whisper-cli -oj` returns timestamped segments → silence detected with ffmpeg `silencedetect` trims each segment inward → short/empty segments dropped → each segment cut from the **original** file (not the 16 kHz copy) so quality is kept → `list.tsv` written.

Things that are deliberate here:

- **Filenames are `HHMMSSmmm_text.wav`** (position of the speech in the video). Lexical order equals chronological order, which is what the app's name sort relies on. `-seq` restores plain numbering.
- **`-mc 0` is passed to whisper by default.** With whisper's default context carry-over, non-speech stretches make it repeat the previous line verbatim. `KeepContext` restores the old behavior.
- **whisper's segment starts bleed backwards** into preceding silence (the first segment always starts at 0), so silence trimming is on by default. It only ever trims inward, never extends.
- **The output directory must be empty of previous output.** Numbering restarts per video, so mixing runs produces duplicate prefixes and a `list.tsv` that only covers the last run. Both the CLI (`-f`) and the UI (a confirm dialog) require explicit consent to replace.
- **In the app it is an import, not a panel.** "Movie Import" sits next to Open Directory and opens `MovieImportDialog`; on success the dialog closes and the output directory is opened exactly like Open Directory. The dialog cannot be closed while running (Stop first).

**Data preservation rule:** never drop existing transcriptions when reconciling — `ListFile.Lines` no longer holds missing files, so saving drops their records. While `LostFiles` is non-empty, `Refresh` / `OpenDirectory` / `FillDurations` skip saving, and edits (text, favorite, transcription, `AddFile`, rename) are held by `FileService.autosave()` instead of written (`audio.ListFile.Rename` therefore does not save by itself). Holding emits `list-unsaved`; the Save button is enabled and highlighted only then, and `FileService.Save` is the one place that writes and lets the missing records go. Closing the window with held edits is caught by a `WindowClosing` hook in `main.go` (`RegisterHook` + `Cancel`, then `close-requested`) — the dialog (`UnsavedConfirmDialog`) is shown by the frontend, never inside the hook, and it ends the app via `FileService.Quit(save)`. Opening a directory (Open Directory / after Movie Import) re-reads `list.tsv` and would discard held edits, so `App.tsx` asks with the same dialog first (`requestOpenDirectory`). Save directly through `listFile.Save()` only where losing missing records is intended.

## Language

README and code comments are in Japanese. README.md is an overview only — what the user can do first, then how to start; long explanations go to `_docs/` (`usage.md`, `movie-import.md`, `tts.md`, `development.md`) and are linked from it. UI text is translated (English / Japanese): never hard-code UI strings — add a key to every `frontend/src/i18n/locales/*.json` and use `t()` (frontend) or `T()` (Go). Text that is data, not UI (e.g. the `not entered yet.` placeholder stored in `list.tsv`), and messages from the library packages (`tts/`, `transcribe/`, `audio/`, `split/`) stay English.

The product name is **Mockrock** (capitalized): window title, `application.Options.Name`, `<title>`, `productName` / `description` in `build/config.yml`, and prose in docs. Lowercase **mockrock** is the identifier form only: binary / process name, `APP_NAME`, `-name` / `-binaryname`, `productIdentifier`, the `%APPDATA%\mockrock` directory, localStorage keys, the `_cmd/mockrock` path. Do not rename identifiers when touching the display name — they carry user data and paths.
