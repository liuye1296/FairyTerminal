package rex

import (
	"bytes"
	"net"
	"regexp"
	"strings"
	"sync"
)

// 旧系统只过滤单项颜色查询，保留键盘协商、颜色设置和其他控制序列。
var conptyUnsupported = regexp.MustCompile(`^\x1b\](?:10|11|4;[0-9]{1,3});\?(?:\x07|\x1b\\)`)

// ConPTY 的一次读取可能停在控制序列中间。只暂存可能匹配的短前缀，
// 对普通输出直接复用读取缓冲区，避免缓存长标题、图片等内容。
type conptyFilter struct {
	pending []byte
}

func (f *conptyFilter) feed(data []byte, final bool) []byte {
	if len(f.pending) != 0 {
		data = append(f.pending, data...)
		f.pending = nil
	}
	out := data[:0]
	for len(data) > 0 {
		i := bytes.IndexByte(data, 0x1b)
		if i < 0 {
			return append(out, data...)
		}
		out = append(out, data[:i]...)
		data = data[i:]
		if len(data) >= 3 && data[1] == ']' && (data[2] == '1' || data[2] == '4') {
			if match := conptyUnsupported.Find(data); match != nil {
				data = data[len(match):]
				continue
			}
		}
		if !final && len(data) < 32 && conptyPrefix.Match(data) {
			f.pending = bytes.Clone(data)
			break
		}
		out = append(out, data[0])
		data = data[1:]
	}
	return out
}

var conptyPrefix = regexp.MustCompile(`^\x1b(?:\](?:1[01]?|4)?[0-9;]*\??\x1b?)?$`)

// Windows 隐藏光标时可能不转发最后一次定位。让 pi 默认显示硬件光标，
// 并将该选项传给 WSL。保留用户的显式配置和已有的传递选项。
func conptyEnv(env []string) []string {
	cursor, wsl := false, -1
	for i, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "PI_HARDWARE_CURSOR") {
			cursor = true
		}
		if strings.EqualFold(name, "WSLENV") {
			wsl = i
		}
	}
	if !cursor {
		env = append(env, "PI_HARDWARE_CURSOR=1")
	}
	var value string
	if wsl >= 0 {
		_, value, _ = strings.Cut(env[wsl], "=")
	}
	shared := make(map[string]bool)
	for _, item := range strings.Split(value, ":") {
		name, _, _ := strings.Cut(item, "/")
		shared[strings.ToUpper(name)] = true
	}
	// 让 WSL 中的应用识别外层终端及其版本，保留 WSL 自己的 TERM。
	for _, name := range []string{
		"TERM_PROGRAM", "TERM_PROGRAM_VERSION",
		"PI_HYPERLINKS", "PI_IMAGE_PROTOCOL", "PI_PROGRAM_STATUS", "PI_TRUE_COLOR", "PI_HARDWARE_CURSOR",
	} {
		if shared[name] {
			continue
		}
		if value != "" && !strings.HasSuffix(value, ":") {
			value += ":"
		}
		value += name + "/u"
	}
	if wsl < 0 {
		return append(env, "WSLENV="+value)
	}
	env[wsl] = "WSLENV=" + value
	return env
}

// 旧服务端没有过滤输出。只包装读取端，写入、调整大小和关闭仍走原连接。
type conptyConn struct {
	net.Conn
	readMu  sync.Mutex
	filter  conptyFilter
	rest    []byte
	lastErr error
}

func (c *conptyConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	c.readMu.Lock()
	defer c.readMu.Unlock()
	for len(c.rest) == 0 && c.lastErr == nil {
		n, err := c.Conn.Read(p)
		c.lastErr = err
		out := c.filter.feed(p[:n], err != nil)
		if len(out) == 0 {
			continue
		}
		// 合并前一次的半条序列后，结果可能比调用方的缓冲区更长。
		n = copy(p, out)
		if n < len(out) {
			c.rest = bytes.Clone(out[n:])
		}
		return n, nil
	}
	if len(c.rest) > 0 {
		n := copy(p, c.rest)
		c.rest = c.rest[n:]
		return n, nil
	}
	return 0, c.lastErr
}

const win32InputEnable = "\x1b[?9001h"

type conptyResetState uint8

const (
	risGround    conptyResetState = iota // 普通文本
	risEscape                            // 收到 ESC
	risCSI                               // 收到 ESC [
	risString                            // 处于 DCS、SOS、PM 或 APC 控制串内
	risStringEsc                         // 控制串内收到 ESC
	risOSC                               // 处于 OSC 控制串内
	risOSCEsc                            // OSC 内收到 ESC
)

// conptyResetTracker 在实时输出出现终端硬重置（RIS, ESC c）后补发 ?9001h，
// 避免运行中执行 reset 导致客户端退出 Win32 输入模式。状态转移与 MyGo
// 终端插件的 win32InputMode 保持一致，跳过控制串内部的字节且正常输出零分配。
type conptyResetTracker struct {
	state conptyResetState
}

func (t *conptyResetTracker) feed(data []byte) []byte {
	const can, sub, bel = 0x18, 0x1a, 0x07
	var out []byte
	copied := 0
	for i := 0; i < len(data); {
		if t.state == risGround {
			rel := bytes.IndexByte(data[i:], 0x1b)
			if rel < 0 {
				break
			}
			i += rel
		}
		b := data[i]
		i++
		switch t.state {
		case risGround:
			if b == 0x1b {
				t.state = risEscape
			}
		case risEscape:
			t.state = risGround
			switch b {
			case 0x1b:
				t.state = risEscape
			case '[':
				t.state = risCSI
			case 'P', 'X', '^', '_':
				t.state = risString
			case ']':
				t.state = risOSC
			case 'c':
				if out == nil {
					out = make([]byte, 0, len(data)+len(win32InputEnable))
				}
				out = append(out, data[copied:i]...)
				out = append(out, win32InputEnable...)
				copied = i
			}
		case risCSI:
			switch {
			case b == 0x1b:
				t.state = risEscape
			case b == can || b == sub || (b >= 0x40 && b <= 0x7e):
				t.state = risGround
			}
		case risString, risOSC:
			switch {
			case b == can || b == sub || (t.state == risOSC && b == bel):
				t.state = risGround
			case b == 0x1b:
				t.state++ // risStringEsc, risOSCEsc
			}
		case risStringEsc, risOSCEsc:
			switch {
			case b == '\\' || b == can || b == sub || (t.state == risOSCEsc && b == bel):
				t.state = risGround
			case b != 0x1b:
				t.state-- // 回到控制串内
			}
		}
	}
	if out == nil {
		return data
	}
	return append(out, data[copied:]...)
}

// 连接、重连和缩放都需要恢复 Win32 输入模式。放在快照末尾，
// 避免快照中的终端重置序列再次关闭该模式。
func conptySnapshot(snap []byte, filterColors bool) []byte {
	if filterColors {
		var filter conptyFilter
		snap = filter.feed(snap, true)
	}
	return append(snap, win32InputEnable...)
}
