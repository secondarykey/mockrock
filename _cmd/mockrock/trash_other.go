//go:build !windows

package main

import "os"

// moveToTrash はごみ箱の無い環境ではそのまま削除する
func moveToTrash(path string) error {
	return os.Remove(path)
}
