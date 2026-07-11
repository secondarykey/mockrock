package console

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/secondarykey/mockrock/audio"
	"golang.org/x/xerrors"
)

type Mode string

const (
	CommandMode Mode = ""
	TranMode    Mode = "tran"
)

var ErrQuit = fmt.Errorf("Error")

type Console struct {
	mode     Mode
	listFile *audio.ListFile

	tranCurrent  int  //現在の入力位置
	tranLoop     int  //入力されるまで音声をループ(-1=off,wait second)
	tranContinue bool //連続入力か、次を選択するか？
	autoSave     bool //変更時保存を行うか？

	player *audio.Player
	stopCh chan struct{} //再生監視goroutineの停止用（セッション毎に作り直す）
}

func NewConsole(lf *audio.ListFile) *Console {
	var cons Console
	cons.mode = CommandMode
	cons.listFile = lf
	cons.tranCurrent = 1
	cons.tranLoop = 2
	cons.tranContinue = true
	cons.autoSave = true
	return &cons
}

func (c *Console) Save() error {
	return c.listFile.Save()
}

func (c *Console) PrintCurret(out io.Writer) {
	//キャレット表示
	m := string(c.mode)
	if c.mode == CommandMode {
		m = c.listFile.FileName()
	}
	//入力待ち
	fmt.Fprintf(out, "%s> ", m)
}

func (c *Console) startTranscription() error {

	//直前の再生が残っていれば止める
	c.stopTranscription()

	var err error
	c.player, err = c.createPlayer()
	if err != nil {
		return xerrors.Errorf("createPlayer() error: %w", err)
	}

	c.player.Play()

	stop := make(chan struct{})
	c.stopCh = stop
	player := c.player

	go func() {

		tick := time.NewTicker(time.Second)
		defer tick.Stop()

		cnt := 0

		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				if c.tranLoop >= 0 {
					if !player.IsPlaying() {
						if cnt == 0 {
							player.Seek(0)
						}
						cnt++
						if cnt > c.tranLoop {
							player.Play()
							cnt = 0
						}
					}
				}
			}
		}
	}()

	return err
}

func (c *Console) stopTranscription() error {
	if c.stopCh != nil {
		close(c.stopCh)
		c.stopCh = nil
	}
	if c.player != nil {
		c.player.Close()
		c.player = nil
	}
	return nil
}

func (c *Console) nextTranscription() error {
	return c.moveTranscription(1)
}

func (c *Console) prevTranscription() error {
	return c.moveTranscription(-1)
}

func (c *Console) replay() error {
	return c.moveTranscription(0)
}

func (c *Console) moveTranscription(v int) error {
	c.stopTranscription()

	leng := len(c.listFile.Lines)
	if leng == 0 {
		return fmt.Errorf("no audio files")
	}

	//範囲外に移動しないように補正
	c.tranCurrent += v
	if c.tranCurrent < 1 {
		c.tranCurrent = 1
	} else if c.tranCurrent > leng {
		c.tranCurrent = leng
	}

	return c.startTranscription()
}

func (c *Console) updateTranscription(v string) error {
	idx := c.tranCurrent - 1
	if idx < 0 || idx >= len(c.listFile.Lines) {
		return fmt.Errorf("current[%d] is out of range(1-%d)", c.tranCurrent, len(c.listFile.Lines))
	}
	c.listFile.Lines[idx].Text = v
	if c.autoSave {
		c.listFile.Save()
	}
	return c.nextTranscription()
}

func (c *Console) getDirectory() string {
	dir := filepath.Dir(c.listFile.Path)
	return dir
}

func (c *Console) createPlayer() (*audio.Player, error) {

	idx := c.tranCurrent - 1
	if idx < 0 || idx >= len(c.listFile.Lines) {
		return nil, fmt.Errorf("current[%d] is out of range(1-%d)", c.tranCurrent, len(c.listFile.Lines))
	}
	l := c.listFile.Lines[idx]

	dir := c.getDirectory()
	fn := filepath.Join(dir, l.FileName)

	p, err := audio.NewPlayer(fn)
	if err != nil {
		return nil, xerrors.Errorf("audio.NewPlayer() error: %w", err)
	}

	fmt.Printf("idx=%05d %5.2Ss %70s\n", c.tranCurrent, DurationFormat(p.Total()), RuneFormat(l.FileName))
	fmt.Println(l.Text)

	return p, nil
}

func Start(dir string, out io.Writer) error {

	//リストファイルを作成
	lf, err := audio.InitListFile(dir)
	if err != nil {
		if errors.Is(err, audio.ErrRegister) || errors.Is(err, audio.ErrLost) {
			err = lf.Save()
			if err != nil {
				return xerrors.Errorf("ListFile.Save() error: %w", err)
			}
			fmt.Println("It seems that there was a change in the file system.")
		} else {
			return xerrors.Errorf("audio.InitListFile() error: %w", err)
		}
	}

	cons := NewConsole(lf)
	scanner := bufio.NewScanner(os.Stdin)
	for {

		cons.PrintCurret(out)
		scanner.Scan()
		cmd := scanner.Text()

		if q, err := cons.Run(cmd); q {
			break
		} else if err != nil {
			fmt.Fprintln(out, err.Error())
			if errors.Is(err, ErrQuit) {
				return err
			}
		}
	}

	return nil
}

func Confirm(msg string) bool {
	fmt.Printf("%s %s> ", msg, "[y/N]")
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()
	cmd := scanner.Text()

	low := strings.ToLower(cmd)
	if low == "y" || low == "yes" {
		return true
	}
	return false
}

func (c *Console) Rename() error {
	//問い合わせ
	yes := Confirm(fmt.Sprintf("Rename all files with current values?"))
	if !yes {
		return nil
	}

	err := c.listFile.Rename()
	if err != nil {
		return xerrors.Errorf("ListFile.Rename() error: %w", err)
	}
	return nil
}

func (c *Console) Refresh() error {

	//問い合わせ
	yes := Confirm(fmt.Sprintf("Update list files with current file system?"))
	if !yes {
		return nil
	}

	err := c.listFile.Refresh()
	if err != nil {
		if errors.Is(err, audio.ErrLost) {
			yes := Confirm(fmt.Sprintf("Missing files exist,do you want to update them?"))
			if !yes {
				return nil
			}
		} else {
			return xerrors.Errorf("ListFile.Refresh() error: %w", err)
		}
	}

	err = c.listFile.Save()
	if err != nil {
		return xerrors.Errorf("ListFile.Save() error: %w", err)
	}

	return nil
}

func (c *Console) Merge(fn string) error {
	//問い合わせ
	yes := Confirm(fmt.Sprintf("Reflect the value of [%s] in the current file?", fn))
	if !yes {
		return nil
	}

	//指定したファイルを現在のファイルと突き合わせ
	//指定ファイルと同じIDによって値を更新する
	// ファイル名は更新しないので注意

	return nil
}

func (c *Console) Copy(fn string) error {

	dir := c.getDirectory()
	p := filepath.Join(dir, fn)
	//存在する場合、エラー
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("[%s] is exist.", fn)
	}

	//ファイル名のみ替える
	c.listFile.Path = p
	err := c.Save()
	if err != nil {
		return xerrors.Errorf("ListFile.Save() error: %w", err)
	}
	return nil
}

func (c *Console) Create(fn string) error {

	dir := c.getDirectory()
	p := filepath.Join(dir, fn)
	//存在する場合、エラー
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("[%s] is exist.", fn)
	}

	lf, err := audio.Create(p)
	if err != nil {
		return xerrors.Errorf("audio.Create() error: %w", err)
	}

	c.listFile = lf
	return nil
}

func (c *Console) Change(fn string) error {
	dir := c.getDirectory()
	p := filepath.Join(dir, fn)
	//存在しない場合、エラー
	if _, err := os.Stat(p); err != nil {
		return fmt.Errorf("[%s] not exist.: %w", fn, err)
	}

	lf, err := audio.Load(p)
	if err != nil {
		return xerrors.Errorf("audio.Load() error: %w", err)
	}
	c.listFile = lf
	return nil
}

// play は現在位置から連続再生を行う
// 再生終了を検知すると次のファイルへ進み、最後まで再生すると停止する
func (c *Console) play() error {

	//直前の再生が残っていれば止める
	c.stopTranscription()

	var err error
	c.player, err = c.createPlayer()
	if err != nil {
		return xerrors.Errorf("createPlayer() error: %w", err)
	}

	c.player.Play()

	stop := make(chan struct{})
	c.stopCh = stop

	go func() {

		tick := time.NewTicker(time.Second)
		defer tick.Stop()

		for {
			select {
			case <-stop:
				return
			case <-tick.C:

				if c.player.IsPlaying() {
					continue
				}

				//最後まで再生したら終了
				if c.tranCurrent >= len(c.listFile.Lines) {
					return
				}

				//次のファイルへ
				c.player.Close()
				c.tranCurrent++

				p, err := c.createPlayer()
				if err != nil {
					fmt.Println(err)
					return
				}
				c.player = p
				p.Play()
			}
		}
	}()

	return nil
}
