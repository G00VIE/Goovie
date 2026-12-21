package main

import (
	"strings"
	"testing"
)

func TestHandleCLIArgs(t *testing.T) {
	out, code, handled := handleCLIArgs([]string{"--version"})
	if !handled || code != 0 || !strings.HasPrefix(out, "goovie ") {
		t.Fatalf("unexpected --version result: handled=%v code=%d out=%q", handled, code, out)
	}

	out, code, handled = handleCLIArgs([]string{"-v"})
	if !handled || code != 0 || !strings.Contains(out, "goovie ") {
		t.Fatalf("unexpected -v result: handled=%v code=%d out=%q", handled, code, out)
	}

	out, code, handled = handleCLIArgs([]string{"--help"})
	if !handled || code != 0 || !strings.Contains(out, "Usage:") {
		t.Fatalf("unexpected --help result: handled=%v code=%d out=%q", handled, code, out)
	}

	_, code, handled = handleCLIArgs([]string{"--does-not-exist"})
	if !handled || code != 2 {
		t.Fatalf("expected unknown flag exit code 2, got handled=%v code=%d", handled, code)
	}

	_, _, handled = handleCLIArgs(nil)
	if handled {
		t.Fatal("expected empty args to launch TUI (handled=false)")
	}
}
