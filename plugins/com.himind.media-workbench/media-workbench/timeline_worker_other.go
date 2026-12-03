//go:build !windows

package main

import "os/exec"

func configureTimelineWorker(*exec.Cmd) {}
