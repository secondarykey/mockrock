package handler

import (
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type SearchResponse struct {
	Dir   string   `json:"directory"`
	Files []string `json:"files"`
}

func searchHandler(w http.ResponseWriter, r *http.Request) {

	//"/api/search/{dir}/{ext}"
	dir := getId(r, 4)
	if dir == "" {
		writeErrorJSON(w, fmt.Errorf("URL Parse(directory) error"), 400)
		return
	}
	ext := getId(r, 5)
	if ext == "" {
		writeErrorJSON(w, fmt.Errorf("URL Parse(extension) error"), 400)
		return
	}

	s := filepath.Join(dir, "*."+ext)

	files, err := filepath.Glob(s)
	if err != nil {
		writeErrorJSON(w, err, 500)
		return
	}

	if len(files) <= 0 {
		writeErrorJSON(w, fmt.Errorf("Files Not Found[%s]", s), 404)
		return
	}

	names := make([]string, len(files))
	for idx, f := range files {
		n := filepath.Base(f)
		names[idx] = n
	}

	sort.Slice(names, func(i, j int) bool {
		n1 := names[i]
		n2 := names[j]

		i1, err1 := strconv.Atoi(n1[:strings.Index(n1, ".")])
		i2, err2 := strconv.Atoi(n2[:strings.Index(n2, ".")])

		if err1 != nil && err2 != nil {
			return n1 < n2
		} else if err1 != nil {
			return false
		} else if err2 != nil {
			return true
		}

		return i1 < i2
	})

	var result SearchResponse
	result.Dir = dir
	result.Files = names

	writeJSON(w, &result)
}
