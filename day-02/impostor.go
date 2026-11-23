package main

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// impostor: on the servers, this app is also installed under the name of a real
// command (/usr/local/bin comes first in the PATH, /usr/bin is untouched). Under that
// name, it only puts on its show when typed in a terminal, without arguments.
// Anything else (arguments, a pipe, a script) goes to the real command.
func impostor(real string) {
	if filepath.Base(os.Args[0]) != real {
		return
	}
	var tio syscall.Termios
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, 1, syscall.TCGETS, uintptr(unsafe.Pointer(&tio)))
	if len(os.Args) == 1 && e == 0 {
		return // the show
	}
	if path := realCommand(real); path != "" {
		syscall.Exec(path, append([]string{real}, os.Args[1:]...), os.Environ())
	}
}

// realCommand finds the command in the PATH, skipping ourselves.
func realCommand(name string) string {
	self, err := os.Stat("/proc/self/exe")
	if err != nil {
		return ""
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH") + ":/usr/bin:/bin:/usr/sbin:/sbin") {
		p := filepath.Join(dir, name)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 && !os.SameFile(fi, self) {
			return p
		}
	}
	return ""
}
