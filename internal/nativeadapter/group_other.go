//go:build !unix && !js

package nativeadapter

import "os/exec"

// プロセスのグループがない OS では、pahcer だけを止める。
func inOwnGroup(*exec.Cmd) {}

func terminateGroup(cmd *exec.Cmd) { cmd.Process.Kill() }

func killGroup(cmd *exec.Cmd) { cmd.Process.Kill() }
