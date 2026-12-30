package wowsync

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseTriggerKey(t *testing.T) {
	sample := `
ChatterDB = {
	["namespaces"] = {
		["GamepadVoice"] = {
			["profiles"] = {
				["Default"] = {
					["triggerKey"] = "PADLSTICK",
					["fontSize"] = 16,
				},
			},
		},
	},
}
`
	btn, raw, ok := ParseTriggerKey(sample)
	if !ok || raw != "PADLSTICK" || btn != "l3" {
		t.Fatalf("ParseTriggerKey = (%q, %q, %v), want (l3, PADLSTICK, true)", btn, raw, ok)
	}
}

func TestReadLatestFromFakeWoWDir(t *testing.T) {
	root := t.TempDir()
	svDir := filepath.Join(root, "_forever_", "WTF", "Account", "TESTACC", "SavedVariables")
	if err := os.MkdirAll(svDir, 0o755); err != nil {
		t.Fatal(err)
	}
	luaPath := filepath.Join(svDir, "Chatter.lua")
	if err := os.WriteFile(luaPath, []byte(`ChatterDB = { ["triggerKey"] = "PADBACK" }`), 0o644); err != nil {
		t.Fatal(err)
	}

	res := ReadLatest(root)
	if !res.Found || res.Button != "options" || res.RawKey != "PADBACK" {
		t.Fatalf("ReadLatest = %+v, want Found=true Button=options RawKey=PADBACK", res)
	}
}
