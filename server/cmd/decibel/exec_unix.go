//go:build !windows

package main

import "syscall"

func syscallExec(exe string, args, env []string) error { return syscall.Exec(exe, args, env) }
