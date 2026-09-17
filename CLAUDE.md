# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

**mockrock** is a desktop app (Wails v3) for transcribing audio files (OGG/Vorbis and WAV). It lists audio files in a directory, plays them in the browser view, and stores transcription text in a TSV list file. Batch auto-transcription is available via whisper.cpp.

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

No test files exist in this project. No linter configuration.

## Architecture

- `audio/` — TSV list file management (`ListFile`, `Transcription`). Files are identified by SHA-256 hash, enabling rename tracking. No playback code here (playback happens in the frontend via `<audio>`).
- `transcribe/` — whisper.cpp integration: OGG→WAV conversion (mono, 16 kHz), whisper-cli invocation, result capture. Also detects and cuts dialogue segments out of video files (`DetectSegments` / `CutSegment`, used by `_cmd/mp4split.go`).
- `_cmd/mockrock/` — Wails v3 app, **separate Go module** (`replace`d to the repo root). Go services:
  - `FileService` — directory open/refresh, TSV persistence (autosaves on every mutation), favorite/text updates, bulk rename, and a local media HTTP server whitelist (`127.0.0.1` + random port + token + path allowlist; audio is streamed to the frontend `<audio>` tag).
  - `TranscribeService` — single/batch whisper transcription in a background goroutine, progress via Wails events (`transcribe-progress`, `transcribe-complete`). All list mutations go through `FileService` lock-guarded helpers (`fileNames`/`setText`) — do not touch `listFile.Lines` directly from goroutines.
  - `SplitService` — splits a movie into dialogue WAVs via the `split` package, in a background goroutine, progress via Wails events (`split-progress`, `split-complete`). Cancellable: the context kills the running ffmpeg/whisper process. It reads the whisper binary/model/language from `TranscribeService`, so `TranscribePanel` pushes its settings to Go on every change.
- `_cmd/mockrock/frontend/` — React + Vite. Generated bindings live in `frontend/bindings/` (gitignored; regenerate with `wails3 generate bindings -ts`); import via the `@bindings` alias.

### Key data flow

`ListFile` is the central data structure: it scans a directory for `*.OGG` / `*.wav` files (extension matched case-insensitively), hashes each file, and maintains a TSV (`list.tsv`) with columns hash / filename / duration / favorite / text / size / modtime. `Refresh()` reconciles the TSV against the current filesystem, preserving transcriptions for files that were renamed (matched by hash), and records diffs in `NewFiles` / `LostFiles`. Size and modtime act as a cache: files whose name/size/modtime are unchanged skip re-hashing. Older TSV layouts (≤5 columns, or the 3-column output of the old transcribe CLI) still load and are migrated on save.

**Data preservation rule:** never drop existing transcriptions when reconciling — desktop `Refresh` deliberately skips auto-save when files are missing so the TSV keeps their records until the user saves.

## Language

README and code comments are in Japanese. UI text is English.
