package main

import (
	"fmt"
	"os"

	"github.com/secondarykey/mockrock"
)

func main() {
	dir := "voice"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	err := mockrock.Transcription(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mockrock.Transcription() error\n%+v", err)
	}
}
