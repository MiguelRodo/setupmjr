//go:build !windows

package repo

import (
	"os"
	"syscall"
)

func writableByUserOnly(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && os.Geteuid() != 0 && stat.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0222 == 0200
}
