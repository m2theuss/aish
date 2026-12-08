package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matheusmota/aish/internal/clipimage"
	"github.com/matheusmota/aish/internal/config"
	"github.com/matheusmota/aish/internal/settings"
)

func TestResolveDefaultAgentPriorityWithoutHardcodedLiteral(t *testing.T) {
	dir := t.TempDir()
	reg := config.DefaultProfileRegistry()
	reg.DefaultAgent = "agy"

	if got := resolveDefaultAgent("srv-cli", dir, reg); got != "srv-cli" {
		t.Fatalf("server default must win, got %q", got)
	}
	if got := resolveDefaultAgent("", dir, reg); got != "agy" {
		t.Fatalf("agents.json default must be used when server/settings empty, got %q", got)
	}
	if err := settings.Set(dir, "default_agent", "custom-from-settings"); err != nil {
		t.Fatal(err)
	}
	if got := resolveDefaultAgent("", dir, reg); got != "custom-from-settings" {
		t.Fatalf("settings.json default_agent must win over agents.json, got %q", got)
	}
	if got := resolveDefaultAgent("", "", nil); got != "" {
		t.Fatalf("no hardcoded fallback literal expected when all sources empty, got %q", got)
	}
}

func TestDeliverImageWorksForGenericFallbackAgentAndRespectsNone(t *testing.T) {
	_, sess := connectedTab(t)

	// Attach a simulated foreground generic agent not listed in agents.json.
	sess.mu.Lock()
	sess.fg = &AgentSession{ID: 1, Name: "ia-ultra-hight", DisplayName: "ia-ultra-hight"}
	sess.mu.Unlock()

	pngBytes := append([]byte("\x89PNG\r\n\x1a\n"), []byte("payload")...)
	sess.deliverImage(clipimage.Image{Data: pngBytes, Format: clipimage.PNG})

	entries, err := os.ReadDir(filepath.Join(sess.Workspace.Dir(), config.ImagesDirName))
	if err != nil || len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), ".png") {
		t.Fatalf("expected 1 saved PNG for generic fallback agent, got entries=%v err=%v", entries, err)
	}

	// Switch to a profile explicitly declaring image_paste: "none" (codex preset).
	sess.mu.Lock()
	sess.fg = &AgentSession{ID: 2, Name: "codex", DisplayName: "codex"}
	sess.mu.Unlock()
	sess.deliverImage(clipimage.Image{Data: pngBytes, Format: clipimage.PNG})

	entriesAfter, err := os.ReadDir(filepath.Join(sess.Workspace.Dir(), config.ImagesDirName))
	if err != nil || len(entriesAfter) != 1 {
		t.Fatalf("image_paste:none profile must not save another image, got %v (err=%v)", entriesAfter, err)
	}
	if notice := sess.Notice(); notice == "" {
		t.Fatal("expected unsupported notice when image_paste is none")
	}
}
