package command

import (
	"testing"

	"c2agent/internal/protocol"
)

// The action table must stay in sync with the wire protocol: same code and the
// same ordered parameter names (the native backend relies on the order).
func TestSpecsMatchProtocolActions(t *testing.T) {
	for _, s := range Specs {
		a, ok := protocol.ActionByName(s.Name)
		if !ok {
			t.Errorf("action %q has no protocol code", s.Name)
			continue
		}
		if a.Code != s.Code {
			t.Errorf("%s: code mismatch: spec=%#x protocol=%#x", s.Name, s.Code, a.Code)
		}
		if len(a.Params) != len(s.Params) {
			t.Errorf("%s: param count mismatch: spec=%d protocol=%d", s.Name, len(s.Params), len(a.Params))
			continue
		}
		for i := range a.Params {
			if a.Params[i] != s.Params[i].Name {
				t.Errorf("%s: param %d mismatch: spec=%q protocol=%q", s.Name, i, s.Params[i].Name, a.Params[i])
			}
		}
	}
}

// The LLM tool surface must stay a curated subset. Operator/Web-only actions
// keep their wire-protocol codes but must not leak into Specs / SpecByName.
func TestSpecsExcludeOperatorOnlyActions(t *testing.T) {
	operatorOnly := map[string]bool{
		"create_file": true, "rename_file": true, "rename_dir": true,
		"copy": true, "move": true,
	}
	// Every wire-protocol action must be explicitly classified: either it has
	// an LLM spec, or it is listed as operator/Web-only. This catches a new
	// protocol action silently disappearing from the tool list.
	for _, a := range protocol.Actions {
		_, visible := SpecByName(a.Name)
		if operatorOnly[a.Name] && visible {
			t.Errorf("operator-only action %q is exposed to the LLM", a.Name)
		}
		if !operatorOnly[a.Name] && !visible {
			t.Errorf("protocol action %q is neither an LLM tool nor classified operator-only", a.Name)
		}
	}

	want := map[string]bool{
		"get_cwd": true, "list_dir": true, "read_file": true,
		"write_file": true, "delete_file": true, "delete_dir": true,
		"make_dir": true, "edit_file": true, "exec_cmd": true,
	}
	for _, s := range Specs {
		if !want[s.Name] {
			t.Errorf("unexpected LLM action %q", s.Name)
		}
		delete(want, s.Name)
	}
	for name := range want {
		t.Errorf("missing LLM action %q", name)
	}
}

func TestClampReadFileRange(t *testing.T) {
	params := map[string]any{"start_line": "1", "end_line": "1000"}
	ClampReadFileRange("read_file", params)
	if got := params["end_line"]; got != "512" {
		t.Fatalf("clamped end = %v, want 512", got)
	}

	params = map[string]any{"start_line": "10"}
	ClampReadFileRange("read_file", params)
	if got := params["end_line"]; got != "521" {
		t.Fatalf("missing end should become 521, got %v", got)
	}

	params = map[string]any{"start_line": "10", "end_line": "3"}
	ClampReadFileRange("read_file", params)
	if got := params["end_line"]; got != "521" {
		t.Fatalf("reversed range should become 521, got %v", got)
	}

	params = map[string]any{"start_line": "0", "end_line": "1000"}
	ClampReadFileRange("read_file", params)
	if got := params["end_line"]; got != "1000" {
		t.Fatalf("whole-file read must not be clamped, got %v", got)
	}
}

func TestCheckSafety(t *testing.T) {
	cases := []struct {
		cmd  string
		safe bool
	}{
		{"ls -la", true},
		{"rm -rf /tmp/x", true},
		{"rm -rf /", false},
		{"rm -rf /*", false},
		{"format c:", false},
		{"format  c:", false}, // extra whitespace
		{"mkfs.ext4 /dev/sda", false},
		{"dd if=/dev/zero of=/dev/sda", false},
	}
	for _, c := range cases {
		if got := CheckSafety("exec_cmd", map[string]any{"command": c.cmd}); got != c.safe {
			t.Errorf("CheckSafety(%q) = %v, want %v", c.cmd, got, c.safe)
		}
	}
	// Non-exec actions are not checked here.
	if !CheckSafety("list_dir", map[string]any{"path": "/"}) {
		t.Error("non-exec action should not be blocked by CheckSafety")
	}
}
