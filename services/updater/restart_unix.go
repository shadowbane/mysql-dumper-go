//go:build unix

package updater

import (
	"os"
	"os/exec"
	"syscall"
)

func detachCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}
}

func execProcess(argv0 string, argv, envv []string) error {
	return syscall.Exec(argv0, argv, envv)
}

func terminateSelf() {
	_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
}
