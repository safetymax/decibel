//go:build !windows

package musicbot

import (
	"os/exec"
	"syscall"
)

// ownGroup starts the command in its own process group, so killGroup reaches its children too
// (the standalone yt-dlp unpacks itself and runs as a child process).
func ownGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		cmd.Process.Kill()
	}
}
