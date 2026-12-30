//go:build !unix

package updater

import (
	"errors"
	"os"
	"os/exec"
)

func detachCmd(_ *exec.Cmd) {}

func execProcess(_ string, _, _ []string) error {
	return errors.New("in-place exec unsupported on this OS")
}

func terminateSelf() {
	os.Exit(0)
}
