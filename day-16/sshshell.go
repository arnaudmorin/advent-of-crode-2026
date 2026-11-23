package main

import (
	"os"
	"strings"
)

// When an app is the login shell of an anonymous ssh account (fireworks style),
// sshd runs the ForceCommand through it: `app -c "/usr/local/bin/app -demo"`.
// Turn that back into normal arguments (crade: split on spaces).
func init() {
	if len(os.Args) == 3 && os.Args[1] == "-c" {
		f := strings.Fields(os.Args[2])
		os.Args = os.Args[:1]
		if len(f) > 1 {
			os.Args = append(os.Args, f[1:]...)
		}
	}
}
