package main

import "os"

// The session length: set at build time (-ldflags "-X main.maxDuration=2m"),
// or at run time with SESSION_MAX=2m (sshd sets it for the anonymous accounts).
func init() {
	if v := os.Getenv("SESSION_MAX"); v != "" && maxDuration == "" {
		maxDuration = v
	}
}
