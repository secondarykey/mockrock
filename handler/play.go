package handler

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/secondarykey/mockrock/audio"
)

type PlayResponse struct {
	Dir    string `json:"directory"`
	Name   string `json:"name"`
	Length int64  `json:"length"`
}

func playHandler(w http.ResponseWriter, r *http.Request) {

	//"/api/play/{dir}/{name}"
	dir := getId(r, 4)
	if dir == "" {
		writeErrorJSON(w, fmt.Errorf("URL Parse(directory) error"), 400)
		return
	}

	name := getId(r, 5)
	if name == "" {
		writeErrorJSON(w, fmt.Errorf("URL Parse(name) error"), 400)
		return
	}

	fn := filepath.Join(dir, name)
	if _, err := os.Stat(fn); err != nil {
		writeErrorJSON(w, err, 400)
		return
	}

	player, err := audio.NewPlayer(fn)
	if err != nil {
		writeErrorJSON(w, err, 500)
		return
	}

	player.Play()
	defer player.Close()

	time.Sleep(player.Total())

	var res PlayResponse
	res.Name = name
	//res.Length = leng
	res.Dir = dir

	writeJSON(w, &res)
}
