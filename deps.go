//go:build tools

package aish

import (
	_ "gioui.org/app"
	_ "github.com/aymanbagabas/go-pty"
	_ "github.com/charmbracelet/x/vt"
	_ "github.com/godbus/dbus/v5"
	_ "github.com/modelcontextprotocol/go-sdk/mcp"
	_ "github.com/pkg/sftp"
	_ "golang.org/x/crypto/ssh"
	_ "golang.org/x/sys/cpu"
)
