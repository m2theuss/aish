// Command aish-winres generates the Windows COFF .syso icon resource in pure Go
// and verifies that compiled Windows binaries embed the icon resource.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/matheusmota/aish/internal/winres"
)

func main() {
	var (
		icoPath    = flag.String("ico", "packaging/aish.ico", "path to Windows .ico file")
		pngPath    = flag.String("png", "assets/aish-logo.png", "fallback PNG logo path when .ico is missing")
		arch       = flag.String("arch", "amd64", "target Windows architecture (amd64 or arm64)")
		outPath    = flag.String("out", "", "output .syso path")
		verifyList = flag.String("verify", "", "comma-separated Windows .exe paths to verify RT_GROUP_ICON")
	)
	flag.Parse()

	if *outPath != "" {
		icoBytes, err := loadOrBuildICO(*icoPath, *pngPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "aish-winres: %v\n", err)
			os.Exit(1)
		}
		syso, err := winres.BuildIconSyso(icoBytes, *arch)
		if err != nil {
			fmt.Fprintf(os.Stderr, "aish-winres: build syso: %v\n", err)
			os.Exit(1)
		}
		if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "aish-winres: mkdir: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(*outPath, syso, 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "aish-winres: write %s: %v\n", *outPath, err)
			os.Exit(1)
		}
	}

	if *verifyList != "" {
		for _, p := range strings.Split(*verifyList, ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if err := winres.VerifyPEHasIcon(p); err != nil {
				fmt.Fprintf(os.Stderr, "aish-winres: verify %s: %v\n", p, err)
				os.Exit(1)
			}
		}
	}
}

func loadOrBuildICO(icoPath, pngPath string) ([]byte, error) {
	if icoPath != "" {
		if data, err := os.ReadFile(icoPath); err == nil {
			return data, nil
		}
	}
	if pngPath == "" {
		return nil, fmt.Errorf("neither %q nor a PNG source was provided", icoPath)
	}
	pngBytes, err := os.ReadFile(pngPath)
	if err != nil {
		return nil, fmt.Errorf("read PNG icon source %q: %w", pngPath, err)
	}
	return winres.EncodeICOFromPNG(pngBytes)
}
