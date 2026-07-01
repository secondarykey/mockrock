package audio

import (
	"bytes"
	"fmt"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"golang.org/x/xerrors"
)

const sampleRate = 32000
const bytesPerSample = 4

var gCtx *audio.Context

func init() {
	gCtx = audio.NewContext(sampleRate)
}

type Player struct {
	body  *audio.Player
	total time.Duration
}

func NewPlayer(in string) (*Player, error) {

	var p Player

	b, err := os.ReadFile(in)
	if err != nil {
		return nil, xerrors.Errorf("os.ReadFile() error: %w", err)
	}

	s, err := vorbis.Decode(gCtx, bytes.NewReader(b))
	if err != nil {
		return nil, xerrors.Errorf("vorbis.Decode() error: %w", err)
	}

	p.body, err = gCtx.NewPlayer(s)
	if err != nil {
		return nil, xerrors.Errorf("Context.NewPlayer() error: %w", err)
	}

	p.total = time.Second * time.Duration(s.Length()) / 4 / sampleRate

	return &p, nil
}

func (p *Player) Play() {
	if p != nil {
		p.body.Play()
	}
}

func (p *Player) Seek(d time.Duration) error {
	if p == nil {
		return fmt.Errorf("already close")
	}
	err := p.body.Seek(d)
	if err != nil {
		return xerrors.Errorf("player.Seek() error: %w", err)
	}
	return nil
}

func (p *Player) IsPlaying() bool {
	if p == nil {
		return false
	}
	return p.body.IsPlaying()
}

func (p *Player) Pause() {
	if p != nil {
		p.body.Pause()
	}
}

func (p *Player) Close() error {
	if p == nil {
		return fmt.Errorf("already close")
	}
	err := p.body.Close()
	if err != nil {
		return xerrors.Errorf("player.Close() error: %w", err)
	}
	return nil
}

func (p *Player) Total() time.Duration {
	return p.total
}
