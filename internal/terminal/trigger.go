package terminal

import (
	"strings"
	"unicode/utf8"
)

// InputMode represents the active keyboard routing state for a single terminal tab.
type InputMode int

const (
	ModeSSHPassThrough InputMode = iota
	ModeLocalAtCompose
	ModeAgentPTYAttached
)

// KeyKind enumerates normalized keyboard/paste events handled by InputRouter.
type KeyKind int

const (
	KeyRune KeyKind = iota
	KeyEnter
	KeyBackspace
	KeyDelete
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyUp
	KeyDown
	KeyTab
	KeyEscape
	KeyCtrlC
	KeyCtrlU
	KeyForceAtCompose // e.g., Ctrl+@ or Alt+@ fallback shortcut
	KeyPaste
	KeyRawSSH // Escape sequences or special keys forwarded directly to remote SSH / local PTY
)

// KeyEvent describes a user input event directed at the active tab's InputRouter.
type KeyEvent struct {
	Kind     KeyKind
	Rune     rune
	Text     string // Used by KeyPaste
	RawBytes []byte // Raw VT bytes sent to SSH or local PTY in pass-through / agent mode
}

// ActionKind tells the tab controller what to do with a routed input event.
type ActionKind int

const (
	ActionNone ActionKind = iota
	ActionSendSSH
	ActionSendPTY
	ActionUpdateCompose
	ActionCancelCompose
	ActionInvokeAI
)

// AtCommand holds the parsed `@<agent> <prompt>` or `@ <prompt>` invocation.
type AtCommand struct {
	Raw    string
	Agent  string // Empty when using the default configured profile
	Prompt string
}

// RouteAction is the deterministic result of feeding a KeyEvent into InputRouter.
type RouteAction struct {
	Kind       ActionKind
	Bytes      []byte
	Compose    ComposeState
	Command    AtCommand
	Validation string
}

// ComposeState exposes the live local `@...` buffer and cursor position (in runes) for inline rendering.
type ComposeState struct {
	Active bool
	Text   string
	Cursor int
}

// InputRouter implements the inline `@` interception state machine without interfering with
// alternate-screen TUIs, shell history, tab completion, or normal SSH pass-through.
type InputRouter struct {
	engine *Engine
	mode   InputMode

	atLineStart bool
	lineCertain bool
	shadowLine  []rune

	composeBuf    []rune
	composeCursor int
}

// NewInputRouter constructs an InputRouter bound to engine in SSHPassThrough mode.
func NewInputRouter(engine *Engine) *InputRouter {
	return &InputRouter{
		engine:      engine,
		mode:        ModeSSHPassThrough,
		atLineStart: true,
		lineCertain: true,
	}
}

// Mode returns the current InputMode.
func (r *InputRouter) Mode() InputMode {
	return r.mode
}

// ComposeState returns a snapshot of the local `@` composition buffer.
func (r *InputRouter) ComposeState() ComposeState {
	return ComposeState{
		Active: r.mode == ModeLocalAtCompose,
		Text:   string(r.composeBuf),
		Cursor: r.composeCursor,
	}
}

// OnAgentExited transitions from ModeAgentPTYAttached back to ModeSSHPassThrough.
func (r *InputRouter) OnAgentExited() {
	r.mode = ModeSSHPassThrough
	r.resetLineState()
}

// HandleKey routes a single KeyEvent according to the active mode and terminal state.
func (r *InputRouter) HandleKey(ev KeyEvent) RouteAction {
	if r.mode == ModeAgentPTYAttached {
		payload := encodeEventBytes(ev)
		if len(payload) == 0 {
			return RouteAction{Kind: ActionNone}
		}
		return RouteAction{Kind: ActionSendPTY, Bytes: payload}
	}

	// Never intercept `@` while a full-screen alternate-buffer app (vim, htop, less) owns the screen.
	if r.engine != nil && r.engine.IsAltScreen() {
		if r.mode == ModeLocalAtCompose {
			r.exitComposeToSSH()
		}
		payload := encodeEventBytes(ev)
		if len(payload) == 0 {
			return RouteAction{Kind: ActionNone}
		}
		return RouteAction{Kind: ActionSendSSH, Bytes: payload}
	}

	if r.mode == ModeLocalAtCompose {
		return r.handleComposeKey(ev)
	}

	return r.handleSSHKey(ev)
}

func (r *InputRouter) handleSSHKey(ev KeyEvent) RouteAction {
	switch ev.Kind {
	case KeyForceAtCompose:
		r.enterCompose("@")
		return RouteAction{
			Kind:    ActionUpdateCompose,
			Compose: r.ComposeState(),
		}

	case KeyRune:
		if ev.Rune == '@' && r.atLineStart && r.lineCertain {
			r.enterCompose("@")
			return RouteAction{
				Kind:    ActionUpdateCompose,
				Compose: r.ComposeState(),
			}
		}
		if ev.Rune >= ' ' && ev.Rune != 0x7f {
			r.shadowLine = append(r.shadowLine, ev.Rune)
			r.atLineStart = false
		}
		return RouteAction{
			Kind:  ActionSendSSH,
			Bytes: encodeRuneBytes(ev),
		}

	case KeyBackspace:
		if r.lineCertain && len(r.shadowLine) > 0 {
			r.shadowLine = r.shadowLine[:len(r.shadowLine)-1]
			r.atLineStart = len(r.shadowLine) == 0
		} else if len(r.shadowLine) == 0 {
			r.atLineStart = true
		}
		return RouteAction{Kind: ActionSendSSH, Bytes: encodeEventBytes(ev)}

	case KeyEnter:
		if r.engine != nil && r.lineCertain && len(r.shadowLine) > 0 {
			r.engine.TrackSubmittedCommand(string(r.shadowLine))
		}
		r.resetLineState()
		return RouteAction{Kind: ActionSendSSH, Bytes: encodeEventBytes(ev)}

	case KeyCtrlC, KeyCtrlU:
		r.resetLineState()
		return RouteAction{Kind: ActionSendSSH, Bytes: encodeEventBytes(ev)}

	case KeyTab, KeyUp, KeyDown, KeyLeft, KeyRight, KeyHome, KeyEnd, KeyDelete, KeyRawSSH:
		// History recall, tab completion, or mid-line cursor motion breaks shadow buffer certainty until Enter/Ctrl+C/Ctrl+U.
		r.lineCertain = false
		r.atLineStart = false
		return RouteAction{Kind: ActionSendSSH, Bytes: encodeEventBytes(ev)}

	case KeyPaste:
		if r.atLineStart && r.lineCertain && strings.HasPrefix(ev.Text, "@") && !strings.ContainsAny(ev.Text, "\r\n") {
			r.enterCompose(ev.Text)
			return RouteAction{
				Kind:    ActionUpdateCompose,
				Compose: r.ComposeState(),
			}
		}
		if strings.ContainsAny(ev.Text, "\r\n") {
			r.lineCertain = false
			r.atLineStart = false
		} else if r.lineCertain {
			r.shadowLine = append(r.shadowLine, []rune(ev.Text)...)
			r.atLineStart = len(r.shadowLine) == 0
		}
		return RouteAction{Kind: ActionSendSSH, Bytes: encodeEventBytes(ev)}

	case KeyEscape:
		return RouteAction{Kind: ActionSendSSH, Bytes: encodeEventBytes(ev)}

	default:
		return RouteAction{Kind: ActionNone}
	}
}

func (r *InputRouter) handleComposeKey(ev KeyEvent) RouteAction {
	switch ev.Kind {
	case KeyEscape, KeyCtrlC:
		r.exitComposeToSSH()
		return RouteAction{
			Kind:    ActionCancelCompose,
			Compose: r.ComposeState(),
		}

	case KeyCtrlU:
		r.exitComposeToSSH()
		return RouteAction{
			Kind:    ActionCancelCompose,
			Compose: r.ComposeState(),
		}

	case KeyBackspace:
		if r.composeCursor <= 0 {
			return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}
		}
		// Deleting the leading '@' exits compose mode and restores SSH pass-through cleanly.
		if len(r.composeBuf) == 1 && r.composeCursor == 1 && r.composeBuf[0] == '@' {
			r.exitComposeToSSH()
			return RouteAction{
				Kind:    ActionCancelCompose,
				Compose: r.ComposeState(),
			}
		}
		r.composeBuf = append(r.composeBuf[:r.composeCursor-1], r.composeBuf[r.composeCursor:]...)
		r.composeCursor--
		if len(r.composeBuf) == 0 || r.composeBuf[0] != '@' {
			r.exitComposeToSSH()
			return RouteAction{
				Kind:    ActionCancelCompose,
				Compose: r.ComposeState(),
			}
		}
		return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}

	case KeyDelete:
		if r.composeCursor >= len(r.composeBuf) {
			return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}
		}
		if r.composeCursor == 0 && len(r.composeBuf) == 1 {
			r.exitComposeToSSH()
			return RouteAction{
				Kind:    ActionCancelCompose,
				Compose: r.ComposeState(),
			}
		}
		r.composeBuf = append(r.composeBuf[:r.composeCursor], r.composeBuf[r.composeCursor+1:]...)
		if len(r.composeBuf) == 0 || r.composeBuf[0] != '@' {
			r.exitComposeToSSH()
			return RouteAction{
				Kind:    ActionCancelCompose,
				Compose: r.ComposeState(),
			}
		}
		return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}

	case KeyLeft:
		if r.composeCursor > 1 {
			r.composeCursor--
		}
		return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}

	case KeyRight:
		if r.composeCursor < len(r.composeBuf) {
			r.composeCursor++
		}
		return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}

	case KeyHome:
		if len(r.composeBuf) > 0 {
			r.composeCursor = 1
		}
		return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}

	case KeyEnd:
		r.composeCursor = len(r.composeBuf)
		return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}

	case KeyRune:
		// Literal escape `@@` right after the initial `@` sends a single `@` to the remote shell.
		if ev.Rune == '@' && len(r.composeBuf) == 1 && r.composeCursor == 1 && r.composeBuf[0] == '@' {
			r.exitComposeToSSH()
			r.shadowLine = []rune{'@'}
			r.atLineStart = false
			r.lineCertain = true
			return RouteAction{
				Kind:    ActionSendSSH,
				Bytes:   []byte("@"),
				Compose: r.ComposeState(),
			}
		}
		if ev.Rune < ' ' && ev.Rune != '\t' {
			return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}
		}
		r.insertRunes([]rune{ev.Rune})
		return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}

	case KeyPaste:
		cleaned := sanitizePasteText(ev.Text)
		if cleaned != "" {
			r.insertRunes([]rune(cleaned))
		}
		return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}

	case KeyEnter:
		cmd, ok := ParseAtCommand(string(r.composeBuf))
		if !ok {
			return RouteAction{
				Kind:       ActionUpdateCompose,
				Compose:    r.ComposeState(),
				Validation: "Digite uma instrução após @ (ex: @ verifica o nginx ou @claude ...)",
			}
		}
		r.mode = ModeAgentPTYAttached
		r.composeBuf = nil
		r.composeCursor = 0
		return RouteAction{
			Kind:    ActionInvokeAI,
			Command: cmd,
			Compose: r.ComposeState(),
		}

	default:
		return RouteAction{Kind: ActionUpdateCompose, Compose: r.ComposeState()}
	}
}

// ParseAtCommand splits `@<agent> <prompt>` vs `@ <prompt>` into an AtCommand.
// Returns ok=false if there is no prompt text after `@` or `@<agent>`.
func ParseAtCommand(raw string) (AtCommand, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "@") {
		return AtCommand{}, false
	}
	afterAt := trimmed[1:]
	if afterAt == "" {
		return AtCommand{}, false
	}

	// `@ prompt...` (whitespace immediately after `@`) targets the configured default agent.
	if afterAt[0] == ' ' || afterAt[0] == '\t' {
		prompt := strings.TrimSpace(afterAt)
		if prompt == "" {
			return AtCommand{}, false
		}
		return AtCommand{
			Raw:    trimmed,
			Agent:  "",
			Prompt: prompt,
		}, true
	}

	// `@agent prompt...`
	splitIdx := strings.IndexAny(afterAt, " \t")
	if splitIdx < 0 {
		return AtCommand{}, false
	}
	agent := strings.ToLower(strings.TrimSpace(afterAt[:splitIdx]))
	prompt := strings.TrimSpace(afterAt[splitIdx+1:])
	if agent == "" || prompt == "" {
		return AtCommand{}, false
	}
	return AtCommand{
		Raw:    trimmed,
		Agent:  agent,
		Prompt: prompt,
	}, true
}

func (r *InputRouter) enterCompose(initial string) {
	r.mode = ModeLocalAtCompose
	r.composeBuf = []rune(initial)
	r.composeCursor = len(r.composeBuf)
}

func (r *InputRouter) exitComposeToSSH() {
	r.mode = ModeSSHPassThrough
	r.composeBuf = nil
	r.composeCursor = 0
	r.resetLineState()
}

func (r *InputRouter) resetLineState() {
	r.shadowLine = nil
	r.atLineStart = true
	r.lineCertain = true
}

func (r *InputRouter) insertRunes(runes []rune) {
	if len(runes) == 0 {
		return
	}
	updated := make([]rune, 0, len(r.composeBuf)+len(runes))
	updated = append(updated, r.composeBuf[:r.composeCursor]...)
	updated = append(updated, runes...)
	updated = append(updated, r.composeBuf[r.composeCursor:]...)
	r.composeBuf = updated
	r.composeCursor += len(runes)
}

func sanitizePasteText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

func encodeRuneBytes(ev KeyEvent) []byte {
	if len(ev.RawBytes) > 0 {
		return ev.RawBytes
	}
	if ev.Rune == 0 {
		return nil
	}
	var buf [utf8.UTFMax]byte
	n := utf8.EncodeRune(buf[:], ev.Rune)
	out := make([]byte, n)
	copy(out, buf[:n])
	return out
}

func encodeEventBytes(ev KeyEvent) []byte {
	if len(ev.RawBytes) > 0 {
		return ev.RawBytes
	}
	switch ev.Kind {
	case KeyRune:
		return encodeRuneBytes(ev)
	case KeyEnter:
		return []byte{'\r'}
	case KeyBackspace:
		return []byte{0x7f}
	case KeyDelete:
		return []byte("\x1b[3~")
	case KeyLeft:
		return []byte("\x1b[D")
	case KeyRight:
		return []byte("\x1b[C")
	case KeyUp:
		return []byte("\x1b[A")
	case KeyDown:
		return []byte("\x1b[B")
	case KeyHome:
		return []byte("\x1b[H")
	case KeyEnd:
		return []byte("\x1b[F")
	case KeyTab:
		return []byte{'\t'}
	case KeyEscape:
		return []byte{0x1b}
	case KeyCtrlC:
		return []byte{0x03}
	case KeyCtrlU:
		return []byte{0x15}
	case KeyPaste:
		return []byte(ev.Text)
	default:
		return nil
	}
}
