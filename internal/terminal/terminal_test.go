package terminal

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEngineANSITrueColorScrollbackSelectionAndRecentLines(t *testing.T) {
	eng := NewEngine(40, 5, 5000)

	// Stream 80 lines so 75 scroll into scrollback and 5 stay visible.
	for i := 1; i <= 80; i++ {
		_, err := eng.Write([]byte(fmt.Sprintf("log-line-%03d\r\n", i)))
		if err != nil {
			t.Fatalf("Write failed: %v", err)
		}
	}

	if sb := eng.ScrollbackLen(); sb == 0 {
		t.Fatalf("expected non-zero scrollback lines after 80 lines in 5-row viewport")
	}

	// Verify TrueColor SGR rendering on current screen.
	_, _ = eng.Write([]byte("\x1b[38;2;255;100;50mERR_COLOR\x1b[0m"))
	snap := eng.Snapshot()
	lastRow := snap.Lines[snap.Rows-1]
	if lastRow[0].Content != "E" || lastRow[0].FG != (color.NRGBA{R: 255, G: 100, B: 50, A: 255}) {
		t.Fatalf("expected TrueColor RGB(255,100,50) on cell[0], got %+v", lastRow[0])
	}

	// Verify text selection and clipboard extraction.
	eng.StartSelection(0, snap.Rows-1)
	eng.UpdateSelection(8, snap.Rows-1)
	if !eng.HasSelection() {
		t.Fatalf("expected active selection")
	}
	if sel := eng.SelectedText(); sel != "ERR_COLOR" {
		t.Fatalf("SelectedText() = %q, want %q", sel, "ERR_COLOR")
	}

	// Verify scrollback scrolling shifts visible snapshot upward.
	eng.ScrollLines(10)
	if eng.ScrollOffset() != 10 {
		t.Fatalf("ScrollOffset = %d, want 10", eng.ScrollOffset())
	}
	eng.ScrollToBottom()
	if eng.ScrollOffset() != 0 {
		t.Fatalf("ScrollOffset after ScrollToBottom = %d, want 0", eng.ScrollOffset())
	}

	// Verify RecentLines(60) extracts bounded tail including scrollback lines.
	recent := eng.RecentLines(60)
	if len(recent) > 60 || len(recent) < 10 {
		t.Fatalf("unexpected RecentLines(60) length: %d", len(recent))
	}
	if !slices.Contains(recent, "ERR_COLOR") {
		t.Fatalf("RecentLines missing latest ERR_COLOR line: %#v", recent)
	}
	if slices.Contains(recent, "log-line-001") {
		t.Fatalf("RecentLines(60) should not retain ancient line 001")
	}

	// Verify resize updates snapshot dimensions.
	eng.Resize(100, 30)
	if resized := eng.Snapshot(); resized.Cols != 100 || resized.Rows != 30 {
		t.Fatalf("unexpected resized dimensions %dx%d", resized.Cols, resized.Rows)
	}
}

func TestEngineAltScreenAndResilientPWDTracking(t *testing.T) {
	eng := NewEngine(80, 24, 5000)
	eng.SetHomeDir("/home/ubuntu")
	if eng.PWD() != "/home/ubuntu" {
		t.Fatalf("initial PWD = %q, want /home/ubuntu", eng.PWD())
	}

	// Local `cd` fallback tracking.
	eng.TrackSubmittedCommand("cd /etc/nginx")
	if eng.PWD() != "/etc/nginx" {
		t.Fatalf("PWD after cd /etc/nginx = %q", eng.PWD())
	}
	eng.TrackSubmittedCommand("cd sites-enabled")
	if eng.PWD() != "/etc/nginx/sites-enabled" {
		t.Fatalf("PWD after relative cd = %q", eng.PWD())
	}
	eng.TrackSubmittedCommand("cd ..")
	if eng.PWD() != "/etc/nginx" {
		t.Fatalf("PWD after cd .. = %q", eng.PWD())
	}
	eng.TrackSubmittedCommand("cd -")
	if eng.PWD() != "/etc/nginx/sites-enabled" {
		t.Fatalf("PWD after cd - = %q", eng.PWD())
	}
	eng.TrackSubmittedCommand("cd ~/logs")
	if eng.PWD() != "/home/ubuntu/logs" {
		t.Fatalf("PWD after cd ~/logs = %q", eng.PWD())
	}

	// Compound pipeline should NOT corrupt PWD heuristically.
	eng.TrackSubmittedCommand("cd /tmp && ls -la")
	if eng.PWD() != "/home/ubuntu/logs" {
		t.Fatalf("compound cd should not overwrite PWD, got %q", eng.PWD())
	}

	// Authoritative OSC 7 overrides with URL-decoded path.
	_, _ = eng.Write([]byte("\x1b]7;file://prod-web-01/var/log/my%20app\x07"))
	if eng.PWD() != "/var/log/my app" {
		t.Fatalf("PWD after OSC 7 = %q, want %q", eng.PWD(), "/var/log/my app")
	}

	// Alternate screen activation/deactivation.
	_, _ = eng.Write([]byte("\x1b[?1049h"))
	if !eng.IsAltScreen() {
		t.Fatalf("expected IsAltScreen() == true after DECSET 1049")
	}
	_, _ = eng.Write([]byte("\x1b[?1049l"))
	if eng.IsAltScreen() {
		t.Fatalf("expected IsAltScreen() == false after DECRST 1049")
	}
}

func TestParseAtCommandVariants(t *testing.T) {
	cases := []struct {
		raw        string
		wantOK     bool
		wantAgent  string
		wantPrompt string
	}{
		{"@ verifica o que derrubou o nginx", true, "", "verifica o que derrubou o nginx"},
		{"@claude verifica o que derrubou o nginx", true, "claude", "verifica o que derrubou o nginx"},
		{"@GEMINI   checa a porta 443  ", true, "gemini", "checa a porta 443"},
		{"@", false, "", ""},
		{"@   ", false, "", ""},
		{"@claude", true, "claude", ""},
		{"@claude   ", true, "claude", ""},
		{"@/etc/passwd", false, "", ""},
		{"ls -la", false, "", ""},
	}
	for _, tc := range cases {
		cmd, ok := ParseAtCommand(tc.raw)
		if ok != tc.wantOK {
			t.Fatalf("ParseAtCommand(%q) ok=%v, want %v", tc.raw, ok, tc.wantOK)
		}
		if ok && (cmd.Agent != tc.wantAgent || cmd.Prompt != tc.wantPrompt) {
			t.Fatalf("ParseAtCommand(%q) = %+v, want agent=%q prompt=%q", tc.raw, cmd, tc.wantAgent, tc.wantPrompt)
		}
	}
}

func TestInputRouterTriggerCompositionEdgeCases(t *testing.T) {
	eng := NewEngine(80, 24, 5000)
	eng.SetHomeDir("/home/deploy")
	router := NewInputRouter(eng)

	// 1. Typing @ at start of normal shell line enters local compose without sending anything to SSH.
	act := router.HandleKey(KeyEvent{Kind: KeyRune, Rune: '@'})
	if act.Kind != ActionUpdateCompose || router.Mode() != ModeLocalAtCompose || act.Compose.Text != "@" {
		t.Fatalf("expected local compose start, got %+v", act)
	}

	// 2. Typing @@ escapes to a literal '@' sent to SSH and exits compose mode.
	escAct := router.HandleKey(KeyEvent{Kind: KeyRune, Rune: '@'})
	if escAct.Kind != ActionSendSSH || string(escAct.Bytes) != "@" || router.Mode() != ModeSSHPassThrough {
		t.Fatalf("expected @@ literal escape to SSH, got %+v", escAct)
	}

	// Reset with Ctrl+C, then test cancelling compose via Backspace and Escape.
	router.HandleKey(KeyEvent{Kind: KeyCtrlC})
	router.HandleKey(KeyEvent{Kind: KeyRune, Rune: '@'})
	cancelBS := router.HandleKey(KeyEvent{Kind: KeyBackspace})
	if cancelBS.Kind != ActionCancelCompose || router.Mode() != ModeSSHPassThrough {
		t.Fatalf("expected Backspace on leading @ to cancel compose, got %+v", cancelBS)
	}

	router.HandleKey(KeyEvent{Kind: KeyRune, Rune: '@'})
	for _, r := range "claude test" {
		router.HandleKey(KeyEvent{Kind: KeyRune, Rune: r})
	}
	cancelEsc := router.HandleKey(KeyEvent{Kind: KeyEscape})
	if cancelEsc.Kind != ActionCancelCompose || router.Mode() != ModeSSHPassThrough {
		t.Fatalf("expected Escape to cancel compose, got %+v", cancelEsc)
	}

	// 3. Typing command, backspacing completely, then typing @ still intercepts; typing @ mid-command does NOT intercept.
	for _, r := range "echo user@host" {
		a := router.HandleKey(KeyEvent{Kind: KeyRune, Rune: r})
		if a.Kind != ActionSendSSH {
			t.Fatalf("mid-line '@' in email/host must pass through to SSH, got %+v", a)
		}
	}
	router.HandleKey(KeyEvent{Kind: KeyEnter})

	// Type 'ls', erase both chars with Backspace, then type '@' -> intercepts!
	router.HandleKey(KeyEvent{Kind: KeyRune, Rune: 'l'})
	router.HandleKey(KeyEvent{Kind: KeyRune, Rune: 's'})
	router.HandleKey(KeyEvent{Kind: KeyBackspace})
	router.HandleKey(KeyEvent{Kind: KeyBackspace})
	if a := router.HandleKey(KeyEvent{Kind: KeyRune, Rune: '@'}); a.Kind != ActionUpdateCompose {
		t.Fatalf("expected @ after erasing entire shadow line to enter compose, got %+v", a)
	}

	// Edit inside compose with arrows, paste, Home, and submit with Enter.
	for _, r := range "gemini " {
		router.HandleKey(KeyEvent{Kind: KeyRune, Rune: r})
	}
	router.HandleKey(KeyEvent{Kind: KeyPaste, Text: "verifica\nlogs"})
	// Move left 4 runes ("logs"), insert "os ", then submit.
	for i := 0; i < 4; i++ {
		router.HandleKey(KeyEvent{Kind: KeyLeft})
	}
	for _, r := range "os " {
		router.HandleKey(KeyEvent{Kind: KeyRune, Rune: r})
	}
	submit := router.HandleKey(KeyEvent{Kind: KeyEnter})
	if submit.Kind != ActionInvokeAI || submit.Command.Agent != "gemini" || submit.Command.Prompt != "verifica os logs" {
		t.Fatalf("unexpected InvokeAI result: %+v", submit)
	}
	if router.Mode() != ModeAgentPTYAttached {
		t.Fatalf("expected ModeAgentPTYAttached after submit, got %v", router.Mode())
	}

	// 4. While agent is attached, input routes to local PTY.
	ptyAct := router.HandleKey(KeyEvent{Kind: KeyRune, Rune: 'y'})
	if ptyAct.Kind != ActionSendPTY || string(ptyAct.Bytes) != "y" {
		t.Fatalf("expected ActionSendPTY while agent attached, got %+v", ptyAct)
	}

	// Agent exits -> seamlessly back to SSHPassThrough.
	router.OnAgentExited()
	if router.Mode() != ModeSSHPassThrough {
		t.Fatalf("expected ModeSSHPassThrough after OnAgentExited")
	}

	// 5. Alternate screen (vim/htop) MUST bypass '@' interception completely.
	_, _ = eng.Write([]byte("\x1b[?1049h"))
	altAct := router.HandleKey(KeyEvent{Kind: KeyRune, Rune: '@'})
	if altAct.Kind != ActionSendSSH || string(altAct.Bytes) != "@" || router.Mode() != ModeSSHPassThrough {
		t.Fatalf("expected '@' in alternate screen to pass through to SSH, got %+v", altAct)
	}
	_, _ = eng.Write([]byte("\x1b[?1049l"))

	// 6. Local `cd` tracked via KeyEnter updates Engine.PWD().
	for _, r := range "cd /etc/systemd" {
		router.HandleKey(KeyEvent{Kind: KeyRune, Rune: r})
	}
	router.HandleKey(KeyEvent{Kind: KeyEnter})
	if !strings.HasSuffix(eng.PWD(), "/etc/systemd") {
		t.Fatalf("expected Engine.PWD()=/etc/systemd after cd + Enter, got %q", eng.PWD())
	}
}

func writeWithin(t *testing.T, eng *Engine, data string, d time.Duration) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		_, _ = eng.Write([]byte(data))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("Engine.Write(%q) blocked for more than %v", data, d)
	}
}

func TestEngineWriteNeverBlocksWithoutResponseWriter(t *testing.T) {
	eng := NewEngine(80, 24, 100)
	defer eng.Close()

	// No response writer registered: replies must be drained and discarded, never block Write.
	for i := 0; i < 50; i++ {
		writeWithin(t, eng, "\x1b[6n\x1b[c\x1b]11;?\x07", 2*time.Second)
	}
}

func TestEngineForwardsDSRReplyToResponseWriter(t *testing.T) {
	eng := NewEngine(80, 24, 100)
	defer eng.Close()

	replies := make(chan string, 8)
	eng.SetResponseWriter(func(b []byte) { replies <- string(b) })

	writeWithin(t, eng, "\x1b[6n", 2*time.Second)
	select {
	case got := <-replies:
		if got != "\x1b[1;1R" {
			t.Fatalf("DSR reply = %q, want %q", got, "\x1b[1;1R")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("no DSR reply forwarded to response writer")
	}

	writeWithin(t, eng, "\r\nabc\x1b[6n", 2*time.Second)
	select {
	case got := <-replies:
		if got != "\x1b[2;4R" {
			t.Fatalf("DSR reply after output = %q, want %q", got, "\x1b[2;4R")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("no DSR reply after cursor movement")
	}
}

// The @ trigger must not depend on UI language: the terminal package cannot import i18n.
func TestTriggerIndependentOfUILanguage(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		if strings.Contains(string(b), "internal/i18n") {
			t.Errorf("%s imports i18n", f)
		}
	}
}

func TestAtAgentWithoutPromptInvokesInteractive(t *testing.T) {
	eng := NewEngine(80, 24, 100)
	defer eng.Close()
	r := NewInputRouter(eng)
	for _, ch := range "@claude" {
		r.HandleKey(KeyEvent{Kind: KeyRune, Rune: ch})
	}
	act := r.HandleKey(KeyEvent{Kind: KeyEnter})
	if act.Kind != ActionInvokeAI || act.Command.Agent != "claude" || act.Command.Prompt != "" {
		t.Fatalf("unexpected action: %+v", act)
	}
	if r.Mode() != ModeAgentPTYAttached {
		t.Fatal("agent should be attached")
	}
}

func TestBareAtStaysInComposeAndSuggestions(t *testing.T) {
	eng := NewEngine(80, 24, 100)
	defer eng.Close()
	r := NewInputRouter(eng)
	r.SetAgentNames(func() []string { return []string{"alpha", "beta"} })
	r.HandleKey(KeyEvent{Kind: KeyRune, Rune: '@'})
	act := r.HandleKey(KeyEvent{Kind: KeyEnter})
	if act.Kind != ActionUpdateCompose || act.Validation != ValidationNeedAgentOrPrompt || !r.ComposeState().Active {
		t.Fatalf("bare @ must stay composing: %+v", act)
	}
	if got := AgentSuggestions("@", []string{"alpha", "beta"}); len(got) != 2 {
		t.Fatalf("suggestions for @: %v", got)
	}
	if got := AgentSuggestions("@be", []string{"alpha", "beta"}); len(got) != 1 || got[0] != "beta" {
		t.Fatalf("suggestions for @be: %v", got)
	}
	if AgentSuggestions("@beta x", []string{"beta"}) != nil {
		t.Fatal("no suggestions once a space was typed")
	}
	r.HandleKey(KeyEvent{Kind: KeyRune, Rune: 'a'})
	r.HandleKey(KeyEvent{Kind: KeyTab})
	if r.ComposeState().Text != "@alpha " {
		t.Fatalf("tab completion: %q", r.ComposeState().Text)
	}
}

func TestTriggerWorksAgainAfterAgentStoppedOrSuspended(t *testing.T) {
	for _, leave := range []string{"exit", "detach"} {
		eng := NewEngine(80, 24, 100)
		r := NewInputRouter(eng)
		for _, ch := range "@claude hi" {
			r.HandleKey(KeyEvent{Kind: KeyRune, Rune: ch})
		}
		r.HandleKey(KeyEvent{Kind: KeyEnter})
		if leave == "exit" {
			r.OnAgentExited()
		} else {
			r.DetachAgent()
		}
		if r.Mode() != ModeSSHPassThrough {
			t.Fatalf("%s: mode %v", leave, r.Mode())
		}
		if a := r.HandleKey(KeyEvent{Kind: KeyRune, Rune: '@'}); a.Kind != ActionUpdateCompose || !r.ComposeState().Active {
			t.Fatalf("%s: @ must open compose again: %+v", leave, a)
		}
		eng.Close()
	}
}

func TestCtrlCEscalatesOnSecondPressWithinWindow(t *testing.T) {
	eng := NewEngine(80, 24, 100)
	defer eng.Close()
	r := NewInputRouter(eng)
	now := time.Unix(1000, 0)
	r.SetClock(func() time.Time { return now })
	r.AttachAgent()

	first := r.HandleKey(KeyEvent{Kind: KeyCtrlC})
	if first.Kind != ActionSendPTY || len(first.Bytes) != 1 || first.Bytes[0] != 0x03 {
		t.Fatalf("first Ctrl+C must go to the agent: %+v", first)
	}
	now = now.Add(500 * time.Millisecond)
	if second := r.HandleKey(KeyEvent{Kind: KeyCtrlC}); second.Kind != ActionEscalateAgent {
		t.Fatalf("second Ctrl+C within window must escalate: %+v", second)
	}
	// Outside the window it is forwarded again.
	now = now.Add(5 * time.Second)
	if a := r.HandleKey(KeyEvent{Kind: KeyCtrlC}); a.Kind != ActionSendPTY {
		t.Fatalf("Ctrl+C after window must be forwarded: %+v", a)
	}
	now = now.Add(5 * time.Second)
	if a := r.HandleKey(KeyEvent{Kind: KeyCtrlC}); a.Kind != ActionSendPTY {
		t.Fatalf("spaced Ctrl+C must not escalate: %+v", a)
	}
}
