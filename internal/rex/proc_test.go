package rex

import "testing"

func TestProcInfoProgramName(t *testing.T) {
	tests := []struct {
		name string
		proc procInfo
		want string
	}{
		{
			name: "pi overwrites process title under node",
			proc: procInfo{name: "node", args: []string{"pi"}},
			want: "pi",
		},
		{
			name: "pi overwrites process title with trailing spaces or args",
			proc: procInfo{name: "node", args: []string{"pi --resume"}},
			want: "pi",
		},
		{
			name: "pi launched via node_modules cli.js",
			proc: procInfo{name: "node", args: []string{"/opt/homebrew/bin/node", "/opt/homebrew/lib/node_modules/@mariozechner/pi-coding-agent/dist/cli.js"}},
			want: "pi",
		},
		{
			name: "claude overwrites process title under node",
			proc: procInfo{name: "node", args: []string{"claude"}},
			want: "claude",
		},
		{
			name: "claude launched via node_modules cli.js",
			proc: procInfo{name: "node", args: []string{"node", "/usr/local/lib/node_modules/@anthropic-ai/claude-code/cli.js"}},
			want: "claude",
		},
		{
			name: "claude native versioned binary",
			proc: procInfo{name: "2.1.50", args: []string{"/Users/demo/.local/share/claude/versions/2.1.50"}},
			want: "claude",
		},
		{
			name: "codex launched via node bin script",
			proc: procInfo{name: "node", args: []string{"node", "/opt/homebrew/bin/codex.js"}},
			want: "codex",
		},
		{
			name: "codex native platform binary",
			proc: procInfo{name: "codex-aarch64-a", args: []string{"/Users/demo/.codex/bin/codex-aarch64-apple-darwin"}},
			want: "codex",
		},
		{
			name: "opencode native platform binary",
			proc: procInfo{name: "opencode-darwin", args: []string{"/opt/homebrew/bin/opencode-darwin-arm64"}},
			want: "opencode",
		},
		{
			name: "opencode launched via bun node_modules",
			proc: procInfo{name: "bun", args: []string{"bun", "/Users/demo/.bun/install/global/node_modules/opencode-ai/bin/opencode"}},
			want: "opencode",
		},
		{
			name: "agy native binary",
			proc: procInfo{name: "agy", args: []string{"agy"}},
			want: "agy",
		},
		{
			name: "antigravity cli alias",
			proc: procInfo{name: "antigravity-cli", args: []string{"/usr/local/bin/antigravity-cli"}},
			want: "agy",
		},
		{
			name: "plain node script stays node",
			proc: procInfo{name: "node", args: []string{"/opt/homebrew/bin/node", "demo/snake.mjs"}},
			want: "node",
		},
		{
			name: "node eval stays node",
			proc: procInfo{name: "node", args: []string{"node", "-e", "console.log(1)"}},
			want: "node",
		},
		{
			name: "versioned node binary running bin script",
			proc: procInfo{name: "node", args: []string{"/usr/bin/node22", "/usr/local/bin/codex.js"}},
			want: "codex",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.proc.programName(); got != tc.want {
				t.Fatalf("programName() = %q, want %q", got, tc.want)
			}
		})
	}
}
