package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"gorex/internal/applog"
)

// validShell reports whether shell names a program: empty for the login
// shell, a full path, or a bare name PATH may hold. A relative path such
// as bin/sh would resolve against each session's own folder, as ELYTerminal
// rejects it too.
func validShell(shell string) bool {
	if shell == "" {
		return true
	}
	if filepath.IsAbs(shell) {
		return true
	}
	if shell == "." || shell == ".." {
		return false
	}
	if runtime.GOOS == "windows" {
		return !strings.ContainsAny(shell, `/\:`)
	}
	return !strings.ContainsRune(shell, '/')
}

// shellArgs returns the command that starts the configured shell, or nil
// for the default login shell. An empty setting, a setting that names no
// program, or one that is neither a bare name nor a full path falls back
// to the login shell, logging why.
func shellArgs(shell string) []string {
	shell = strings.TrimSpace(shell)
	if shell == "" {
		return nil
	}
	if !validShell(shell) {
		applog.Warnf("shell 配置 %q 既不是程序名也不是完整路径，改用登录 Shell", shell)
		return nil
	}
	path, err := exec.LookPath(shell)
	if err != nil {
		applog.Warnf("shell 配置 %q 找不到对应程序，改用登录 Shell", shell)
		return nil
	}
	return []string{path}
}
