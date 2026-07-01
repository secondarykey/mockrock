package handler

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"

	"github.com/secondarykey/mockrock/config"
)

//go:embed _embed
var orgEmbed embed.FS

var static fs.FS

func init() {
	var err error
	static, err = fs.Sub(orgEmbed, "_embed")
	if err != nil {
		panic(err)
	}
}

func Register() error {
	http.HandleFunc("/", indexHandler)
	http.HandleFunc("/api/search/", searchHandler)
	http.HandleFunc("/api/play/", playHandler)
	return nil
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	t, err := template.ParseFS(static, "index.tmpl")
	if err != nil {
		panic(err.Error())
	}

	conf := config.Get()
	dir := conf.Dir

	if dir == "" {
		dir = getDefaultDir()
	}

	dto := struct {
		Dir string
		Ext string
	}{dir, "OGG"}

	if err := t.Execute(w, dto); err != nil {
		panic(err.Error())
	}
}

func getDefaultDir() string {
	if runtime.GOOS == "windows" {
		return os.Getenv("USERPROFILE")
	} else {
		return os.Getenv("HOME")
	}
}

func writeJSON(w http.ResponseWriter, v interface{}) {

	w.WriteHeader(200)

	b, err := json.Marshal(v)
	if err != nil {
		log.Println("json.Unmarshal() error:", err)
	}

	w.Header().Add("Content-Type", "application/json")

	_, err = w.Write(b)
	if err != nil {
		log.Println("Writer.Write() error:", err)
	}
}

type ErrorJSON struct {
	Message string `json:"message"`
	Stack   string `json:"stack"`
}

func writeErrorJSON(w http.ResponseWriter, err error, status int) {

	msg := err.Error()
	detail := fmt.Sprintf("%+v", err)

	log.Println(msg)

	var j ErrorJSON
	j.Message = msg
	j.Stack = detail

	b, jerr := json.Marshal(&j)
	if jerr != nil {
		log.Println("json.Unmarshal() error:", jerr)
	}

	w.Header().Add("Content-Type", "application/json")

	w.WriteHeader(status)
	_, err = w.Write(b)
	if err != nil {
		log.Println("Writer.Write() error:", err)
	}
}

func getId(r *http.Request, depth int) string {

	urlObj := r.URL
	p := urlObj.Path

	s := strings.Split(p, "/")

	if len(s) < depth {
		log.Printf("URL parse error(%d): [%s]", depth, p)
		return ""
	}

	id := s[depth-1]
	dir, err := url.QueryUnescape(id)
	if err != nil {
		log.Printf("Query unescape error: [%s]", id)
		return ""
	}

	return dir
}
