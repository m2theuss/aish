//go:build windows && amd64

package ptyx

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"

	gopty "github.com/aymanbagabas/go-pty"
)

// The ConPTY inbox in Windows 10 loses track of the terminal cursor after the "❯" prompt of Claude Code (it ends up
// one column off, so typing, Tab and Backspace corrupt the line). Windows Terminal avoids this by shipping its own
// conpty.dll and OpenConsole.exe. Both are embedded here (MIT, Microsoft-signed, from the NuGet package
// Microsoft.Windows.Console.ConPTY) and used when they can be extracted; otherwise the inbox ConPTY is used.

//go:embed conptydll/conpty.dll
var conptyDLL []byte

//go:embed conptydll/OpenConsole.exe
var openConsoleEXE []byte

// pseudoConsoleResizeQuirk is PSEUDOCONSOLE_RESIZE_QUIRK, the flag Windows Terminal passes.
const pseudoConsoleResizeQuirk = 0x2

var (
	conptyMu   sync.Mutex
	conptyOnce sync.Once
)

func extractConPty() (string, error) {
	h := sha256.New()
	h.Write(conptyDLL)
	h.Write(openConsoleEXE)
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "aish", "conpty-"+hex.EncodeToString(h.Sum(nil)[:6]))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for name, data := range map[string][]byte{"conpty.dll": conptyDLL, "OpenConsole.exe": openConsoleEXE} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && st.Size() == int64(len(data)) {
			continue
		}
		tmp := p + ".tmp"
		if err := os.WriteFile(tmp, data, 0o755); err != nil {
			return "", err
		}
		if err := os.Rename(tmp, p); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "conpty.dll"), nil
}

// newPty creates the pseudoconsole at its real size with the flags Windows Terminal uses.
func newPty(cols, rows int) (gopty.Pty, error) {
	conptyOnce.Do(func() {
		if p, err := extractConPty(); err == nil {
			_ = gopty.UseConPtyDLL(p)
		}
	})
	conptyMu.Lock()
	defer conptyMu.Unlock()
	gopty.ConPtyCols, gopty.ConPtyRows = int16(cols), int16(rows)
	gopty.ConPtyFlags = pseudoConsoleResizeQuirk
	return gopty.New()
}
