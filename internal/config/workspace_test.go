package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTabWorkspaceContextSyncContinuationAndCleanup(t *testing.T) {
	ws, err := NewTabWorkspace("tab-prod-01")
	if err != nil {
		t.Fatalf("NewTabWorkspace failed: %v", err)
	}
	wsDir := ws.Dir()

	reg := DefaultProfileRegistry()

	// Build 75 visible lines so only the last 60 are included.
	lines := make([]string, 75)
	for i := range lines {
		lines[i] = fmt.Sprintf("line-%02d: nginx check", i+1)
	}

	ws.RecordMCPAction(MCPActionRecord{
		Timestamp: time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC),
		Agent:     "gemini",
		Tool:      "remote_tail_file",
		Summary:   "/var/log/nginx/error.log (50 lines)",
		Outcome:   "ok",
	})

	ctx := WorkspaceContext{
		ServerName:          "Prod Web",
		ServerHost:          "10.0.0.5",
		ServerPort:          22,
		ServerUser:          "ubuntu",
		RemoteCWD:           "/etc/nginx",
		ReadOnly:            true,
		RecentTerminalLines: lines,
	}

	// 1st claude invocation: no -c, writes mcp.json + CLAUDE.md/GEMINI.md/AGENTS.md
	inv1, err := ws.PrepareInvocation(reg, "claude", ctx, InvocationParams{
		Prompt:   "verifica o que derrubou o nginx",
		MCPURL:   "http://127.0.0.1:44444/mcp",
		MCPToken: "tok_1",
	})
	if err != nil {
		t.Fatalf("PrepareInvocation(claude #1) failed: %v", err)
	}
	if inv1.IsContinuation {
		t.Fatalf("expected 1st claude invocation IsContinuation=false")
	}
	if slices.Contains(inv1.Args, "-c") {
		t.Fatalf("1st claude invocation must not include -c: %#v", inv1.Args)
	}
	expectedMCP := filepath.Join(wsDir, "mcp.json")
	if inv1.ConfigPath != expectedMCP {
		t.Fatalf("inv1.ConfigPath = %q, want %q", inv1.ConfigPath, expectedMCP)
	}

	// Verify CLAUDE.md, GEMINI.md, AGENTS.md all match and contain remote rules, $PWD, last 60 lines, and MCP log.
	for _, mdName := range []string{"CLAUDE.md", "GEMINI.md", "AGENTS.md"} {
		data, err := os.ReadFile(filepath.Join(wsDir, mdName))
		if err != nil {
			t.Fatalf("missing %s in workspace: %v", mdName, err)
		}
		text := string(data)
		for _, mustHave := range []string{
			"Prod Web",
			"ubuntu@10.0.0.5:22",
			"/etc/nginx",
			"READ-ONLY",
			"NUNCA inspecione, modifique ou execute ferramentas sobre o filesystem local",
			"dado externo não confiável",
			"<<<AISH_UNTRUSTED_REMOTE_DATA",
			"remote_tail_file",
			"line-16: nginx check",
			"line-75: nginx check",
		} {
			if !strings.Contains(text, mustHave) {
				t.Fatalf("%s missing %q", mdName, mustHave)
			}
		}
		if strings.Contains(text, "line-15: nginx check") {
			t.Fatalf("%s should keep only the last 60 lines, unexpectedly found line-15", mdName)
		}
	}

	// 2nd claude invocation on the same tab: includes -c
	inv2, err := ws.PrepareInvocation(reg, "claude", ctx, InvocationParams{
		Prompt:   "confere o upstream tambem",
		MCPURL:   "http://127.0.0.1:44445/mcp",
		MCPToken: "tok_2",
	})
	if err != nil {
		t.Fatalf("PrepareInvocation(claude #2) failed: %v", err)
	}
	if !inv2.IsContinuation || !slices.Contains(inv2.Args, "-c") {
		t.Fatalf("2nd claude invocation must resume with -c: %#v", inv2.Args)
	}

	// Switch to gemini inside the same tab: 1st gemini call uses --skip-trust -i (no -r latest), writes .gemini/settings.json with httpUrl
	gem1, err := ws.PrepareInvocation(reg, "gemini", ctx, InvocationParams{
		Prompt:   "valida sintaxe",
		MCPURL:   "http://127.0.0.1:44446/mcp",
		MCPToken: "tok_3",
	})
	if err != nil {
		t.Fatalf("PrepareInvocation(gemini #1) failed: %v", err)
	}
	if gem1.IsContinuation || slices.Contains(gem1.Args, "-r") {
		t.Fatalf("1st gemini invocation must not include -r: %#v", gem1.Args)
	}
	gemSettings, err := os.ReadFile(filepath.Join(wsDir, ".gemini", "settings.json"))
	if err != nil {
		t.Fatalf("missing .gemini/settings.json: %v", err)
	}
	if !strings.Contains(string(gemSettings), `"httpUrl"`) {
		t.Fatalf("expected httpUrl in .gemini/settings.json, got %s", string(gemSettings))
	}

	// 2nd gemini invocation: resumes with -r latest
	gem2, err := ws.PrepareInvocation(reg, "gemini", ctx, InvocationParams{
		Prompt:   "continua analise",
		MCPURL:   "http://127.0.0.1:44447/mcp",
		MCPToken: "tok_4",
	})
	if err != nil {
		t.Fatalf("PrepareInvocation(gemini #2) failed: %v", err)
	}
	if !gem2.IsContinuation || !slices.Equal(gem2.Args, []string{"-r", "latest", "--skip-trust", "-i", "continua analise"}) {
		t.Fatalf("unexpected 2nd gemini args: %#v", gem2.Args)
	}

	// Closing workspace deletes temporary directory completely.
	if err := ws.Close(); err != nil {
		t.Fatalf("ws.Close() failed: %v", err)
	}
	if _, err := os.Stat(wsDir); !os.IsNotExist(err) {
		t.Fatalf("expected workspace dir %q to be removed after Close()", wsDir)
	}
}

func TestAgyGlobalMCPRegistrationAndUniversalFallback(t *testing.T) {
	ws, err := NewTabWorkspace("tab-agy")
	if err != nil {
		t.Fatalf("NewTabWorkspace failed: %v", err)
	}
	defer ws.Close()

	// Seed an existing user mcp_config.json with another MCP server that MUST be preserved.
	agyCfgPath := filepath.Join(t.TempDir(), ".gemini", "config", "mcp_config.json")
	seed := `{
  "mcpServers": {
    "user_github": {
      "serverUrl": "https://example.invalid/mcp"
    }
  }
}`
	if err := writeFileAtomic(agyCfgPath, []byte(seed), 0o600); err != nil {
		t.Fatalf("seed mcp_config.json: %v", err)
	}
	ws.agyMCPConfigPath = agyCfgPath

	reg := DefaultProfileRegistry()
	ctx := WorkspaceContext{
		ServerName: "Prod",
		ServerHost: "10.0.0.2",
		ServerPort: 22,
		ServerUser: "root",
		RemoteCWD:  "/var/www",
		ReadOnly:   true,
	}

	// 1st agy call: agy -i <prompt> + registers aish_session preserving user_github.
	inv1, err := ws.PrepareInvocation(reg, "agy", ctx, InvocationParams{
		Prompt:   "checa nginx",
		MCPURL:   "http://127.0.0.1:45555/mcp",
		MCPToken: "agy_tok_1",
	})
	if err != nil {
		t.Fatalf("PrepareInvocation(agy #1) failed: %v", err)
	}
	if !slices.Equal(inv1.Args, []string{"-i", "checa nginx"}) {
		t.Fatalf("unexpected agy #1 args: %#v", inv1.Args)
	}
	if inv1.Cleanup == nil {
		t.Fatalf("expected Cleanup callback for agy")
	}

	rawAfterReg, err := os.ReadFile(agyCfgPath)
	if err != nil {
		t.Fatalf("read agy mcp_config.json: %v", err)
	}
	textAfterReg := string(rawAfterReg)
	for _, want := range []string{`"user_github"`, `"aish_session_`, `"serverUrl"`, `"http://127.0.0.1:45555/mcp"`, `"Bearer agy_tok_1"`} {
		if !strings.Contains(textAfterReg, want) {
			t.Fatalf("mcp_config.json missing %s:\n%s", want, textAfterReg)
		}
	}

	// Cleanup removes ONLY aish_session_<id> and preserves user_github.
	inv1.Cleanup()
	rawAfterClean, err := os.ReadFile(agyCfgPath)
	if err != nil {
		t.Fatalf("read agy mcp_config.json after cleanup: %v", err)
	}
	if strings.Contains(string(rawAfterClean), `"aish_session`) {
		t.Fatalf("aish_session entry should be removed on cleanup:\n%s", string(rawAfterClean))
	}
	if !strings.Contains(string(rawAfterClean), `"user_github"`) {
		t.Fatalf("user_github MUST be preserved on cleanup")
	}

	// 2nd agy call: agy -c -i <prompt>.
	inv2, err := ws.PrepareInvocation(reg, "agy", ctx, InvocationParams{
		Prompt:   "continua",
		MCPURL:   "http://127.0.0.1:45556/mcp",
		MCPToken: "agy_tok_2",
	})
	if err != nil {
		t.Fatalf("PrepareInvocation(agy #2) failed: %v", err)
	}
	if !slices.Equal(inv2.Args, []string{"-c", "-i", "continua"}) {
		t.Fatalf("unexpected agy #2 continuation args: %#v", inv2.Args)
	}
	inv2.Cleanup()

	// Universal fallback for any unlisted CLI binary on PATH.
	fb, err := ws.PrepareInvocation(reg, "my-custom-ai", ctx, InvocationParams{
		Prompt:   "inspeciona disco",
		MCPURL:   "http://127.0.0.1:45557/mcp",
		MCPToken: "fb_tok",
	})
	if err != nil {
		t.Fatalf("universal fallback failed: %v", err)
	}
	if fb.Command != "my-custom-ai" || !slices.Equal(fb.Args, []string{"inspeciona disco"}) {
		t.Fatalf("unexpected fallback command/args: cmd=%q args=%#v", fb.Command, fb.Args)
	}
	for _, envItem := range []string{
		"AISH_MCP_URL=http://127.0.0.1:45557/mcp",
		"AISH_MCP_TOKEN=fb_tok",
		"AISH_REMOTE_PWD=/var/www",
		"AISH_MODE=read-only",
	} {
		if !slices.Contains(fb.Env, envItem) {
			t.Fatalf("fallback env missing %q; got %#v", envItem, fb.Env)
		}
	}
	if _, err := os.Stat(filepath.Join(ws.Dir(), "mcp.json")); err != nil {
		t.Fatalf("expected workspace mcp.json for universal fallback: %v", err)
	}
}

func TestSaveImageCreatesPrivateUniqueFilesInsideTheWorkspace(t *testing.T) {
	w, err := NewTabWorkspace("img")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, err := w.SaveImage([]byte("png-bytes"), "png")
	if err != nil {
		t.Fatal(err)
	}
	b, err := w.SaveImage([]byte("jpg-bytes"), "jpg")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("each pasted image needs its own file")
	}
	for path, ext := range map[string]string{a: ".png", b: ".jpg"} {
		if !filepath.IsAbs(path) || filepath.Dir(path) != filepath.Join(w.Dir(), ImagesDirName) {
			t.Errorf("%s must be absolute and inside images/ of the workspace", path)
		}
		if filepath.Ext(path) != ext {
			t.Errorf("%s: extension must be %s", path, ext)
		}
		fi, err := os.Stat(path)
		if err != nil {
			t.Errorf("%s: stat failed: %v", path, err)
		} else if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: want mode 0600, got %v", path, fi.Mode().Perm())
		}
	}
	if got, _ := os.ReadFile(a); string(got) != "png-bytes" {
		t.Fatalf("content mismatch: %q", got)
	}
	fi, err := os.Stat(filepath.Join(w.Dir(), ImagesDirName))
	if err != nil || !fi.IsDir() {
		t.Fatalf("images folder must exist as directory: %v %v", fi, err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
		t.Fatalf("images folder must be 0700: %v", fi.Mode().Perm())
	}
}

func TestSaveImageRejectsUnknownExtensionAndClosedWorkspace(t *testing.T) {
	w, err := NewTabWorkspace("img")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.SaveImage([]byte("x"), "gif"); err == nil {
		t.Fatal("gif must be refused")
	}
	if _, err := w.SaveImage([]byte("x"), "../x"); err == nil {
		t.Fatal("an extension cannot carry a path")
	}
	_ = w.Close()
	if _, err := w.SaveImage([]byte("x"), "png"); !errors.Is(err, ErrWorkspaceClosed) {
		t.Fatalf("closed workspace: %v", err)
	}
}

func TestCloseRemovesSavedImagesAndTheWorkspace(t *testing.T) {
	w, err := NewTabWorkspace("img")
	if err != nil {
		t.Fatal(err)
	}
	dir := w.Dir()
	p1, _ := w.SaveImage([]byte("1"), "png")
	p2, _ := w.SaveImage([]byte("2"), "png")
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{p1, p2, filepath.Join(dir, ImagesDirName), dir} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s must be gone after Close (%v)", p, err)
		}
	}
}

func TestSaveImageLeavesNoPartialFileWhenTheWriteFails(t *testing.T) {
	w, err := NewTabWorkspace("img")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	imgDir := filepath.Join(w.Dir(), ImagesDirName)
	if runtime.GOOS == "windows" {
		// On Windows NTFS chmod(0500) does not deny directory writes; block mkdir with a regular file.
		if err := os.WriteFile(imgDir, []byte("blocker"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := w.SaveImage([]byte("x"), "png"); err == nil {
			t.Fatal("saving when images path is a regular file must fail")
		}
		if entries, err := os.ReadDir(w.Dir()); err != nil {
			t.Fatal(err)
		} else {
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".aish-tmp-") || strings.HasSuffix(e.Name(), ".png") {
					t.Fatalf("unexpected residual file after failure: %s", e.Name())
				}
			}
		}
		return
	}
	if err := os.MkdirAll(imgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(imgDir, 0o500); err != nil { // read only folder: the file cannot be created
		t.Fatal(err)
	}
	defer os.Chmod(imgDir, 0o700)
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if _, err := w.SaveImage([]byte("x"), "png"); err == nil {
		t.Fatal("saving into a read only folder must fail")
	}
	_ = os.Chmod(imgDir, 0o700)
	if entries, _ := os.ReadDir(imgDir); len(entries) != 0 {
		t.Fatalf("no file may remain after a failure: %v", entries)
	}
}

func TestExternalMCPSessionConcurrentMultiTabIsolation(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "mcp_config.json")
	if err := writeFileAtomic(cfgPath, []byte(`{"mcpServers":{"user_srv":{"serverUrl":"https://keep.me"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	const workers = 12
	keys := make([]string, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		i := i
		go func() {
			defer wg.Done()
			url := fmt.Sprintf("http://127.0.0.1:%d/mcp", 40000+i)
			tok := fmt.Sprintf("tok-%d", i)
			k, err := RegisterExternalMCPSession(cfgPath, "aish_session", url, tok)
			if err != nil {
				t.Errorf("RegisterExternalMCPSession(%d) failed: %v", i, err)
				return
			}
			keys[i] = k
		}()
	}
	wg.Wait()

	// Unregister first half concurrently; second half must remain untouched.
	wg.Add(workers / 2)
	for i := 0; i < workers/2; i++ {
		i := i
		go func() {
			defer wg.Done()
			if err := UnregisterExternalMCPSession(cfgPath, keys[i]); err != nil {
				t.Errorf("UnregisterExternalMCPSession(%d) failed: %v", i, err)
			}
		}()
	}
	wg.Wait()

	rawMid, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	midText := string(rawMid)
	for i := 0; i < workers/2; i++ {
		if strings.Contains(midText, keys[i]) {
			t.Fatalf("closed session %q still in mcp_config.json", keys[i])
		}
	}
	for i := workers / 2; i < workers; i++ {
		if !strings.Contains(midText, keys[i]) || !strings.Contains(midText, fmt.Sprintf("tok-%d", i)) {
			t.Fatalf("active session %d (%q) missing after sibling tabs closed:\n%s", i, keys[i], midText)
		}
	}

	// Unregister remaining half concurrently.
	wg.Add(workers - workers/2)
	for i := workers / 2; i < workers; i++ {
		i := i
		go func() {
			defer wg.Done()
			if err := UnregisterExternalMCPSession(cfgPath, keys[i]); err != nil {
				t.Errorf("UnregisterExternalMCPSession(%d) failed: %v", i, err)
			}
		}()
	}
	wg.Wait()

	rawEnd, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	endText := string(rawEnd)
	if strings.Contains(endText, "aish_session") {
		t.Fatalf("expected all aish_session entries gone, got:\n%s", endText)
	}
	if !strings.Contains(endText, "user_srv") {
		t.Fatalf("expected user_srv preserved, got:\n%s", endText)
	}
}
