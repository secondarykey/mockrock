package audio

import (
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/jfreymuth/oggvorbis"
	"golang.org/x/xerrors"
)

const defaultListFile = "list.tsv"

func InitListFile(dir string) (*ListFile, error) {

	fn := filepath.Join(dir, defaultListFile)
	rtn := NewListFile(fn)

	if _, err := os.Stat(fn); err != nil {
		err = rtn.Create()
		if err != nil {
			return nil, xerrors.Errorf("ListFile.Create() error: %w", err)
		}
	} else {
		err = rtn.Load()
		if err != nil {
			return nil, xerrors.Errorf("ListFile.Load() error: %w", err)
		}

		err = rtn.Refresh()
		if err != nil {
			return rtn, xerrors.Errorf("ListFile.Refresh() error: %w", err)
		}
	}

	return rtn, nil
}

func Create(fn string) (*ListFile, error) {
	rtn := NewListFile(fn)
	err := rtn.Create()
	if err != nil {
		return nil, xerrors.Errorf("ListFile.Create() error: %w", err)
	}
	return rtn, nil
}

func Load(fn string) (*ListFile, error) {
	rtn := NewListFile(fn)
	err := rtn.Load()
	if err != nil {
		return nil, xerrors.Errorf("ListFile.Load() error: %w", err)
	}
	return rtn, nil
}

func CreateHash(fn string) string {

	b, err := os.ReadFile(fn)
	if err != nil {
		log.Println(err)
		return ""
	}

	v := sha256.Sum256(b)
	return fmt.Sprintf("%x", v)
}

type ListFile struct {
	Path    string
	Lines   []*Transcription
	workMap map[string]*Transcription
}

type Transcription struct {
	Hash     string
	FileName string
	Duration float64
	Favorite bool
	Text     string
}

func (t *Transcription) toLine() []string {
	fav := ""
	if t.Favorite {
		fav = "1"
	}
	dur := ""
	if t.Duration > 0 {
		dur = strconv.FormatFloat(t.Duration, 'f', 1, 64)
	}
	return []string{t.Hash, t.FileName, dur, fav, t.Text}
}

func NewListFile(fn string) *ListFile {
	var f ListFile
	f.Path = fn
	return &f
}

func NewTranscription(rec []string) *Transcription {
	var t Transcription
	switch {
	case len(rec) >= 5:
		t.Hash = rec[0]
		t.FileName = rec[1]
		t.Duration, _ = strconv.ParseFloat(rec[2], 64)
		t.Favorite = rec[3] == "1"
		t.Text = rec[4]
	case len(rec) == 4:
		t.Hash = rec[0]
		t.FileName = rec[1]
		t.Favorite = rec[2] == "1"
		t.Text = rec[3]
	case len(rec) == 3:
		t.FileName = rec[1]
		t.Text = rec[2]
	}
	return &t
}

func LoadTranscription(fn string) *Transcription {
	var t Transcription

	code := CreateHash(fn)
	if code == "" {
		return nil
	}

	t.Hash = code
	t.FileName = filepath.Base(fn)
	t.Text = ""
	t.Duration = OggDuration(fn)
	return &t
}

func OggDuration(fn string) float64 {
	f, err := os.Open(fn)
	if err != nil {
		return 0
	}
	defer f.Close()

	r, err := oggvorbis.NewReader(f)
	if err != nil {
		return 0
	}
	samples := r.Length()
	rate := r.SampleRate()
	if rate == 0 {
		return 0
	}
	return float64(samples) / float64(rate)
}

func (f *ListFile) Load() error {

	if _, err := os.Stat(f.Path); err != nil {
		return xerrors.Errorf("exists error: %w", err)
	}

	fp, err := os.Open(f.Path)
	if err != nil {
		return xerrors.Errorf("os.Open() error: %w", err)
	}
	defer fp.Close()

	r := csv.NewReader(fp)
	r.Comma = '\t'
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		return xerrors.Errorf("csv.ReadAll() error: %w", err)
	}

	// transcribe コマンド出力のヘッダー行をスキップ
	if len(records) > 0 && len(records[0]) >= 2 && records[0][0] == "No" {
		records = records[1:]
	}

	dir := filepath.Dir(f.Path)
	f.Lines = make([]*Transcription, len(records))
	f.workMap = make(map[string]*Transcription)
	for idx, rec := range records {
		tran := NewTranscription(rec)
		if tran.Hash == "" && tran.FileName != "" {
			tran.Hash = CreateHash(filepath.Join(dir, tran.FileName))
		}
		f.Lines[idx] = tran
		f.workMap[tran.Hash] = tran
	}

	//f.Save()

	return nil
}

func (f *ListFile) Save() error {

	fp, err := os.Create(f.Path)
	if err != nil {
		return xerrors.Errorf("os.Create() error: %w", err)
	}
	defer fp.Close()

	w := csv.NewWriter(fp)
	w.Comma = '\t'

	defer w.Flush()

	for _, tran := range f.Lines {
		w.Write(tran.toLine())
	}
	return nil
}

// findOGGFiles returns all files in dir with a ".ogg" extension,
// matched case-insensitively (so both "*.OGG" and "*.ogg" are found).
func findOGGFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, xerrors.Errorf("os.ReadDir() error: %w", err)
	}

	files := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if !strings.EqualFold(filepath.Ext(e.Name()), ".ogg") {
			continue
		}
		files = append(files, filepath.Join(dir, e.Name()))
	}
	sort.Strings(files)
	return files, nil
}

func (f *ListFile) Create() error {

	dir := filepath.Dir(f.Path)

	files, err := findOGGFiles(dir)
	if err != nil {
		return xerrors.Errorf("findOGGFiles() error:%w", err)
	}

	f.Lines = make([]*Transcription, len(files))
	f.workMap = make(map[string]*Transcription)

	for idx, file := range files {
		t := LoadTranscription(file)
		f.Lines[idx] = t
		f.workMap[t.Hash] = t
	}
	return f.Save()
}

func (f *ListFile) Rename() error {

	dir := f.Dir()

	for idx, line := range f.Lines {

		fmt.Printf("\r %05d/%05d", idx+1, len(f.Lines))

		org := filepath.Join(dir, line.FileName)
		if _, err := os.Stat(org); err != nil {
			return xerrors.Errorf("not found audio file: %w", err)
		}

		nf := fmt.Sprintf("%05d_%s.OGG", idx+1, line.Text)

		nn := filepath.Join(dir, nf)
		if org != nn {
			err := os.Rename(org, nn)
			if err != nil {
				return xerrors.Errorf("rename error: %w", err)
			}
		}

		line.FileName = nf
	}
	fmt.Println()
	return f.Save()
}

var ErrLost = fmt.Errorf("missing files exist.")
var ErrRegister = fmt.Errorf("new files.")

func (f *ListFile) Refresh() error {

	dir := filepath.Dir(f.Path)

	files, err := findOGGFiles(dir)
	if err != nil {
		return xerrors.Errorf("findOGGFiles() error:%w", err)
	}

	oldList := f.Lines
	oldMap := f.workMap

	f.Lines = make([]*Transcription, len(files))
	f.workMap = make(map[string]*Transcription)

	hit := make(map[string]*Transcription)
	newFiles := make([]string, 0)

	for idx, file := range files {

		t := LoadTranscription(file)
		f.Lines[idx] = t
		f.workMap[t.Hash] = t

		old, ok := oldMap[t.Hash]
		if ok {
			t.Text = old.Text
			t.Favorite = old.Favorite
			if t.Duration == 0 {
				t.Duration = old.Duration
			}
			hit[t.Hash] = old
		} else {
			newFiles = append(newFiles, t.FileName)
		}
	}

	err = nil
	if len(newFiles) != 0 {
		err = ErrRegister
		fmt.Println("new files ---------------------")
		for _, n := range newFiles {
			fmt.Println("  " + n)
		}
		fmt.Println("-------------------------------")
	}

	if len(hit) != len(oldMap) {

		fmt.Println("lost files --------------------")
		err = ErrLost

		for _, old := range oldList {
			if _, ok := hit[old.Hash]; !ok {
				fmt.Println("  " + old.FileName)
			}
		}
		fmt.Println("-------------------------------")
	}

	return err
}

func (f *ListFile) FileName() string {
	return filepath.Base(f.Path)
}

func (f *ListFile) Dir() string {
	return filepath.Dir(f.Path)
}
