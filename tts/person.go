package tts

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	// RefWavs は参照音声（ローカルパス）。指定するとその声に寄せる
	RefWavs []string  `json:"refWavs"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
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
		list[i] = *p
	}
	return list
}

// Get は ID で人物を返す
func (s *PersonStore) Get(id string) (Person, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.find(id); p != nil {
		return *p, true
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
		s.persons = append(s.persons, &p)
	} else {
		cur := s.find(p.ID)
		if cur == nil {
			return Person{}, fmt.Errorf("person not found: %s", p.ID)
		}
		p.Created = cur.Created
		p.Updated = now
		*cur = p
	}
	if err := s.write(); err != nil {
		return Person{}, err
	}
	return p, nil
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
