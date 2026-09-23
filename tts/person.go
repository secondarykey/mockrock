package tts

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Person は音声を作成する人物。
// Irodori-TTS には話者を登録・命名する API がないため、名称を含めてこちらで管理する。
type Person struct {
	// ID は UUID v7（作成順に並ぶ）
	ID   string `json:"id"`
	Name string `json:"name"`
	// Caption は声質の説明。生成時のキャプションの前に付ける
	Caption string `json:"caption"`
	// Seed を固定すると同じキャプションで声がぶれにくくなる（空ならランダム）
	Seed string `json:"seed"`
	// RefWavs は参照音声。指定するとその声に寄せる
	RefWavs []RefWav  `json:"refWavs"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// RefWav は参照音声。パスが変わっても（リネーム・移動）ハッシュとサイズで引き当て直せるようにする
type RefWav struct {
	Path string `json:"path"`
	// Hash は内容の SHA-256（一覧の list.tsv と同じ値）
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

// UnmarshalJSON は旧形式（パスの文字列だけ）も読めるようにする
func (r *RefWav) UnmarshalJSON(b []byte) error {
	var path string
	if err := json.Unmarshal(b, &path); err == nil {
		*r = RefWav{Path: path}
		return nil
	}
	type plain RefWav
	return json.Unmarshal(b, (*plain)(r))
}

// clone は参照音声のスライスも複製したコピーを返す（呼び出し側の変更をストアへ漏らさない）
func (p Person) clone() Person {
	p.RefWavs = append([]RefWav(nil), p.RefWavs...)
	return p
}

// RefPaths は参照音声のパスを返す
func (p Person) RefPaths() []string {
	paths := make([]string, len(p.RefWavs))
	for i, r := range p.RefWavs {
		paths[i] = r.Path
	}
	return paths
}

// PersonStore は人物を JSON ファイルで保持する
type PersonStore struct {
	path    string
	mu      sync.Mutex
	persons []*Person
}

// OpenPersonStore はファイルを読み込む（無ければ空で開始する）
func OpenPersonStore(path string) (*PersonStore, error) {
	s := &PersonStore{path: path}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(b, &s.persons); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return s, nil
}

// List は人物の一覧（コピー）を返す
func (s *PersonStore) List() []Person {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := make([]Person, len(s.persons))
	for i, p := range s.persons {
		list[i] = p.clone()
	}
	return list
}

// Get は ID で人物を返す
func (s *PersonStore) Get(id string) (Person, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.find(id); p != nil {
		return p.clone(), true
	}
	return Person{}, false
}

// Save は ID が空なら新規作成、あれば更新して保存する
func (s *PersonStore) Save(p Person) (Person, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if p.ID == "" {
		id, err := NewUUIDv7()
		if err != nil {
			return Person{}, err
		}
		p.ID = id
		p.Created = now
		p.Updated = now
		cp := p.clone()
		s.persons = append(s.persons, &cp)
	} else {
		cur := s.find(p.ID)
		if cur == nil {
			return Person{}, fmt.Errorf("person not found: %s", p.ID)
		}
		p.Created = cur.Created
		p.Updated = now
		*cur = p.clone()
	}
	if err := s.write(); err != nil {
		return Person{}, err
	}
	return p, nil
}

// ReplaceRefPaths は参照音声のパスを置き換える（old → new）。置き換えた件数を返す
func (s *PersonStore) ReplaceRefPaths(renames map[string]string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	byKey := make(map[string]string, len(renames))
	for o, n := range renames {
		byKey[pathKey(o)] = n
	}

	n := 0
	for _, p := range s.persons {
		for i, r := range p.RefWavs {
			if np, ok := byKey[pathKey(r.Path)]; ok && np != r.Path {
				p.RefWavs[i].Path = np
				n++
			}
		}
	}
	if n == 0 {
		return 0, nil
	}
	return n, s.write()
}

// pathKey はパスの比較用の表記（区切り文字をそろえ、Windows では大文字小文字を区別しない）
func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// Delete は人物を削除する
func (s *PersonStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.persons {
		if p.ID == id {
			s.persons = append(s.persons[:i], s.persons[i+1:]...)
			return s.write()
		}
	}
	return fmt.Errorf("person not found: %s", id)
}

func (s *PersonStore) find(id string) *Person {
	for _, p := range s.persons {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// write は一時ファイル経由で書き換える（途中で落ちても元のファイルを壊さない）
func (s *PersonStore) write() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.persons, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// NewUUIDv7 は RFC 9562 の UUID v7 を返す
func NewUUIDv7() (string, error) {
	var u [16]byte
	if _, err := rand.Read(u[:]); err != nil {
		return "", err
	}
	ms := uint64(time.Now().UnixMilli())
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], ms)
	copy(u[0:6], ts[2:8])
	u[6] = (u[6] & 0x0f) | 0x70 // version 7
	u[8] = (u[8] & 0x3f) | 0x80 // variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16]), nil
}
