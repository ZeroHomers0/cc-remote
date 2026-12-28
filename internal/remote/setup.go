package remote

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf16"
)

//go:embed windows/install.ps1
var installer string

func setup(mode string) error {
	path, e := os.Executable()
	if e != nil {
		return e
	}
	arg := ""
	if mode == "purge" {
		arg = " -Purge"
	} else if mode == "configure" {
		arg = " -Configure"
	} else if mode == "remove" {
		arg = " -Remove"
	}
	script := "try { & {\n" + strings.TrimPrefix(installer, "\ufeff") + "\n}" + arg + " } catch { Add-Type -AssemblyName System.Windows.Forms; [void][Windows.Forms.MessageBox]::Show($_.Exception.Message,'CC Remote'); exit 1 }"
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, utf16.Encode([]rune(script)))
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(buf.Bytes()))
	cmd.Env = append(os.Environ(), "CC_SETUP_BINARY="+path)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000 /* CREATE_NO_WINDOW */}
	return cmd.Run()
}

//go:embed windows/panel.cs
var panelCode string

//go:embed windows/panel.ps1
var panelScript string

func watchPanel(ctx context.Context, pid int, url string, first bool) {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, utf16.Encode([]rune(strings.TrimPrefix(panelScript, "\ufeff"))))
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(buf.Bytes()))
	cmd.Env = append(os.Environ(), "CC_PANEL_FIRST="+strconv.FormatBool(first), "CC_PANEL_INSTALL="+strings.TrimPrefix(installer, "\ufeff"), "CC_PANEL_CS="+strings.TrimPrefix(panelCode, "\ufeff"), "CC_PANEL_PID="+strconv.Itoa(os.Getpid()), "CC_PANEL_HOST="+strconv.Itoa(pid), "CC_PANEL_URL="+url)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000 /* CREATE_NO_WINDOW */}
	if err := cmd.Run(); err != nil && ctx.Err() == nil {
		log.Printf("panel stopped: %v", err)
	}
}
