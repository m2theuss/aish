//go:build !windows

package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/i18n"
	"github.com/matheusmota/aish/internal/terminal"
	"github.com/matheusmota/aish/internal/vault"
)

func shProfile(name, script string, extra ...string) config.CLIProfile {
	args := append([]string{"-c", script}, extra...)
	return config.CLIProfile{
		Name:         name,
		Command:      "/bin/sh",
		Transport:    config.MCPTransportHTTP,
		ConfigFormat: config.MCPConfigFormatMCPServersHTTP,
		ConfigPath:   "mcp.json",
		Args:         args,
	}
}

// connectedTab opens a tab against the in-memory SSH test server and waits until it is connected.
func connectedTab(t *testing.T, profiles ...config.CLIProfile) (*App, *TabSession) {
	t.Helper()
	i18n.Set(i18n.EN)
	host, port := startE2ESSHServer(t, t.TempDir(), "pw")
	paths := config.NewAppPaths(t.TempDir())
	if err := paths.EnsureDir(); err != nil {
		t.Fatal(err)
	}
	cat, err := config.OpenCatalog(paths.CatalogPath())
	if err != nil {
		t.Fatal(err)
	}
	v := vault.NewMemoryVault()
	ref, _ := v.Put(vault.NewPasswordSecret("pw"))
	reg := config.DefaultProfileRegistry()
	for _, p := range profiles {
		if err := reg.Upsert(p); err != nil {
			t.Fatal(err)
		}
	}
	srv, err := cat.AddServer(config.ServerEntry{Name: "T", Color: "#10B981", Host: host, Port: port, Username: "ops", AuthMethod: config.AuthPassword, CredentialRef: ref})
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(paths, cat, reg, v)
	if err := app.OpenServerTab(srv); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.CloseAllTabs)
	sess := app.tabs[0].session
	sess.SetImageReader(noImageReader{}) // never probe the real clipboard in tests

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		st, msg, _, _, tofu, _ := sess.StatusSnapshot()
		if tofu != nil {
			tofu.Resolve(true)
		}
		if st == SessionError {
			t.Fatalf("connect failed: %s", msg)
		}
		if st == SessionConnected {
			time.Sleep(100 * time.Millisecond)
			return app, sess
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out connecting")
	return nil, nil
}

func typeLine(sess *TabSession, line string) {
	for _, r := range line {
		sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: r})
	}
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEnter})
}

func waitFor(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func foreground(sess *TabSession) *AgentSession {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.fg
}

func shellText(sess *TabSession) string {
	return strings.Join(sess.Engine.RecentLines(60), "\n")
}

func procState(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	s := string(b)
	i := strings.LastIndex(s, ")")
	if i < 0 || i+2 >= len(s) {
		return ""
	}
	return s[i+2 : i+3]
}

func TestTriggerWorksAgainAfterStopAgent(t *testing.T) {
	_, sess := connectedTab(t, shProfile("sleeper", "sleep 60"))
	typeLine(sess, "@sleeper")
	waitFor(t, "agent in foreground", 5*time.Second, func() bool { return foreground(sess) != nil })

	sess.StopAgent()
	waitFor(t, "agent stopped and shell restored", 5*time.Second, func() bool {
		_, _, running, _, _, _ := sess.StatusSnapshot()
		return !running && sess.Router.Mode() == terminal.ModeSSHPassThrough
	})
	if got := len(sess.AgentsSnapshot()); got != 0 {
		t.Fatalf("stopped agent must leave the list, have %d", got)
	}

	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: '@'})
	if !sess.Router.ComposeState().Active {
		t.Fatal("@ must open the compose bar again in the same SSH session")
	}
	if hint := sess.composeHint(sess.Router.ComposeState()); !strings.Contains(hint, "sleeper") {
		t.Fatalf("agent list must be offered after stop, hint=%q", hint)
	}
}

func TestAtAgentWithoutPromptStartsInteractive(t *testing.T) {
	_, sess := connectedTab(t, shProfile("argc", `echo ARGC=$#; sleep 0.2`, "name", "{{prompt}}"))
	typeLine(sess, "@argc")
	waitFor(t, "agent finished", 6*time.Second, func() bool { return strings.Contains(shellText(sess), "ARGC=") })
	if txt := shellText(sess); !strings.Contains(txt, "ARGC=0") {
		t.Fatalf("empty prompt must not be passed as an argument:\n%s", txt)
	}
}

func TestSuspendKeepsConnectionAndResumeRestoresAgent(t *testing.T) {
	_, sess := connectedTab(t, shProfile("sleeper", "sleep 60"))
	typeLine(sess, "@sleeper")
	waitFor(t, "agent in foreground", 5*time.Second, func() bool { return foreground(sess) != nil })
	ag := foreground(sess)
	pid := ag.pty.Pid()

	sess.SuspendAgent()
	if foreground(sess) != nil || sess.Router.Mode() != terminal.ModeSSHPassThrough {
		t.Fatal("suspend must return the viewport to the shell")
	}
	if st, _, _, _, _, _ := sess.StatusSnapshot(); st != SessionConnected {
		t.Fatalf("SSH connection must stay connected, state=%v", st)
	}
	infos := sess.AgentsSnapshot()
	if len(infos) != 1 || !infos[0].Suspended || infos[0].Foreground {
		t.Fatalf("agent list after suspend: %+v", infos)
	}
	waitFor(t, "process stopped", 3*time.Second, func() bool { return procState(pid) == "T" })

	// The shell still works and a second agent can be opened.
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: '@'})
	if !sess.Router.ComposeState().Active {
		t.Fatal("@ must work while another agent is suspended")
	}
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEscape})
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyCtrlC})

	sess.ResumeAgent(ag.ID)
	if foreground(sess) != ag || sess.Router.Mode() != terminal.ModeAgentPTYAttached {
		t.Fatal("resume must bring the agent back to the foreground")
	}
	waitFor(t, "process running again", 3*time.Second, func() bool { return procState(pid) != "T" && procState(pid) != "" })
	if sess.ViewEngine() != ag.Engine {
		t.Fatal("viewport must show the agent screen after resume")
	}

	sess.EndAgent(ag.ID)
	waitFor(t, "agent ended", 5*time.Second, func() bool { return len(sess.AgentsSnapshot()) == 0 })
	if sess.Router.Mode() != terminal.ModeSSHPassThrough {
		t.Fatal("shell must own input after the agent ended")
	}
}

func TestDoubleCtrlCEndsAgentThatIgnoresSIGINT(t *testing.T) {
	_, sess := connectedTab(t, shProfile("stubborn", `trap '' INT; while true; do sleep 1; done`))
	typeLine(sess, "@stubborn")
	waitFor(t, "agent in foreground", 5*time.Second, func() bool { return foreground(sess) != nil })

	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyCtrlC})
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyCtrlC})
	waitFor(t, "agent ended by escalation", 6*time.Second, func() bool {
		_, _, running, _, _, _ := sess.StatusSnapshot()
		return !running && sess.Router.Mode() == terminal.ModeSSHPassThrough
	})
	if st, _, _, _, _, _ := sess.StatusSnapshot(); st != SessionConnected {
		t.Fatalf("SSH must stay connected, state=%v", st)
	}
}

func TestMissingAgentExecutableShowsClearMessage(t *testing.T) {
	p := shProfile("ghost", "true")
	p.Command = "definitely-missing-agent-xyz"
	_, sess := connectedTab(t, p)
	typeLine(sess, "@ghost")
	waitFor(t, "not found message", 5*time.Second, func() bool { return strings.Contains(shellText(sess), "definitely-missing-agent-xyz") })
	txt := shellText(sess)
	if !strings.Contains(txt, "was not found") || strings.Contains(txt, "$PATH") {
		t.Fatalf("unexpected message:\n%s", txt)
	}
	if sess.Router.Mode() != terminal.ModeSSHPassThrough {
		t.Fatal("shell must own input after a failed launch")
	}
}

func TestClosingTabEndsAllAgentProcesses(t *testing.T) {
	app, sess := connectedTab(t, shProfile("sleeper", "sleep 60"))
	typeLine(sess, "@sleeper")
	waitFor(t, "first agent", 5*time.Second, func() bool { return foreground(sess) != nil })
	first := foreground(sess)
	sess.SuspendAgent()
	typeLine(sess, "@sleeper")
	waitFor(t, "second agent", 5*time.Second, func() bool { return foreground(sess) != nil && foreground(sess) != first })
	pids := []int{first.pty.Pid(), foreground(sess).pty.Pid()}

	app.CloseAllTabs()
	for _, pid := range pids {
		waitFor(t, fmt.Sprintf("pid %d gone", pid), 5*time.Second, func() bool {
			st := procState(pid)
			return st == "" || st == "Z"
		})
	}
}

func TestTriggerWorksAfterContinuationExitsImmediately(t *testing.T) {
	p := shProfile("flaky", "sleep 60")
	p.ContinueArgs = []string{"-c", "echo 'No conversation found to continue'; exit 1"}
	_, sess := connectedTab(t, p)

	typeLine(sess, "@flaky")
	waitFor(t, "first run", 5*time.Second, func() bool { return foreground(sess) != nil })
	sess.StopAgent()
	waitFor(t, "first run ended", 5*time.Second, func() bool { return foreground(sess) == nil && sess.Router.Mode() == terminal.ModeSSHPassThrough })

	typeLine(sess, "@flaky")
	// The failed continuation is retried as a fresh session, which stays in the foreground.
	waitFor(t, "fresh retry running", 8*time.Second, func() bool {
		fg := foreground(sess)
		return fg != nil && time.Since(fg.startedAt) < 5*time.Second && !fg.continuation
	})
	if strings.Contains(shellText(sess), "No conversation found") {
		t.Fatalf("the failed continuation output must not be left in the shell:\n%s", shellText(sess))
	}
	sess.StopAgent()
	waitFor(t, "agent stopped", 5*time.Second, func() bool { return foreground(sess) == nil && sess.Router.Mode() == terminal.ModeSSHPassThrough })
	sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: '@'})
	if !sess.Router.ComposeState().Active {
		t.Fatal("@ must open the compose bar after the agent finished")
	}
}

func TestTriggerWorksAfterAgentExitsByItself(t *testing.T) {
	_, sess := connectedTab(t, shProfile("quick", "echo bye; exit 1"))
	for i := 0; i < 3; i++ {
		typeLine(sess, "@quick")
		waitFor(t, "agent finished", 8*time.Second, func() bool {
			return strings.Count(shellText(sess), "finished") > i && foreground(sess) == nil
		})
		sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyRune, Rune: '@'})
		if !sess.Router.ComposeState().Active {
			t.Fatalf("round %d: @ must open the compose bar after the agent exited by itself (mode %v)", i, sess.Router.Mode())
		}
		// Cancel the compose bar like the user would.
		sess.HandleKey(terminal.KeyEvent{Kind: terminal.KeyEscape})
		if sess.Router.ComposeState().Active {
			t.Fatalf("round %d: Escape must close the compose bar", i)
		}
	}
}
