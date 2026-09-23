# AGENTS.md

This file provides guidance to coding agents when working with code in this repository.

## Project Overview

**mockrock** is a desktop app (Wails v3) for transcribing audio files (OGG/Vorbis and WAV). It lists audio files in a directory, plays them in the browser view, and stores transcription text in a TSV list file. Batch auto-transcription is available via whisper.cpp. It can also split a video file into one WAV per line of dialogue, producing a directory the app can open directly.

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

The standalone mains under `_cmd/` (mp4split.go, version.go) share one directory with multiple `main()` functions, so `go build ./_cmd/` does NOT compile. Run each as a single file: `go run _cmd/mp4split.go <args>` (see README.md "ツール群").

No test files exist in this project. No linter configuration.

## Architecture

- `audio/` — TSV list file management (`ListFile`, `Transcription`). Files are identified by SHA-256 hash, enabling rename tracking. No playback code here (playback happens in the frontend via `<audio>`).
- `transcribe/` — whisper.cpp and ffmpeg invocation: OGG→WAV conversion (mono, 16 kHz), whisper-cli runs, result capture. For video it also provides dialogue-segment detection (`DetectSegments`), silence trimming (`DetectSilence` / `TrimToSpeech`) and clip cutting (`CutSegment`). `SplitConfig` carries the knobs, a `Progress` callback and a `Ctx` used to kill the child process on cancel.
- `split/` — orchestrates the whole video→clips flow on top of `transcribe` + `audio`: guards the output directory, names the files, cuts each clip and writes `list.tsv`. Shared by the CLI (`_cmd/mp4split.go`) and the app (`SplitService`) so both behave identically.
- `tts/` — Irodori-TTS client. The server is a Gradio app: `Generate` calls `/gradio_api/call/_run_generation` (POST → event id → SSE `complete`), uploads reference audio via `/gradio_api/upload`, and downloads the WAV from the returned `/gradio_api/file=` URL (Windows paths with `\`, so the path is re-escaped). The positional argument list must follow `/gradio_api/info`. `PersonStore` keeps persons in JSON; IDs are UUID v7 generated locally (no dependency). `Server` launches the Gradio app via `uv run --no-sync python gradio_app_voicedesign.py` (and `uv sync --extra ...`), merges stdout/stderr into a line log (`\r` also splits lines, ANSI stripped), and polls the API to reach `running`. On Windows the process tree goes into a Job Object with `KILL_ON_JOB_CLOSE` — uv spawns python which spawns another python, so killing the uv PID alone would orphan the server (`proc_windows.go` / `proc_other.go`).
- `_cmd/mockrock/` — Wails v3 app, **separate Go module** (`replace`d to the repo root). Go services:
  - `FileService` — directory open/refresh, TSV persistence (autosaves on every mutation), favorite/text updates, bulk rename, and a local media HTTP server whitelist (`127.0.0.1` + random port + token + path allowlist; audio is streamed to the frontend `<audio>` tag).
  - `TranscribeService` — single/batch whisper transcription in a background goroutine, progress via Wails events (`transcribe-progress`, `transcribe-complete`). All list mutations go through `FileService` lock-guarded helpers (`fileNames`/`setText`) — do not touch `listFile.Lines` directly from goroutines.
  - `SplitService` — splits a movie into dialogue WAVs via the `split` package, in a background goroutine, progress via Wails events (`split-progress`, `split-complete`). Cancellable: the context kills the running ffmpeg/whisper process. It reads the whisper binary/model/language from `TranscribeService`, so `TranscribePanel` pushes its settings to Go on every change.
  - `VoiceService` — person CRUD and TTS generation via `tts`, in a background goroutine, completion via the `voice-complete` event. Persons live in `%APPDATA%/mockrock/persons.json` because the TTS server has no speaker/naming API. Output WAVs are served to the frontend through `FileService.mediaURL` (adds the path to the media allowlist). Generated voices are added to the open list via `FileService.AddFile` → `audio.ListFile.Add` (copies the WAV into the list directory, registers the generated text as the transcription, refuses duplicates by hash, emits `list-changed`; like `Refresh`, it does not save while `LostFiles` is non-empty). `DeleteVoice` only trashes files generated in the current session, so the list copy is never touched. Reference audio is stored as `tts.RefWav{path, hash, size}` (legacy plain-string entries still decode and get hashes backfilled at startup). `FileService.RenameFiles` passes the old→new path map to `VoiceService.ApplyRenames` via `onRenamed`; paths changed outside the app are re-resolved by hash at generation time (`refwav.go`: open list → old dir's `list.tsv` → same-size files in the old dir). Paths are compared after `filepath.Clean`, case-insensitively on Windows. It also owns the TTS server process (`StartServer`/`StopServer`/`SyncServer`, events `voice-server-log` / `voice-server-state`) and stops it in `ServiceShutdown`; settings persist to `%APPDATA%/mockrock/voice.json`.
- `_cmd/mockrock/frontend/` — React + Vite. Generated bindings live in `frontend/bindings/` (gitignored; regenerate with `wails3 generate bindings -ts`); import via the `@bindings` alias.
  - TTS mode (toolbar toggle labelled "TTS"; code still says voice): `VoiceView` keeps the main area for text/caption input and the output history only; it portals its toolbar controls (person select, server state) into `#voice-toolbar` in `App`. Person editing (`PersonDialog`) and server settings/log (`ServerDialog`) are modals built on `Modal`, which keeps a stack so Esc closes only the topmost one. Server state is shared through the `useServer` hook. Playback volume is app-wide (`volume.tsx`, `useAudioVolume`).
- `_cmd/mp4split.go` — thin CLI over `split` (flag parsing and console output only; no logic of its own).
- `_cmd/version.go` — version propagation. `_cmd/mockrock/version` is the single source of truth; `go run _cmd/version.go [1.2.3 | -bump | -print]` rewrites `build/config.yml` and `frontend/package.json` to match (no args = resync). Run `wails3 update build-assets` afterwards for the platform info files.

### Key data flow

`ListFile` is the central data structure: it scans a directory for `*.OGG` / `*.wav` files (extension matched case-insensitively), hashes each file, and maintains a TSV (`list.tsv`) with columns hash / filename / duration / favorite / text / size / modtime. `Refresh()` reconciles the TSV against the current filesystem, preserving transcriptions for files that were renamed (matched by hash), and records diffs in `NewFiles` / `LostFiles`. Size and modtime act as a cache: files whose name/size/modtime are unchanged skip re-hashing. Older TSV layouts (≤5 columns, or the 3-column output of the old transcribe CLI) still load and are migrated on save.

### Movie split pipeline

`split.Run` → ffmpeg extracts a 16 kHz mono WAV → `whisper-cli -oj` returns timestamped segments → silence detected with ffmpeg `silencedetect` trims each segment inward → short/empty segments dropped → each segment cut from the **original** file (not the 16 kHz copy) so quality is kept → `list.tsv` written.

Things that are deliberate here:

- **Filenames are `HHMMSSmmm_text.wav`** (position of the speech in the video). Lexical order equals chronological order, which is what the app's name sort relies on. `-seq` restores plain numbering.
- **`-mc 0` is passed to whisper by default.** With whisper's default context carry-over, non-speech stretches make it repeat the previous line verbatim. `KeepContext` restores the old behavior.
- **whisper's segment starts bleed backwards** into preceding silence (the first segment always starts at 0), so silence trimming is on by default. It only ever trims inward, never extends.
- **The output directory must be empty of previous output.** Numbering restarts per video, so mixing runs produces duplicate prefixes and a `list.tsv` that only covers the last run. Both the CLI (`-f`) and the UI (a confirm dialog) require explicit consent to replace.

**Data preservation rule:** never drop existing transcriptions when reconciling — desktop `Refresh` deliberately skips auto-save when files are missing so the TSV keeps their records until the user saves.

## Language

README and code comments are in Japanese. UI text is English.
