package audio

import (
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"path/filepath"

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
	Hash        string
	FileName    string
	Value       string
	Description string
}

func (t *Transcription) toLine() []string {
	return []string{t.Hash, t.FileName, t.Value, t.Description}
}

func NewListFile(fn string) *ListFile {
	var f ListFile
	f.Path = fn
	return &f
}

func NewTranscription(rec []string) *Transcription {
	var t Transcription
	if len(rec) == 4 {
		t.Hash = rec[0]
		t.FileName = rec[1]
		t.Value = rec[2]
		t.Description = rec[3]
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
	t.Value = "not entered yet."
	t.Description = ""
	return &t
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
	records, err := r.ReadAll()
	if err != nil {
		return xerrors.Errorf("csv.ReadAll() error: %w", err)
	}

	f.Lines = make([]*Transcription, len(records))
	f.workMap = make(map[string]*Transcription)
	for idx, rec := range records {
		tran := NewTranscription(rec)
		/*
			        //revalue
						n := tran.FileName
						i := strings.Index(n, "_")
						v := n[i+1 : len(n)-4]
						tran.Value = v
		*/
		/*
			   //rehash
			dir := filepath.Dir(f.Path)
			tran.Hash = CreateHash(filepath.Join(dir, tran.FileName))

		*/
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

func (f *ListFile) Create() error {

	dir := filepath.Dir(f.Path)
	ext := "*.OGG"

	p := filepath.Join(dir, ext)
	files, err := filepath.Glob(p)
	if err != nil {
		return xerrors.Errorf("os.ReadDir() error:%w", err)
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

		nf := fmt.Sprintf("%05d_%s.OGG", idx+1, line.Value)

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
	ext := "*.OGG"

	p := filepath.Join(dir, ext)
	files, err := filepath.Glob(p)
	if err != nil {
		return xerrors.Errorf("os.ReadDir() error:%w", err)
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
			t.Value = old.Value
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
