//go:build windows

package main

import "errors"

func syscallExec(exe string, args, env []string) error { return errors.New("not used on Windows") }
