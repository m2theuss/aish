//go:build windows && amd64

package ptyx

import (
	"testing"

	gopty "github.com/aymanbagabas/go-pty"
)

func TestEmbeddedConPtyIsUsed(t *testing.T) {
	p, err := newPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if !gopty.ConPtyDLLInUse() {
		t.Fatal("embedded conpty.dll was not loaded; the inbox ConPTY is in use")
	}
}
