package rex

import (
	"bytes"
	"testing"
)

func TestProgramUTF8Controls(t *testing.T) {
	for sample, want := range map[string]string{
		"九7501;?\a":                        "",
		"\x1b]7501;?\xc2\x9c\a":            "",
		"九7501;?\a\x9d7501;?\x9c":          ProgramReply,
		"\x1b[32m正在编译\x1b[0m\x1b]7501;?\a": ProgramReply,
	} {
		for i := 0; i <= len(sample); i++ {
			var r ProgramRecords
			got := string(r.Feed([]byte(sample[:i]))) + string(r.Feed([]byte(sample[i:])))
			if got != want {
				t.Fatalf("样本 %q 在第 %d 字节分段时收到 %q", sample, i, got)
			}
		}
	}
}

func BenchmarkProgramOutput(b *testing.B) {
	for name, line := range map[string]string{"普通": "build log 12345\n", "彩色": "\x1b[32mok\x1b[0m\n", "中文": "正在编译项目\n"} {
		b.Run(name, func(b *testing.B) {
			var r ProgramRecords
			data := bytes.Repeat([]byte(line), 4096)
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				r.Feed(data)
			}
		})
	}
}
