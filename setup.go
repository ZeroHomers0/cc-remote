package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

//go:embed install.ps1
var installer string

func setup(mode string) error {
	path, e := os.Executable()
	if e != nil {
		return e
	}
	arg := ""
	if mode == "purge" {
		arg = " -Purge"
	} else if mode == "remove" {
		arg = " -Remove"
	}
	script := "try { & {\n" + strings.TrimPrefix(installer, "\ufeff") + "\n}" + arg + " } catch { Add-Type -AssemblyName System.Windows.Forms; [void][Windows.Forms.MessageBox]::Show($_.Exception.Message,'CC Remote'); exit 1 }"
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, utf16.Encode([]rune(script)))
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(buf.Bytes()))
	cmd.Env = append(os.Environ(), "CC_SETUP_BINARY="+path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
