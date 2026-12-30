package config

import (
	"path/filepath"
	"testing"
)

func TestApplyCorrectionsAndTagStripping(t *testing.T) {
	dir := t.TempDir()
	mgr, err := NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	got := mgr.ApplyCorrections("<|zh|><|NEUTRAL|><|Speech|><|woitn|>  怒炎峡谷来个奈骑，等我回篮  ")
	want := "怒焰峡谷来个奶骑，等我回蓝"
	if got != want {
		t.Fatalf("ApplyCorrections = %q, want %q", got, want)
	}

	if mgr.ConfigPath() != filepath.Join(dir, "config.json") {
		t.Fatalf("unexpected config path: %s", mgr.ConfigPath())
	}
}

func TestPersistAppConfig(t *testing.T) {
	dir := t.TempDir()
	mgr, err := NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	if err := mgr.UpdateAppConfig(func(c *AppConfig) {
		c.PTTButton = ButtonL3
		c.PasteShortcut = PasteCtrlV
	}); err != nil {
		t.Fatalf("UpdateAppConfig failed: %v", err)
	}

	mgr2, err := NewManager(dir)
	if err != nil {
		t.Fatalf("reload NewManager failed: %v", err)
	}
	got := mgr2.GetAppConfig()
	if got.PTTButton != ButtonL3 || got.PasteShortcut != PasteCtrlV {
		t.Fatalf("reloaded config = %+v, want L3 + CtrlV", got)
	}
}
