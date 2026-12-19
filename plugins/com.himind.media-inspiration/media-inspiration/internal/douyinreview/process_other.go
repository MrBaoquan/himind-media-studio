//go:build !windows

package douyinreview

import "os/exec"

func configureProcess(*exec.Cmd) {}
