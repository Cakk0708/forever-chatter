//go:build windows

package autostart

import (
	"os"
	"os/exec"
)

const (
	runKey   = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	valueKey = "ChatterVoice"
)

func IsEnabled() bool {
	cmd := exec.Command("reg", "query", runKey, "/v", valueKey)
	return cmd.Run() == nil
}

func SetEnabled(enable bool) error {
	if !enable {
		_ = exec.Command("reg", "delete", runKey, "/v", valueKey, "/f").Run()
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return exec.Command("reg", "add", runKey, "/v", valueKey, "/t", "REG_SZ", "/d", `"`+exe+`"`, "/f").Run()
}
