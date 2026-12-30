package main

import (
	"errors"
	"testing"
)

// 取り消しは空文字・nil に揃い、ほかのエラーはそのまま通る
func TestDialogPath(t *testing.T) {
	if p, err := dialogPath("", errors.New(dialogCancelledMsg)); p != "" || err != nil {
		t.Errorf("取り消し: %q, %v", p, err)
	}
	if p, err := dialogPath(`C:\a.txt`, nil); p != `C:\a.txt` || err != nil {
		t.Errorf("選んだ: %q, %v", p, err)
	}
	other := errors.New("boom")
	if _, err := dialogPath("", other); !errors.Is(err, other) {
		t.Errorf("ほかのエラーは通す: %v", err)
	}
}

// 開いている間は同じウィンドウの 2 つ目を止め、ほかのウィンドウと閉じたあとは止めない
func TestDialogGuard(t *testing.T) {
	var g dialogGuard

	end, ok := g.begin(1)
	if !ok {
		t.Fatal("begin(1) = false, want true")
	}
	if _, ok := g.begin(1); ok {
		t.Error("開いている間の begin(1) = true, want false")
	}
	end2, ok := g.begin(2)
	if !ok {
		t.Fatal("begin(2) = false, want true")
	}
	defer end2()

	end()
	if _, ok := g.begin(1); !ok {
		t.Error("閉じたあとの begin(1) = false, want true")
	}
}
