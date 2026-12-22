package main

import "syscall"

// hideProcess makes /proc/<pid>/environ and memory unreadable for other processes of the same user, such as a media
// tool that a hostile upload took over: the environment holds the encryption keys and database password.
func hideProcess() error {
	const prSetDumpable = 4
	if _, _, errno := syscall.Syscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0); errno != 0 {
		return errno
	}
	return nil
}
