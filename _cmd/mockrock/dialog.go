package main

import (
	"context"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Windows でダイアログを取り消したときの文言（Wails の internal/go-common-file-dialog/cfd.ErrorCancelled）。
// internal なので import できず、errors.Is で見分けられない
const dialogCancelledMsg = "cancelled by user"

func isDialogCancelled(err error) bool {
	return err != nil && err.Error() == dialogCancelledMsg
}

// dialogPath は単一選択・保存ダイアログの結果を「取り消し = 空文字・nil」に揃える。
// Windows だけ取り消しがエラーで返る（macOS・Linux は空文字）。ダイアログの結果は必ずこれを通す
func dialogPath(path string, err error) (string, error) {
	if isDialogCancelled(err) {
		return "", nil
	}
	return path, err
}

// dialogPaths は複数選択の結果を「取り消し = 空・nil」に揃える
func dialogPaths(paths []string, err error) ([]string, error) {
	if isDialogCancelled(err) {
		return nil, nil
	}
	return paths, err
}

// dialogGuard は、同じウィンドウから幾つもダイアログを開かないようにする。ゼロ値のまま使える。
//
// 親を付けたダイアログは、出ている間は親のウィンドウを操作できなくする。
// ただし、ボタンを押してからダイアログが出るまでは少し間があり、その間の連打で 2 つ目が開く。
type dialogGuard struct {
	opened sync.Map // key: ウィンドウの ID
}

// begin は windowID のウィンドウでダイアログを開き始める。もう開いていれば false。
// true のときは、ダイアログが閉じたら end を呼ぶ。
func (g *dialogGuard) begin(windowID uint) (end func(), ok bool) {
	if _, loaded := g.opened.LoadOrStore(windowID, struct{}{}); loaded {
		return nil, false
	}
	return func() { g.opened.Delete(windowID) }, true
}

// openDialogs はダイアログを開いているウィンドウ（beginDialog）
var openDialogs dialogGuard

// beginDialog はダイアログの親にするウィンドウ（呼び出し元）を返す。ダイアログには必ず AttachToWindow で付ける。
// 付けないと、OS が覚えている前の位置に出て、元の画面を操作できるまま幾つも開ける。
// 呼び出し元は Wails が ctx に入れる（先頭の引数が context.Context のメソッドに渡る。bindings の引数には出ない）。
//
// ok が false なら、そのウィンドウではもう開いている（ダイアログが出る前の連打）。取り消しと同じ扱いにする。
// true のときは、ダイアログが閉じたら end を呼ぶ。
func beginDialog(ctx context.Context) (owner application.Window, end func(), ok bool) {
	owner, ok = ctx.Value(application.WindowKey).(application.Window)
	if !ok {
		owner = application.Get().Window.Current()
	}
	var id uint
	if owner != nil {
		id = owner.ID()
	}
	end, ok = openDialogs.begin(id)
	return owner, end, ok
}
