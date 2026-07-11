# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

**mockrock** is a Go CLI tool for transcribing audio files (OGG/Vorbis). It provides an interactive console for playing audio files in a directory and entering transcription text, stored in TSV list files. There is also a partially implemented web UI mode.

## Build & Run

The mains under `_cmd/` are standalone tools: multiple `main()` functions share a directory, so `go build ./_cmd/` does NOT compile. Run each tool as a single file with `go run` (see README.md "ツール群" for the full list):

```bash
# Console mode (interactive, reads from stdin)
go run _cmd/main.go [dir]

# Web server mode
go run _cmd/mockrock/main.go -s localhost -p 8080

# Batch transcription via whisper.cpp (normal package — buildable)
go build -o transcribe.exe ./_cmd/transcribe/

# Desktop app (separate Go module, Wails v3; needs frontend/dist built)
cd _cmd/desktop && wails3 build

# Verify library packages
go build ./... && go vet ./...
```

No test files exist in this project. The project uses Go 1.18 with no linter configuration.

## Architecture

The project has two entry points and operates in two modes:

- **Console mode** (`_cmd/main.go` → `mockrock.Transcription()`) — Interactive REPL with two sub-modes:
  - **Command mode** — File management: `ls`, `save`, `create`, `change`, `copy`, `rename`, `refresh`, `play`, and settings (`current`, `autosave`, `loop`, `continue`)
  - **Transcription mode** — Enter `tran` to start; plays audio and accepts text input. `n`/`p`/`r` for next/prev/replay, any other input sets the transcription value

- **Web mode** (`_cmd/mockrock/main.go` → `mockrock.Listen()`) — HTTP server with embedded templates serving `/`, `/api/search/`, `/api/play/` endpoints

### Package structure

- `audio/` — OGG/Vorbis playback via ebiten audio engine (`Player`) and TSV list file management (`ListFile`, `Transcription`). Files are identified by SHA-256 hash, enabling rename tracking.
- `console/` — Interactive REPL loop, command parsing, and custom `fmt.Formatter` implementations (`RuneFormat` for CJK-aware string formatting, `DurationFormat` for time display)
- `config/` — Global config with functional options pattern
- `handler/` — HTTP handlers with embedded templates (`_embed/`)

### Key data flow

`ListFile` is the central data structure: it scans a directory for `*.OGG` files, hashes each file, and maintains a TSV (`list.tsv`) with columns hash / filename / duration / favorite / text / size / modtime. `Refresh()` reconciles the TSV against the current filesystem, preserving transcriptions for files that were renamed (matched by hash). Size and modtime act as a cache: files whose name/size/modtime are unchanged skip re-hashing on startup. Older TSV layouts (≤5 columns, or the 3-column output of the transcribe command) still load and are migrated on save.

## Language

README and code comments are in Japanese. User-facing console messages are mixed Japanese/English.
