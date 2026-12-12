// Package fetch は外部のツール・モデルを取得して置く（Mockrock が用意する環境の準備用）。
// 取得は path.part に書いてから置くので、途中で止まっても前に置いたものは壊れない。
// 止まった .part は次の取得で続きから取る（サーバが Range に応えるとき）
package fetch

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// File は取得するファイル。SHA256 が空なら確かめない
type File struct {
	URL    string
	SHA256 string
}

// Download は f を path へ取得する。progress は取得済みと全体のバイト数（全体が分からなければ -1）
func Download(ctx context.Context, f File, path string, progress func(done, total int64)) error {

	part := path + ".part"
	h := sha256.New()

	// 前回止まった分があれば、ハッシュを計算し直して続きから取る
	var have int64
	if fi, err := os.Stat(part); err == nil && f.SHA256 != "" {
		if err := hashFile(part, h); err == nil {
			have = fi.Size()
		} else {
			h.Reset()
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	flag := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	switch {
	case have > 0 && res.StatusCode == http.StatusPartialContent:
		flag = os.O_WRONLY | os.O_APPEND
	case have > 0 && res.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		// 取り終わっていた（確認の前に止まった）
		res.Body.Close()
		return finish(part, path, f, h)
	case res.StatusCode == http.StatusOK:
		have = 0
		h.Reset()
	default:
		return fmt.Errorf("download %s: %s", f.URL, res.Status)
	}

	total := int64(-1)
	if res.ContentLength >= 0 {
		total = have + res.ContentLength
	}

	out, err := os.OpenFile(part, flag, 0o644)
	if err != nil {
		return err
	}
	done := have
	buf := make([]byte, 256*1024)
	last := time.Time{}
	for {
		n, rerr := res.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				out.Close()
				return err
			}
			h.Write(buf[:n])
			done += int64(n)
			if time.Since(last) > 200*time.Millisecond {
				progress(done, total)
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			return rerr
		}
	}
	progress(done, total)
	if err := out.Close(); err != nil {
		return err
	}
	return finish(part, path, f, h)
}

func finish(part, path string, f File, h interface{ Sum([]byte) []byte }) error {
	if f.SHA256 != "" {
		if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, f.SHA256) {
			os.Remove(part)
			return fmt.Errorf("download %s: sha256 mismatch (got %s)", f.URL, got)
		}
	}
	return os.Rename(part, path)
}

func hashFile(path string, w io.Writer) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = io.Copy(w, in)
	return err
}

// ZipOptions は InstallZip の確認・展開の指定
type ZipOptions struct {
	// Commit があれば zip のコメントと一致するか確かめる（GitHub の archive はコミットが入る）
	Commit string
	// Strip なら先頭のディレクトリ（Irodori-TTS-<commit>/ や Release/）を外す
	Strip bool
	// Only があれば、そのパス（Strip の後・/ 区切り）だけを展開する
	Only []string
}

// InstallZip は f を取得して dst に展開する。zip は downloads\name.zip に置き、展開したら消す。
// 一時ディレクトリに展開してから dst と入れ替えるので、途中で止まっても dst は壊れない
func InstallZip(ctx context.Context, downloads, name string, f File, opt ZipOptions, dst string, progress func(done, total int64)) error {

	if err := os.MkdirAll(downloads, 0o755); err != nil {
		return err
	}
	zipPath := filepath.Join(downloads, name+".zip")
	if err := Download(ctx, f, zipPath, progress); err != nil {
		return err
	}
	defer os.Remove(zipPath)

	tmp := dst + ".tmp"
	os.RemoveAll(tmp)
	if err := Unzip(zipPath, tmp, opt); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := os.RemoveAll(dst); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// Unzip は src を dst に展開する
func Unzip(src, dst string, opt ZipOptions) error {

	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	if opt.Commit != "" && strings.TrimSpace(r.Comment) != opt.Commit {
		return fmt.Errorf("%s: unexpected archive (commit %q)", filepath.Base(src), r.Comment)
	}

	root, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	for _, zf := range r.File {
		name := zf.Name
		if opt.Strip {
			i := strings.Index(name, "/")
			if i < 0 {
				continue
			}
			name = name[i+1:]
		}
		if name == "" || (len(opt.Only) > 0 && !slices.Contains(opt.Only, name)) {
			continue
		}
		p := filepath.Join(root, filepath.FromSlash(name))
		// zip の中の ../ で外へ書かない
		if p != root && !strings.HasPrefix(p, root+string(os.PathSeparator)) {
			return fmt.Errorf("%s: invalid path %q", filepath.Base(src), zf.Name)
		}
		if zf.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := extractFile(zf, p); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(zf *zip.File, p string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	f, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, zf.Mode()|0o200)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, rc); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// IsFile はファイルがあるか
func IsFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}
