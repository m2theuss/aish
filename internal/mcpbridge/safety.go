package mcpbridge

import (
	"context"
	"errors"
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
	if _, allowed := diagnosticSimpleCommands[bin]; allowed {
		return true
	}

	switch bin {
	case "systemctl":
		sub := firstPositionalArg(tokens[1:])
		return sub == "status"
	case "docker":
		sub := firstPositionalArg(tokens[1:])
		return sub == "ps" || sub == "logs"
	default:
		return false
	}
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
