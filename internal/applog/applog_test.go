package applog

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestLevels(t *testing.T) {
	prevLevel, prevWriter := Get(), log.Writer()
	t.Cleanup(func() { Set(prevLevel); log.SetOutput(prevWriter) })

	cases := []struct {
		level string
		want  Level
	}{
		{"", Error}, {"error", Error}, {"warn", Warn}, {"warning", Warn},
		{"info", Info}, {"debug", Debug}, {"unknown", Error},
	}
	for _, tc := range cases {
		if got := Parse(tc.level); got != tc.want {
			t.Errorf("Parse(%q) = %v，预期 %v", tc.level, got, tc.want)
		}
	}

	var buf bytes.Buffer
	log.SetOutput(&buf)
	Set(Error)
	Debugf("debug message")
	Infof("info message")
	Warnf("warn message")
	Errorf("error message")
	out := buf.String()
	if strings.Contains(out, "debug message") || strings.Contains(out, "info message") || strings.Contains(out, "warn message") {
		t.Fatalf("错误级别不应输出低级别日志：%q", out)
	}
	if !strings.Contains(out, "[ERROR] error message") {
		t.Fatalf("错误级别应输出 ERROR：%q", out)
	}

	buf.Reset()
	Set(Debug)
	Debugf("debug message")
	if !strings.Contains(buf.String(), "[DEBUG] debug message") {
		t.Fatalf("调试级别应输出 DEBUG：%q", buf.String())
	}
}
