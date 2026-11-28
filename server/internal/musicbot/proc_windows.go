//go:build windows

package musicbot

import (
	"os/exec"
	"strconv"
)

func ownGroup(cmd *exec.Cmd) {}

// killGroup ends the process and its children (taskkill /T).
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
		cmd.Process.Kill()
	}
}
