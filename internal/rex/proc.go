package rex

import (
	"path/filepath"
	"strings"
)

// procInfo is what inspect finds of a process.
type procInfo struct {
	name string
	args []string
	dir  string
}

// interpreters run a script named by their first argument, which names
// the program better than they do: node …/codex.js is codex.
var interpreters = map[string]bool{
	"node": true, "bun": true, "deno": true, "python": true, "python3": true,
	"ruby": true, "perl": true, "php": true, "sh": true, "bash": true,
}

// genericScriptNames are entry filenames like cli.js or index.js that do not
// identify the program on their own.
var genericScriptNames = map[string]bool{
	"cli": true, "index": true, "main": true, "bin": true, "app": true,
}

// knownPathPrograms maps recognizable package or install path fragments to the
// canonical program name.
var knownPathPrograms = []struct {
	needle string
	name   string
}{
	{"/pi-coding-agent/", "pi"},
	{"/@mariozechner/pi-coding-agent/", "pi"},
	{"/claude-code/", "claude"},
	{"/@anthropic-ai/claude-code/", "claude"},
	{"/claude/versions/", "claude"},
	{"/@openai/codex/", "codex"},
	{"/.codex/", "codex"},
	{"/opencode-ai/", "opencode"},
	{"/node_modules/opencode", "opencode"},
	{"/.opencode/", "opencode"},
	{"/antigravity-cli/", "agy"},
}

// programName returns the name a process is best known by.
func (p procInfo) programName() string {
	name := strings.TrimPrefix(p.name, "-")
	if len(p.args) > 0 {
		arg0 := strings.TrimSpace(p.args[0])
		if known := knownProgramFromPath(arg0); known != "" {
			return known
		}
		base := arg0Base(arg0)
		if base != "" && len(base) > len(name) && strings.HasPrefix(base, name) {
			// p_comm is cut at 16 bytes.
			name = base
		} else if isInterpreter(name) && base != "" && base != "." && base != ".." && !isInterpreter(base) {
			// Programs like pi or claude overwrite process.title / argv[0] while
			// keeping p_comm as node or bun.
			return normalizeProgramName(base)
		}
	}
	if isInterpreter(name) && len(p.args) > 1 {
		for _, a := range p.args[1:] {
			if strings.HasPrefix(a, "-") {
				if a == "-e" || a == "--eval" || a == "-p" || a == "--print" || a == "-c" {
					break
				}
				continue
			}
			if known := knownProgramFromPath(a); known != "" {
				return known
			}
			slash := filepath.ToSlash(a)
			script := filepath.Base(a)
			if ext := filepath.Ext(script); ext == ".js" || ext == ".mjs" || ext == ".cjs" || ext == ".ts" || ext == ".py" || ext == ".rb" {
				script = strings.TrimSuffix(script, ext)
			}
			// npm runs …\npm\bin\npm-cli.js where no link names it npm.
			script = strings.TrimSuffix(script, "-cli")
			// node …/bin/codex.js; but node demo/snake.mjs stays node.
			if strings.Contains(slash, "/bin/") || strings.Contains(slash, "node_modules") || strings.Contains(slash, "/.pnpm/") {
				if !genericScriptNames[strings.ToLower(script)] && script != "" {
					return normalizeProgramName(script)
				}
			}
			break
		}
	}
	return normalizeProgramName(name)
}

func arg0Base(arg0 string) string {
	if arg0 == "" {
		return ""
	}
	// process.title may include arguments without path separators, e.g. "pi --resume".
	if !strings.ContainsAny(arg0, `/\`) {
		if fields := strings.Fields(arg0); len(fields) > 0 {
			arg0 = fields[0]
		}
	}
	base := strings.TrimPrefix(filepath.Base(arg0), "-")
	if ext := filepath.Ext(base); strings.EqualFold(ext, ".exe") {
		base = strings.TrimSuffix(base, ext)
	}
	return base
}

func isInterpreter(name string) bool {
	lower := strings.ToLower(name)
	if interpreters[lower] {
		return true
	}
	if lower == "nodejs" {
		return true
	}
	if rest, ok := strings.CutPrefix(lower, "node"); ok && rest != "" && allVersionChars(rest) {
		return true
	}
	if rest, ok := strings.CutPrefix(lower, "python"); ok && rest != "" && allVersionChars(rest) {
		return true
	}
	return false
}

func allVersionChars(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && c != '.' {
			return false
		}
	}
	return true
}

func knownProgramFromPath(p string) string {
	if p == "" {
		return ""
	}
	slash := strings.ToLower(filepath.ToSlash(p))
	for _, entry := range knownPathPrograms {
		if strings.Contains(slash, entry.needle) {
			return entry.name
		}
	}
	return ""
}

func normalizeProgramName(name string) string {
	lower := strings.ToLower(name)
	switch {
	case lower == "claude-code":
		return "claude"
	case lower == "pi-coding-agent":
		return "pi"
	case lower == "codex" || strings.HasPrefix(lower, "codex-"):
		return "codex"
	case lower == "opencode" || strings.HasPrefix(lower, "opencode-"):
		return "opencode"
	case lower == "agy" || lower == "antigravity" || lower == "antigravity-cli" || strings.HasPrefix(lower, "agy-"):
		return "agy"
	default:
		return name
	}
}
