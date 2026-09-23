package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/secondarykey/mockrock/audio"
	"github.com/secondarykey/mockrock/tts"
)

// 参照音声はパス・ハッシュ・サイズで持つ。
// 一覧の Rename Files はパスの対応を直接受け取って置き換え（ApplyRenames）、
// それ以外（エクスプローラでのリネーム・移動）は生成時にハッシュで引き当て直す（resolveRefWavs）。

// fillRefWav は実在するファイルのハッシュとサイズを補う。変わったら true
func fillRefWav(r *tts.RefWav) bool {
	fi, err := os.Stat(r.Path)
	if err != nil || fi.IsDir() {
		return false
	}
	if r.Hash != "" && r.Size == fi.Size() {
		return false
	}
	h := audio.CreateHash(r.Path)
	if h == "" {
		return false
	}
	r.Hash = h
	r.Size = fi.Size()
	return true
}

// resolveRefWavs は参照音声のパスを確かめ、見つからないものはハッシュで探し直す。
// 見つかったパスやハッシュは person に反映し、変更があれば changed を返す
func (s *VoiceService) resolveRefWavs(person *tts.Person) (changed bool, err error) {
	for i := range person.RefWavs {
		r := &person.RefWavs[i]
		if fi, statErr := os.Stat(r.Path); statErr == nil && !fi.IsDir() {
			if fillRefWav(r) {
				changed = true
			}
			continue
		}
		if r.Hash == "" {
			return changed, fmt.Errorf("reference audio not found: %s", filepath.Base(r.Path))
		}
		p := s.findByHash(r.Hash, r.Size, filepath.Dir(r.Path))
		if p == "" {
			return changed, fmt.Errorf("reference audio not found: %s", filepath.Base(r.Path))
		}
		r.Path = p
		changed = true
	}
	return changed, nil
}

// findByHash はハッシュが一致するファイルを探す。
// 開いている一覧 → 元のディレクトリの list.tsv → 元のディレクトリの同サイズのファイル の順
func (s *VoiceService) findByHash(hash string, size int64, oldDir string) string {

	if p := s.fileSvc.pathByHash(hash); p != "" {
		return p
	}

	if lf, err := audio.Load(filepath.Join(oldDir, "list.tsv")); err == nil {
		for _, l := range lf.Lines {
			if l.Hash != hash {
				continue
			}
			p := filepath.Join(oldDir, l.FileName)
			if audio.CreateHash(p) == hash {
				return p
			}
		}
	}

	entries, err := os.ReadDir(oldDir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() || !audio.IsAudioFile(e.Name()) {
			continue
		}
		if size > 0 {
			if fi, err := e.Info(); err != nil || fi.Size() != size {
				continue
			}
		}
		p := filepath.Join(oldDir, e.Name())
		if audio.CreateHash(p) == hash {
			return p
		}
	}
	return ""
}

// ApplyRenames は一覧の Rename Files の結果（旧パス → 新パス）を人物の参照音声へ反映する
func (s *VoiceService) ApplyRenames(renames map[string]string) {
	n, err := s.store.ReplaceRefPaths(renames)
	if err != nil {
		fmt.Println("update reference audio paths:", err)
		return
	}
	if n > 0 {
		s.emitPersonsChanged()
	}
}
