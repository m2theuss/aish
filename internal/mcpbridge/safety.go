package mcpbridge

import (
	"context"
	"errors"
	"path"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	ErrReadOnlyMode   = errors.New("operation denied: tab is in READ-ONLY mode (toggle Write mode in the tab to allow)")
	ErrApprovalDenied = errors.New("command denied by user or no confirmation handler configured")
)

// ApprovalKind distinguishes regular exec confirmation from privileged sudo elevation.
type ApprovalKind string

const (
	ApprovalExec ApprovalKind = "exec"
	ApprovalSudo ApprovalKind = "sudo"
)

// ApprovalRequest describes a remote command waiting for 1-click user approval in the tab UI.
type ApprovalRequest struct {
	Kind    ApprovalKind
	Command string
	Reason  string
}

// ApprovalDecision carries the user's approval choice and optional in-memory sudo password.
type ApprovalDecision struct {
	Approved     bool
	SudoPassword string
}

// ConfirmFunc prompts the tab UI for 1-click approval and returns the user's decision.
type ConfirmFunc func(ctx context.Context, req ApprovalRequest) (ApprovalDecision, error)

// SafetyGate enforces the per-tab Read-Only / Read-Write policy in real time.
type SafetyGate struct {
	allowWrite atomic.Bool
	mu         sync.RWMutex
	confirmFn  ConfirmFunc
}

// NewSafetyGate creates a SafetyGate initialized in Read-Only mode by default.
func NewSafetyGate(confirmFn ConfirmFunc) *SafetyGate {
	return &SafetyGate{confirmFn: confirmFn}
}

// IsWriteAllowed reports whether Write mode is currently enabled for the tab.
func (g *SafetyGate) IsWriteAllowed() bool {
	return g.allowWrite.Load()
}

// SetWriteAllowed switches the live tab policy between Read-Only (false) and Write (true).
func (g *SafetyGate) SetWriteAllowed(allow bool) {
	g.allowWrite.Store(allow)
}

// SetConfirmFunc updates the 1-click confirmation callback.
func (g *SafetyGate) SetConfirmFunc(fn ConfirmFunc) {
	g.mu.Lock()
	g.confirmFn = fn
	g.mu.Unlock()
}

// RequestApproval pauses until the UI approves or denies req; denies by default if no handler exists.
func (g *SafetyGate) RequestApproval(ctx context.Context, req ApprovalRequest) (ApprovalDecision, error) {
	g.mu.RLock()
	fn := g.confirmFn
	g.mu.RUnlock()
	if fn == nil {
		return ApprovalDecision{}, ErrApprovalDenied
	}
	decision, err := fn(ctx, req)
	if err != nil {
		return ApprovalDecision{}, err
	}
	if !decision.Approved {
		return ApprovalDecision{}, ErrApprovalDenied
	}
	return decision, nil
}

var diagnosticSimpleCommands = map[string]struct{}{
	"journalctl": {},
	"ps":         {},
	"df":         {},
	"free":       {},
	"uptime":     {},
	"ss":         {},
	"netstat":    {},
	"tail":       {},
	"head":       {},
	"cat":        {},
	"ls":         {},
	"stat":       {},
}

// IsDiagnosticAllowlisted reports whether cmd is a single, side-effect-free diagnostic command
// permitted to run without confirmation in Read-Only mode.
func IsDiagnosticAllowlisted(cmd string) bool {
	trimmed := strings.TrimSpace(cmd)
	if trimmed == "" {
		return false
	}
	if hasDisallowedShellSyntax(trimmed) {
		return false
	}

	tokens, ok := tokenizeSimpleCommand(trimmed)
	if !ok || len(tokens) == 0 {
		return false
	}

	bin := tokens[0]
	args := tokens[1:]

	for _, tok := range tokens {
		if hasDisallowedTokenChars(tok) || hasSensitivePathArg(tok) {
			return false
		}
	}

	if _, allowed := diagnosticSimpleCommands[bin]; allowed {
		if bin == "tail" || bin == "journalctl" {
			if hasFollowFlag(args) {
				return false
			}
		}
		if bin == "journalctl" && !hasJournalctlLimiter(args) {
			return false
		}
		return true
	}

	switch bin {
	case "systemctl":
		sub := firstPositionalArg(args)
		return sub == "status"
	case "docker":
		sub := firstPositionalArg(args)
		if sub == "ps" {
			return true
		}
		if sub == "logs" {
			if hasFollowFlag(args) || !hasDockerLogsLimiter(args) {
				return false
			}
			return true
		}
		return false
	default:
		return false
	}
}

func hasDisallowedTokenChars(tok string) bool {
	return strings.ContainsAny(tok, "$~*?[{")
}

func hasFollowFlag(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if a == "--follow" || strings.HasPrefix(a, "--follow=") {
			return true
		}
		// Skip the argument consumed by value-taking flags such as -u <unit> or --since <time>.
		if a == "-u" || a == "--unit" || a == "-n" || a == "--lines" || a == "--tail" || a == "-S" || a == "--since" || a == "-U" || a == "--until" {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && len(a) > 1 {
			// For -u<unit>, -n<num>, -S<time>, -U<time>, only inspect the leading option letter.
			if a[1] == 'u' || a[1] == 'n' || a[1] == 'S' || a[1] == 'U' {
				continue
			}
			for _, ch := range a[1:] {
				if ch == 'f' || ch == 'F' {
					return true
				}
				// Stop scanning once a value-taking short option appears inside a cluster (e.g. -xufoo or -fn50 -> 'f' caught before 'n').
				if ch == 'u' || ch == 'n' || ch == 'S' || ch == 'U' {
					break
				}
			}
		}
	}
	return false
}

func hasJournalctlLimiter(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "-n" || strings.HasPrefix(a, "-n") ||
			a == "--lines" || strings.HasPrefix(a, "--lines=") ||
			a == "-S" || strings.HasPrefix(a, "-S") ||
			a == "--since" || strings.HasPrefix(a, "--since=") {
			return true
		}
		// Combined short flags ending with or containing 'n' (e.g. -xn, -un is unit so require exact -n or -n<digits> or -e/-x with -n).
	}
	return false
}

func hasDockerLogsLimiter(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "-n" || strings.HasPrefix(a, "-n") ||
			a == "--tail" || strings.HasPrefix(a, "--tail=") ||
			a == "--since" || strings.HasPrefix(a, "--since=") {
			return true
		}
	}
	return false
}

func hasSensitivePathArg(tok string) bool {
	// Extract candidate path after `--opt=val` if present.
	candidates := []string{tok}
	if strings.HasPrefix(tok, "-") {
		if _, val, ok := strings.Cut(tok, "="); ok && val != "" {
			candidates = append(candidates, val)
		}
	}
	for _, raw := range candidates {
		norm := strings.ToLower(strings.ReplaceAll(raw, `\`, "/"))
		clean := path.Clean(norm)

		if clean == "/etc/shadow" || clean == "/etc/gshadow" ||
			clean == "/etc/sudoers" || strings.HasPrefix(clean, "/etc/sudoers.") || strings.HasPrefix(clean, "/etc/sudoers/") {
			return true
		}
		if strings.Contains(norm, "/etc/shadow") || strings.Contains(norm, "/etc/gshadow") || strings.Contains(norm, "/etc/sudoers") {
			return true
		}
		if clean == ".ssh" || strings.HasPrefix(clean, ".ssh/") || strings.Contains(clean, "/.ssh/") || strings.HasSuffix(clean, "/.ssh") {
			return true
		}
		base := path.Base(clean)
		if strings.Contains(base, "id_rsa") || strings.Contains(base, "id_ed25519") || strings.Contains(base, "id_ecdsa") || strings.Contains(base, "id_dsa") {
			return true
		}
		if strings.HasPrefix(clean, "/proc/") && (strings.HasSuffix(clean, "/environ") || strings.Contains(clean, "/environ/")) {
			return true
		}
	}
	return false
}

func hasDisallowedShellSyntax(s string) bool {
	if strings.ContainsAny(s, "|;&><`\n\r\x00") {
		return true
	}
	if strings.Contains(s, "$(") || strings.Contains(s, "${") {
		return true
	}
	return false
}

func tokenizeSimpleCommand(s string) ([]string, bool) {
	var (
		tokens  []string
		cur     strings.Builder
		inToken bool
		quote   rune
	)

	for _, r := range s {
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}

		switch r {
		case '\'', '"':
			quote = r
			inToken = true
		case ' ', '\t':
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}

	if quote != 0 {
		return nil, false
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens, true
}

func firstPositionalArg(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			return a
		}
	}
	return ""
}

func isSudoCommand(cmd string) bool {
	tokens, ok := tokenizeSimpleCommand(strings.TrimSpace(cmd))
	if !ok || len(tokens) == 0 {
		return false
	}
	return tokens[0] == "sudo"
}
