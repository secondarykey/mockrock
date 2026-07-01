package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/secondarykey/mockrock/transcribe"
)

func main() {

	var cfg transcribe.Config

	flag.StringVar(&cfg.Whisper, "whisper", "whisper-cli", "Path to whisper.cpp CLI binary")
	flag.StringVar(&cfg.Model, "model", "", "Path to whisper model file (required)")
	flag.StringVar(&cfg.Lang, "lang", "ja", "Language code")
	flag.StringVar(&cfg.Output, "output", "", "Output TSV file path (default: <dir>/list.tsv)")
	flag.Parse()

	if cfg.Model == "" {
		fmt.Fprintln(os.Stderr, "Error: -model is required")
		fmt.Fprintln(os.Stderr, "Usage: transcribe -model <model.bin> <directory> [-lang ja]")
		os.Exit(1)
	}

	args := flag.Args()
	if len(args) > 0 {
		cfg.Dir = args[0]
	} else {
		cfg.Dir = "."
	}

	if cfg.Output == "" {
		cfg.Output = filepath.Join(cfg.Dir, "list.tsv")
	}

	if err := transcribe.Run(&cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
