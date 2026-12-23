package rex

import (
	"bytes"
	"net"
	"regexp"
	"strings"
	"sync"
)

// 只匹配键盘协议控制和单项颜色查询。保留普通 CSI u、设备属性、
// 光标位置报告、颜色设置和其他程序的控制序列。
var conptyUnsupported = regexp.MustCompile(`^\x1b(?:\[(?:[>=][0-9]{1,3}(?:;[0-9]{1,3})?u|<[0-9]{0,3}u|\?u|>4;2m)|\](?:10|11|4;[0-9]{1,3});\?(?:\x07|\x1b\\))`)

// ConPTY 的一次读取可能停在控制序列中间。只暂存可能匹配的短前缀，
// 对普通输出直接复用读取缓冲区，避免缓存长标题、图片等内容。
type conptyFilter struct {
	pending           []byte
	keyboardRequested bool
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
		if len(data) >= 3 && (data[1] == '[' && strings.ContainsRune(">=<?", rune(data[2])) ||
			data[1] == ']' && (data[2] == '1' || data[2] == '4')) {
			if match := conptyUnsupported.Find(data); match != nil {
				// 只在 Kitty 协商期间跳过 pi 的备用键盘模式。
				if bytes.Equal(match, []byte("\x1b[>4;2m")) && !f.keyboardRequested {
					out = append(out, match...)
				}
				if match[len(match)-1] == 'u' && match[2] != '?' {
					f.keyboardRequested = match[2] != '<'
				}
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

var conptyPrefix = regexp.MustCompile(`^\x1b(?:\[[>=<?]?[0-9;]*|\](?:1[01]?|4)?[0-9;]*\??\x1b?)?$`)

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
