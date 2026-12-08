// Package shellenv resolves local executables using the user's login shell PATH plus common install
// directories, so agents are found even when aish is started from a graphical launcher.
package shellenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	loginShellTimeout = 3 * time.Second
	beginMarker       = "__AISH_PATH_BEGIN__"
	endMarker         = "__AISH_PATH_END__"
)

// NotFoundError reports an executable that exists in no searched location.
type NotFoundError struct {
	Name     string
	Searched []string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("executable %q not found in PATH or common install locations", e.Name)
}

var errIsDir = errors.New("is a directory")

// Resolver finds executables over an extended PATH.
type Resolver struct {
	// LoginPath returns the PATH of the user's login shell; nil uses the real login shell (Unix only).
	LoginPath func(ctx context.Context) (string, error)
	// Home overrides the home directory (tests).
	Home string
	// ProcessPath overrides the process PATH (tests); empty uses os.Getenv("PATH").
	ProcessPath *string

	once sync.Once
	path string
}

// Default is the process-wide resolver.
var Default = &Resolver{}

// CommonDirs lists install locations searched after the process and login-shell PATH.
func CommonDirs(home string) []string {
	if runtime.GOOS == "windows" {
		var dirs []string
		if v := os.Getenv("LOCALAPPDATA"); v != "" {
			dirs = append(dirs, filepath.Join(v, "Programs", "claude"), filepath.Join(v, "Microsoft", "WindowsApps"))
		}
		if v := os.Getenv("APPDATA"); v != "" {
			dirs = append(dirs, filepath.Join(v, "npm"))
		}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".local", "bin"), filepath.Join(home, ".claude", "local"), filepath.Join(home, "go", "bin"))
		}
		return dirs
	}
	dirs := []string{}
	if home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".claude", "local"),
			filepath.Join(home, ".npm-global", "bin"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, "go", "bin"),
			filepath.Join(home, ".cargo", "bin"),
		)
	}
	return append(dirs, "/usr/local/bin", "/opt/homebrew/bin", "/usr/bin", "/bin", "/snap/bin")
}

func (r *Resolver) home() string {
	if r.Home != "" {
		return r.Home
	}
	h, _ := os.UserHomeDir()
	return h
}

// Path returns the extended PATH (process, login shell, common dirs), de-duplicated and cached.
func (r *Resolver) Path() string {
	r.once.Do(func() {
		var parts []string
		if r.ProcessPath != nil {
			parts = append(parts, filepath.SplitList(*r.ProcessPath)...)
		} else {
			parts = append(parts, filepath.SplitList(os.Getenv("PATH"))...)
		}
		ctx, cancel := context.WithTimeout(context.Background(), loginShellTimeout)
		defer cancel()
		fn := r.LoginPath
		if fn == nil {
			fn = loginShellPath
		}
		if lp, err := fn(ctx); err == nil {
			parts = append(parts, filepath.SplitList(lp)...)
		}
		parts = append(parts, CommonDirs(r.home())...)
		r.path = strings.Join(dedupe(parts), string(os.PathListSeparator))
	})
	return r.path
}

// LookPath returns the absolute path of name, searching the extended PATH. Names with a path separator
// are checked directly.
func (r *Resolver) LookPath(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", &NotFoundError{Name: name}
	}
	if strings.ContainsRune(name, filepath.Separator) {
		if ok := isExecutable(name); ok == nil {
			return name, nil
		}
		return "", &NotFoundError{Name: name}
	}
	dirs := filepath.SplitList(r.Path())
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = append(exts, ".exe", ".cmd", ".bat", ".com")
	}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		for _, e := range exts {
			cand := filepath.Join(d, name+e)
			if isExecutable(cand) == nil {
				return cand, nil
			}
		}
	}
	return "", &NotFoundError{Name: name, Searched: dirs}
}

// Env returns env with PATH replaced by the extended PATH.
func (r *Resolver) Env(env []string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "PATH="+r.Path())
}

func isExecutable(p string) error {
	st, err := os.Stat(p)
	if err != nil {
		return err
	}
	if st.IsDir() {
		return errIsDir
	}
	if runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
		return os.ErrPermission
	}
	return nil
}

func dedupe(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, p := range in {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// loginShellPath asks the user's login shell for its PATH. Only fixed arguments are passed to the shell.
func loginShellPath(ctx context.Context) (string, error) {
	if runtime.GOOS == "windows" {
		return "", errors.New("login shell PATH not applicable on windows")
	}
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.CommandContext(ctx, shell, "-ilc", `printf '%s%s%s' "`+beginMarker+`" "$PATH" "`+endMarker+`"`)
	cmd.Stdin = nil
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return "", err
	}
	return extractMarked(string(out))
}

func extractMarked(s string) (string, error) {
	i := strings.Index(s, beginMarker)
	j := strings.LastIndex(s, endMarker)
	if i < 0 || j < i+len(beginMarker) {
		return "", errors.New("login shell PATH markers not found")
	}
	return s[i+len(beginMarker) : j], nil
}
