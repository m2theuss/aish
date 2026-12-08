package winres

import (
	"bytes"
	"debug/pe"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func tinySamplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 0x3F, G: 0xB9, B: 0x50, A: 0xFF})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEncodeICOFromPNGAndBuildIconSyso(t *testing.T) {
	ico, err := EncodeICOFromPNG(tinySamplePNG(t))
	if err != nil {
		t.Fatalf("EncodeICOFromPNG failed: %v", err)
	}
	slices, err := parseICO(ico)
	if err != nil {
		t.Fatalf("parseICO failed: %v", err)
	}
	if len(slices) != len(defaultIconSizes) {
		t.Fatalf("got %d ico frames, want %d", len(slices), len(defaultIconSizes))
	}

	syso, err := BuildIconSyso(ico, "amd64")
	if err != nil {
		t.Fatalf("BuildIconSyso failed: %v", err)
	}

	f, err := pe.NewFile(bytes.NewReader(syso))
	if err != nil {
		t.Fatalf("pe.NewFile on generated .syso failed: %v", err)
	}
	defer f.Close()
	if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		t.Fatalf("machine = %#x, want %#x", f.Machine, pe.IMAGE_FILE_MACHINE_AMD64)
	}
	sec := f.Section(".rsrc")
	if sec == nil {
		t.Fatal("generated .syso missing .rsrc section")
	}
	if int(sec.NumberOfRelocations) != len(slices)+1 {
		t.Fatalf("relocations = %d, want %d", sec.NumberOfRelocations, len(slices)+1)
	}
	rsrcData, err := sec.Data()
	if err != nil {
		t.Fatal(err)
	}
	if ids, err := findResourceIDs(rsrcData, rtIcon); err != nil || len(ids) != len(slices) {
		t.Fatalf("RT_ICON ids = %v, err = %v", ids, err)
	}
	if ids, err := findResourceIDs(rsrcData, rtGroupIcon); err != nil || len(ids) != 1 || ids[0] != mainIconID {
		t.Fatalf("RT_GROUP_ICON ids = %v, err = %v", ids, err)
	}
}

func TestGoLinkAcceptsGeneratedSysoAndEmbedsVerifiableIcon(t *testing.T) {
	dir := t.TempDir()
	icoPath := filepath.Join("..", "..", "packaging", "aish.ico")
	ico, err := os.ReadFile(icoPath)
	if err != nil {
		ico, err = EncodeICOFromPNG(tinySamplePNG(t))
		if err != nil {
			t.Fatal(err)
		}
	}
	syso, err := BuildIconSyso(ico, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rsrc_windows_amd64.syso"), syso, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module iconsmoketest\n\ngo 1.25.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	outExe := filepath.Join(dir, "out.exe")
	cmd := exec.Command("go", "build", "-o", outExe, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build with generated .syso failed: %v\n%s", err, out)
	}
	if err := VerifyPEHasIcon(outExe); err != nil {
		t.Fatalf("VerifyPEHasIcon(%q) failed: %v", outExe, err)
	}
}
