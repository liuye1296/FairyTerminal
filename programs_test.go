package main

import "testing"

func TestAIProgramIcons(t *testing.T) {
	tests := []struct {
		key       string
		wantName  string
		wantGlyph string
	}{
		{"codex", "Codex", "brand:openai"},
		{"claude", "Claude Code", "brand:claude"},
		{"opencode", "OpenCode", "brand:opencode"},
		{"pi", "Pi", "brand:pi"},
		{"agy", "Antigravity", "brand:agy"},
	}

	for _, tc := range tests {
		t.Run(tc.key, func(t *testing.T) {
			prog := programOf(tc.key)
			if prog.Name != tc.wantName {
				t.Fatalf("programOf(%q).Name = %q, want %q", tc.key, prog.Name, tc.wantName)
			}
			if prog.Glyph != tc.wantGlyph {
				t.Fatalf("programOf(%q).Glyph = %q, want %q", tc.key, prog.Glyph, tc.wantGlyph)
			}
			if icon(prog.Glyph) == nil {
				t.Fatalf("icon(%q) returned nil", prog.Glyph)
			}
		})
	}
}
