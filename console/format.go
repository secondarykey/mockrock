package console

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"
)

type RuneFormat string

func (v RuneFormat) Format(s fmt.State, verb rune) {
	switch verb {
	case 's':
		w, ok := s.Width()
		if ok {
			io.WriteString(s, v.cut(w, s.Flag('-')))
		} else {
			io.WriteString(s, string(w))
		}
	}
}

func (v RuneFormat) cut(w int, flag bool) string {

	nv := runewidth.Truncate(string(v), w, "")
	sw := runewidth.StringWidth(nv)
	if sw < w {
		r := w - sw
		space := strings.Repeat(" ", r)

		if flag {
			nv = space + nv
		} else {
			nv = nv + space
		}
	}
	return nv
}

type DurationFormat time.Duration

func (v DurationFormat) getValue(nano float64, verb rune) float64 {

	if verb == 'n' {
		return nano
	}

	micro := nano / 1000
	if verb == 'c' {
		return micro
	}

	milli := micro / 1000
	if verb == 'm' {
		return milli
	}

	sec := milli / 1000
	if verb == 'S' {
		return sec
	}

	min := sec / 60
	if verb == 'M' {
		return min
	}

	hour := min / 60
	if verb == 'H' {
		return min
	}

	day := hour / 24
	if verb == 'D' {
		return day
	}

	mon := day / 30
	if verb == 'M' {
		return mon
	}

	y := day / 365
	if verb == 'Y' {
		return y
	}

	return -1
}

var fmtFlags = []int{'+', '-', '#', ' ', '0'}

func (v DurationFormat) Format(s fmt.State, verb rune) {

	nano := int64(v)
	val := v.getValue(float64(nano), verb)
	if val < 0 {
		io.WriteString(s, fmt.Sprintf("Format Not Supported.[%s]", verb))
		return
	}

	ft := "%"

	flag := ""
	for _, f := range fmtFlags {
		if s.Flag(f) {
			flag += string(f)
		}
	}
	if flag != "" {
		ft += flag
	}

	w, ok := s.Width()
	if ok {
		ft += fmt.Sprintf("%d", w)
	}

	p, ok := s.Precision()
	if ok {
		ft += fmt.Sprintf(".%d", p)
	}

	ft += "f"

	//精度合わせ
	fmt.Fprintf(s, fmt.Sprintf(ft, val))
}
