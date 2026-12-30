package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/secondarykey/mockrock/audio"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type FileInfo struct {
	Index    int     `json:"index"`
	FileName string  `json:"fileName"`
	Value    string  `json:"value"`
	Hash     string  `json:"hash"`
	Duration float64 `json:"duration"`
	Favorite bool    `json:"favorite"`
}

// RefreshResult はディレクトリとTSVの照合結果
// LostFiles がある場合は保存されていない（保存すると欠落分の記録が消えるため）
type RefreshResult struct {
	Files     []FileInfo `json:"files"`
	NewFiles  []string   `json:"newFiles"`
	LostFiles []string   `json:"lostFiles"`
}

type FileService struct {
	listFile *audio.ListFile
	port     int
	secret   string
	mu       *sync.RWMutex
	allowed  map[string]struct{}

	//listFileへのアクセス保護（UIスレッドと文字起こしgoroutineの競合対策）
	dataMu sync.Mutex

	// held は、見つからないファイルがあるために保存を見送っている編集があるか。
	// 終了時の確認（main.go の WindowClosing のフック）がロックを取らずに読めるよう atomic にする
	held atomic.Bool
	// quitting は終了の確認が済んだか（済んだら WindowClosing で止めない）
	quitting atomic.Bool

	// onRenamed は Rename Files の結果（旧パス → 新パス）を受け取る（人物の参照音声の追随用）
	onRenamed func(map[string]string)
	// transcribing は一括文字起こしが動いているか。動いている間は行を消さない
	// （文字起こしは開始時の一覧の番号で結果を書くので、行がずれると別のファイルに書いてしまう）
	transcribing func() bool
}

func NewFileService(port int, secret string, mu *sync.RWMutex, allowed map[string]struct{}) *FileService {
	return &FileService{
		port:    port,
		secret:  secret,
		mu:      mu,
		allowed: allowed,
	}
}

func (s *FileService) OpenDirectory(dir string) (*RefreshResult, error) {

	//読込と同時にファイルシステムと照合する（リネームはハッシュで追跡される）
	lf, err := audio.InitListFile(dir)
	if err != nil && !errors.Is(err, audio.ErrRegister) && !errors.Is(err, audio.ErrLost) {
		return nil, fmt.Errorf("%s: %w", T("go.error.openList"), err)
	}

	s.dataMu.Lock()
	defer s.dataMu.Unlock()

	s.listFile = lf
	s.registerAllowed()
	//開き直すと溜めていた編集は読み込み直した list.tsv で置き換わる
	s.setHeld(false)

	//欠落ファイルがなければ差分を保存する
	if !errors.Is(err, audio.ErrLost) && len(lf.NewFiles) > 0 {
		if serr := lf.Save(); serr != nil {
			return nil, fmt.Errorf("%s: %w", T("go.error.saveList"), serr)
		}
	}

	return s.toRefreshResult(), nil
}

// Refresh はディレクトリを再スキャンしてTSVと照合する
// 文字起こし済みの値はハッシュ一致で引き継がれる（リネーム追跡）
func (s *FileService) Refresh() (*RefreshResult, error) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return nil, errorT("go.error.noDirectory")
	}

	err := s.listFile.Refresh()
	if err != nil && !errors.Is(err, audio.ErrRegister) && !errors.Is(err, audio.ErrLost) {
		return nil, fmt.Errorf("%s: %w", T("go.error.refresh"), err)
	}

	s.registerAllowed()

	//欠落ファイルがある場合は保存しない（保存すると欠落分の記録が消えるため）
	if !errors.Is(err, audio.ErrLost) {
		if serr := s.listFile.Save(); serr != nil {
			return nil, fmt.Errorf("%s: %w", T("go.error.saveList"), serr)
		}
		s.setHeld(false)
	}

	return s.toRefreshResult(), nil
}

// RenameFiles は文字起こしテキストを元に全ファイルを「00001_テキスト.拡張子」形式へ一括リネームする
func (s *FileService) RenameFiles() ([]FileInfo, error) {
	renames := map[string]string{}
	infos, err := s.renameFiles(renames)

	//途中で失敗してもリネーム済みの分は反映する
	if len(renames) > 0 && s.onRenamed != nil {
		s.onRenamed(renames)
	}
	return infos, err
}

func (s *FileService) renameFiles(renames map[string]string) ([]FileInfo, error) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return nil, errorT("go.error.noDirectory")
	}

	dir := s.listFile.Dir()
	before := make(map[*audio.Transcription]string, len(s.listFile.Lines))
	for _, l := range s.listFile.Lines {
		before[l] = l.FileName
	}

	err := s.listFile.Rename()

	for _, l := range s.listFile.Lines {
		if old := before[l]; old != "" && old != l.FileName {
			renames[filepath.Join(dir, old)] = filepath.Join(dir, l.FileName)
		}
	}

	//途中で失敗しても、変更できた分のファイル名は残す
	if len(renames) > 0 {
		if serr := s.autosave(); serr != nil && err == nil {
			err = serr
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", T("go.error.rename"), err)
	}

	s.registerAllowed()
	return s.toFileInfos(), nil
}

// pathByHash は開いている一覧からハッシュが一致するファイルのパスを返す
func (s *FileService) pathByHash(hash string) string {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return ""
	}
	for _, l := range s.listFile.Lines {
		if l.Hash == hash {
			p := filepath.Join(s.listFile.Dir(), l.FileName)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// registerAllowed は現在の一覧を配信許可リストへ登録する（dataMu保持中に呼ぶこと）
func (s *FileService) registerAllowed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, line := range s.listFile.Lines {
		path := filepath.Join(s.listFile.Dir(), line.FileName)
		s.allowed[path] = struct{}{}
	}
}

// mediaURL は一覧外のファイル（作成した音声など）を配信許可して URL を返す
func (s *FileService) mediaURL(path string) string {
	s.mu.Lock()
	s.allowed[path] = struct{}{}
	s.mu.Unlock()
	return buildFileURL(s.port, s.secret, path)
}

// toRefreshResult はdataMu保持中に呼ぶこと
func (s *FileService) toRefreshResult() *RefreshResult {
	return &RefreshResult{
		Files:     s.toFileInfos(),
		NewFiles:  s.listFile.NewFiles,
		LostFiles: s.listFile.LostFiles,
	}
}

func (s *FileService) SelectDirectory(ctx context.Context) (string, error) {
	owner, end, ok := beginDialog(ctx)
	if !ok {
		return "", nil
	}
	defer end()
	dlg := application.Get().Dialog.OpenFile().AttachToWindow(owner)
	dlg.CanChooseDirectories(true)
	dlg.CanChooseFiles(false)
	return dialogPath(dlg.PromptForSingleSelection())
}

func (s *FileService) GetFiles() []FileInfo {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return nil
	}
	return s.toFileInfos()
}

func (s *FileService) GetFileURL(index int) (string, error) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return "", errorT("go.error.noDirectory")
	}
	if index < 0 || index >= len(s.listFile.Lines) {
		return "", errorT("go.error.indexOutOfRange")
	}
	line := s.listFile.Lines[index]
	path := filepath.Join(s.listFile.Dir(), line.FileName)
	return buildFileURL(s.port, s.secret, path), nil
}

// AddFile は一覧の外の音声ファイル（音声作成の結果など）を一覧のディレクトリへコピーし、
// text を文字起こしとして追加する。一覧の変更は list-changed イベントで通知する
func (s *FileService) AddFile(src, text string) (*FileInfo, error) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return nil, errorT("go.error.noDirectory")
	}

	if _, err := s.listFile.Add(src, text); err != nil {
		return nil, err
	}
	s.registerAllowed()

	if err := s.autosave(); err != nil {
		return nil, fmt.Errorf("%s: %w", T("go.error.saveList"), err)
	}

	application.Get().Event.Emit("list-changed")

	info := s.toFileInfos()[len(s.listFile.Lines)-1]
	return &info, nil
}

func (s *FileService) UpdateValue(index int, value string) error {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return errorT("go.error.noDirectory")
	}
	if index < 0 || index >= len(s.listFile.Lines) {
		return errorT("go.error.indexOutOfRange")
	}
	s.listFile.Lines[index].Text = value

	return s.autosave()
}

// DeleteFile は index のファイルをごみ箱へ移し、一覧から外す。残った一覧を返す
func (s *FileService) DeleteFile(index int) ([]FileInfo, error) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return nil, errorT("go.error.noDirectory")
	}
	if s.transcribing != nil && s.transcribing() {
		return nil, errorT("go.error.transcribing")
	}
	if index < 0 || index >= len(s.listFile.Lines) {
		return nil, errorT("go.error.indexOutOfRange")
	}

	path := filepath.Join(s.listFile.Dir(), s.listFile.Lines[index].FileName)
	//一覧を読んだ後に外で消されたファイルでも、行は外せるようにする
	if err := moveToTrash(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
			return nil, err
		}
	}
	if _, err := s.listFile.Remove(index); err != nil {
		return nil, err
	}

	s.mu.Lock()
	delete(s.allowed, path)
	s.mu.Unlock()

	if err := s.autosave(); err != nil {
		return nil, fmt.Errorf("%s: %w", T("go.error.saveList"), err)
	}
	return s.toFileInfos(), nil
}

// Save は今の一覧で list.tsv を書き直す。
// 見つからないファイルの記録はここで手放す（自動保存では残している）
func (s *FileService) Save() error {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return errorT("go.error.noDirectory")
	}
	if err := s.listFile.Save(); err != nil {
		return err
	}
	s.listFile.LostFiles = nil
	s.setHeld(false)
	return nil
}

// autosave は編集のたびに呼ぶ（dataMu保持中に呼ぶこと）。
// 見つからないファイルがある間は、保存すると欠落分の記録が消えるので書かずに溜め、
// 保存ボタン（Save）か終了時の確認に任せる
func (s *FileService) autosave() error {
	if len(s.listFile.LostFiles) > 0 {
		s.setHeld(true)
		return nil
	}
	return s.listFile.Save()
}

// setHeld は保存を見送っている編集の有無を変え、変わったら画面へ知らせる
func (s *FileService) setHeld(v bool) {
	if s.held.Swap(v) != v {
		application.Get().Event.Emit("list-unsaved", v)
	}
}

// closeAllowed は確認なしでウィンドウを閉じてよいか
func (s *FileService) closeAllowed() bool {
	return s.quitting.Load() || !s.held.Load()
}

// Quit は終了の確認で選ばれた方法でアプリを終える。save なら保存してから終える
// （保存に失敗したら終えずにエラーを返す）
func (s *FileService) Quit(save bool) error {
	if save {
		if err := s.Save(); err != nil {
			return fmt.Errorf("%s: %w", T("go.error.saveList"), err)
		}
	}
	s.quitting.Store(true)
	application.Get().Quit()
	return nil
}

func (s *FileService) ToggleFavorite(index int) (bool, error) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return false, errorT("go.error.noDirectory")
	}
	if index < 0 || index >= len(s.listFile.Lines) {
		return false, errorT("go.error.indexOutOfRange")
	}
	s.listFile.Lines[index].Favorite = !s.listFile.Lines[index].Favorite

	if err := s.autosave(); err != nil {
		return false, err
	}
	return s.listFile.Lines[index].Favorite, nil
}

func (s *FileService) FillDurations() []FileInfo {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return nil
	}
	dir := s.listFile.Dir()
	updated := false
	for _, l := range s.listFile.Lines {
		if l.Duration == 0 {
			l.Duration = audio.Duration(filepath.Join(dir, l.FileName))
			updated = true
		}
	}
	//長さはファイルから求め直せるので、見つからないファイルがある間は溜めずに見送る
	if updated && len(s.listFile.LostFiles) == 0 {
		s.listFile.Save()
	}
	return s.toFileInfos()
}

// FilePaths は一覧のインデックスをフルパスに変換する（音声作成の参照音声の指定用）
func (s *FileService) FilePaths(indexes []int) ([]string, error) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return nil, errorT("go.error.noDirectory")
	}
	paths := make([]string, 0, len(indexes))
	for _, i := range indexes {
		if i < 0 || i >= len(s.listFile.Lines) {
			return nil, errorT("go.error.indexOutOfRange")
		}
		paths = append(paths, filepath.Join(s.listFile.Dir(), s.listFile.Lines[i].FileName))
	}
	return paths, nil
}

func (s *FileService) GetDir() string {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return ""
	}
	return s.listFile.Dir()
}

// fileNames はディレクトリと現在のファイル名一覧のスナップショットを返す
// 文字起こしgoroutineがロックを保持せずに巡回するために使用する
func (s *FileService) fileNames() (string, []string) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil {
		return "", nil
	}
	names := make([]string, len(s.listFile.Lines))
	for i, l := range s.listFile.Lines {
		names[i] = l.FileName
	}
	return s.listFile.Dir(), names
}

// name は index を取ったときのファイル名。その後に一覧が変わって別の行を指していれば書かない
func (s *FileService) setText(index int, name, text string) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.listFile == nil || index < 0 || index >= len(s.listFile.Lines) {
		return
	}
	if s.listFile.Lines[index].FileName != name {
		return
	}
	s.listFile.Lines[index].Text = text

	//1件ごとに保存（一括処理が中断してもここまでの結果を残す）
	s.autosave()
}

func (s *FileService) toFileInfos() []FileInfo {
	lines := s.listFile.Lines
	infos := make([]FileInfo, len(lines))
	for i, l := range lines {
		infos[i] = FileInfo{
			Index:    i,
			FileName: l.FileName,
			Value:    l.Text,
			Hash:     l.Hash,
			Duration: l.Duration,
			Favorite: l.Favorite,
		}
	}
	return infos
}
