//go:build !unix

package adapters

import "os/exec"

func ownProcessGroup(*exec.Cmd) (killGroup func()) { return func() {} }
