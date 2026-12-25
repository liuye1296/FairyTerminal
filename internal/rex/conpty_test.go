package rex

import (
	"io"
	"net"
	"slices"
	"strings"
	"testing"
)

func TestConPTYFilter(t *testing.T) {
	const da = "\x1b[c"
	const fallback = "\x1b[>4;2m"
	const program = "\x1b]7501;?\x1b\\"
	const screen = "\x1b[?1049h\x1b[H中文\x1b[1;5H\x1b[0m"
	const keyboard = "前\x1b[>7u\x1b[?u" + program + da + fallback + "后\x1b[<u" + fallback
	const keep = "\x1b[31m中文\x1b[0m\x1b[u\x1b[6n\x1b[?25l\x1b[?1049h\x1b]4;1;#abcdef\a\x1b]11;rgb:aa/bb/cc\a\x1b]52;c;?\a"
	for in, want := range map[string]string{
		screen + "\x1b[=7;1u": screen + "\x1b[=7;1u",
		keyboard:              keyboard,
		"甲\x1b]10;?\a\x1b]11;?\x1b\\\x1b]4;15;?\a\x1b]4;255;?\x1b\\乙": "甲乙",
		keep:              keep,
		"末尾\x1b]4;1;?":    "末尾\x1b]4;1;?",
		"\x1b[>7u\x1b[?u": "\x1b[>7u\x1b[?u",
	} {
		for i := 0; i <= len(in); i++ {
			var f conptyFilter
			got := string(f.feed([]byte(in[:i]), false)) + string(f.feed([]byte(in[i:]), false)) + string(f.feed(nil, true))
			if got != want {
				t.Fatalf("第 %d 字节分段：%q 得到 %q，期望 %q", i, in, got, want)
			}
		}
		var f conptyFilter
		var got string
		for i := 0; i < len(in); i++ {
			got += string(f.feed([]byte{in[i]}, false))
		}
		got += string(f.feed(nil, true))
		if got != want {
			t.Fatalf("逐字节输入 %q 得到 %q", in, got)
		}
	}
}

func TestConPTYEnv(t *testing.T) {
	const shared = "TERM_PROGRAM/u:TERM_PROGRAM_VERSION/u:PI_HYPERLINKS/u:PI_IMAGE_PROTOCOL/u:PI_PROGRAM_STATUS/u:PI_TRUE_COLOR/u"
	for _, tc := range []struct{ in, want []string }{
		{nil, []string{"PI_HARDWARE_CURSOR=1", "WSLENV=" + shared + ":PI_HARDWARE_CURSOR/u"}},
		{[]string{"WSLENV=HOME/p:OTHER/u", "PI_HARDWARE_CURSOR=0"}, []string{"WSLENV=HOME/p:OTHER/u:" + shared + ":PI_HARDWARE_CURSOR/u", "PI_HARDWARE_CURSOR=0"}},
		{[]string{"WSLENV=TERM_PROGRAM:PI_HARDWARE_CURSOR:OTHER/u:PI_TRUE_COLOR/u"}, []string{"WSLENV=TERM_PROGRAM:PI_HARDWARE_CURSOR:OTHER/u:PI_TRUE_COLOR/u:TERM_PROGRAM_VERSION/u:PI_HYPERLINKS/u:PI_IMAGE_PROTOCOL/u:PI_PROGRAM_STATUS/u", "PI_HARDWARE_CURSOR=1"}},
	} {
		if got := conptyEnv(conptyEnv(tc.in)); !slices.Equal(got, tc.want) {
			t.Fatalf("会话变量为 %q，期望 %q", got, tc.want)
		}
	}
}

func TestConPTYAttachReply(t *testing.T) {
	for reply, want := range map[string]bool{
		`{"ok":true}`:                        true,
		`{"ok":true,"conptyFiltered":false}`: false,
		`{"ok":true,"conptyFiltered":true}`:  false,
	} {
		r := strings.NewReader(reply + "\n首帧")
		got, err := readOK(r)
		if err != nil || got != want || r.Len() != len("首帧") {
			t.Fatalf("连接回复 %q 识别错误或误读首帧：%v", reply, err)
		}
	}
}

func TestConPTYLegacyRead(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[31mABC": "\x1b[31mABC",
		"\x1b[>7u\x1b[?u\x1b[>4;2m首帧\x1b]11;?\a实时输出": "\x1b[>7u\x1b[?u\x1b[>4;2m首帧实时输出",
		"\x1b]4;1;?\a": "",
		"未完成\x1b]4;1;": "未完成\x1b]4;1;",
	} {
		for size := 1; size <= 8; size++ {
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				_, _ = io.WriteString(server, in)
			}()
			conn := &conptyConn{Conn: client}
			buf := make([]byte, size)
			var got strings.Builder
			for {
				n, err := conn.Read(buf)
				got.Write(buf[:n])
				if err == io.EOF {
					break
				}
				if err != nil || n == 0 {
					t.Fatalf("读取没有进展：%v", err)
				}
			}
			conn.Close()
			if got.String() != want {
				t.Fatalf("缓冲区 %d，读取 %q，期望 %q", size, got.String(), want)
			}
		}
	}
}

func TestConPTYSnapshot(t *testing.T) {
	const screen = "\x1bc\x1b[?1049h中文\x1b[>7u\x1b[?u"
	const query = "\x1b]11;?\a"
	const mode = "\x1b[?9001h"
	for filter, want := range map[bool]string{
		true:  screen + mode,
		false: screen + query + mode,
	} {
		if got := string(conptySnapshot([]byte(screen+query), filter)); got != want {
			t.Fatalf("过滤颜色为 %t，快照得到 %q，期望 %q", filter, got, want)
		}
	}
}

func TestConPTYResetTracker(t *testing.T) {
	const mode = "\x1b[?9001h"
	cases := map[string]string{
		"普通输出\x1b[31m红色\x1b[0m":                     "普通输出\x1b[31m红色\x1b[0m",
		"前\x1bc后":                                   "前\x1bc" + mode + "后",
		"\x1bc连续\x1bc":                              "\x1bc" + mode + "连续\x1bc" + mode,
		"\x1b[31;\x1bc中断CSI":                        "\x1b[31;\x1bc" + mode + "中断CSI",
		"\x1b]2;标题含\x1bc不触发\a真重置\x1bc":              "\x1b]2;标题含\x1bc不触发\a真重置\x1bc" + mode,
		"\x1b_Ga=T;\x1bc图像串\x1b\\尾\x1bc":            "\x1b_Ga=T;\x1bc图像串\x1b\\尾\x1bc" + mode,
		"\x1bP1$r\x1bcDCS串\x1b\\正常":                 "\x1bP1$r\x1bcDCS串\x1b\\正常",
		"\x1b]2;CAN中断\x18\x1bc恢复":                   "\x1b]2;CAN中断\x18\x1bc" + mode + "恢复",
		"双ESC\x1b\x1bc结束":                           "双ESC\x1b\x1bc" + mode + "结束",
	}
	for in, want := range cases {
		for i := 0; i <= len(in); i++ {
			var tr conptyResetTracker
			// 刻意使用带冗余容量的共享底层缓冲区，验证不会原地覆盖后续字节。
			raw := append([]byte(in), "TAIL_GUARD"...)
			got := string(tr.feed(raw[:i])) + string(tr.feed(raw[i:len(in)]))
			if got != want {
				t.Fatalf("第 %d 字节分段：%q 得到 %q，期望 %q", i, in, got, want)
			}
			if string(raw[len(in):]) != "TAIL_GUARD" {
				t.Fatalf("底层缓冲区尾随数据被意外覆写：%q", string(raw))
			}
		}
		var tr conptyResetTracker
		var got strings.Builder
		for i := 0; i < len(in); i++ {
			got.Write(tr.feed([]byte{in[i]}))
		}
		if got.String() != want {
			t.Fatalf("逐字节输入 %q 得到 %q，期望 %q", in, got.String(), want)
		}
	}
}
