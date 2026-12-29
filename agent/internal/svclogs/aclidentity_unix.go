//go:build !windows

package svclogs

import (
	"fmt"
	"os"
	"syscall"
)

func aclFileIdentity(_ *os.File, info os.FileInfo) string {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)
	}
	return ""
}
