package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestShellValidation(t *testing.T) {
	for _, shell := range []string{"", "zsh", "pwsh", "/bin/sh", filepath.Join(t.TempDir(), "my shell")} {
		if !validShell(shell) {
			t.Errorf("%q should name a program", shell)
		}
	}
	for _, shell := range []string{"bin/sh", "./zsh", "../sh", ".", ".."} {
		if validShell(shell) {
			t.Errorf("%q should be rejected as a relative path", shell)
		}
	}
	if runtime.GOOS == "windows" {
		for _, shell := range []string{`bin\sh`, `C:zsh`} {
			if validShell(shell) {
				t.Errorf("%q should be rejected on Windows", shell)
			}
		}
	}
}

func TestShellArgs(t *testing.T) {
	oldPath := os.Getenv("PATH")
	t.Cleanup(func() { os.Setenv("PATH", oldPath) })

	if got := shellArgs(""); got != nil {
		t.Fatalf("empty shell should keep the login shell, got %q", got)
	}
	if got := shellArgs("   "); got != nil {
		t.Fatalf("blank shell should keep the login shell, got %q", got)
	}
	if got := shellArgs("bin/sh"); got != nil {
		t.Fatalf("relative shell should fall back to the login shell, got %q", got)
	}
	if got := shellArgs("no-such-shell-anywhere"); got != nil {
		t.Fatalf("missing shell should fall back to the login shell, got %q", got)
	}

	dir := t.TempDir()
	name := "testshell"
	file := filepath.Join(dir, name)
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(file, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+oldPath)
	got := shellArgs(name)
	if len(got) != 1 || got[0] != file {
		t.Fatalf("bare shell resolved to %q, want %q", got, file)
	}
	if got := shellArgs(file); len(got) != 1 || got[0] != file {
		t.Fatalf("full path shell resolved to %q, want %q", got, file)
	}
}
