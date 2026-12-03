//go:build linux

package callapp

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"syscall"
)

func DropPrivileges(uid int) error {
	if uid < 10000 || uid > 2147483646 || os.Geteuid() != 0 {
		return errors.New("invalid dedicated exit UID")
	}
	if unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != nil || syscall.Setgroups([]int{}) != nil || syscall.Setgid(uid) != nil || syscall.Setuid(uid) != nil || os.Geteuid() != uid {
		return errors.New("cannot drop exit privileges")
	}
	return nil
}
