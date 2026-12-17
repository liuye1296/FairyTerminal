package main

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"gorex/internal/applog"
)

func TestRedactLogs(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("无法获取主目录：", err)
	}
	in := strings.Join([]string{
		"读取 " + filepath.Join(home, "notes", "secret.txt") + " 失败",
		"用户目录 /home/alice/project 与 C:\\Users\\Bob\\AppData",
		"Authorization: Bearer abcdef1234567890",
		"password=hunter2 token: \"xyz987\"",
		"OPENAI_API_KEY=sk-abcdefghijklmnopqrstuvwxyz",
		"github=ghp_abcdefghijklmnopqrstuvwxyz012345",
		"url=https://user:pass@example.com/path",
		"mail alice@example.com ip 203.0.113.7 local 127.0.0.1",
		"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijklmnopqrstuvwxyz",
		"-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA\n-----END RSA PRIVATE KEY-----",
	}, "\n")
	out := redactLogs(in)
	for _, secret := range []string{
		filepath.Join(home, "notes", "secret.txt"),
		"/home/alice", "C:\\Users\\Bob",
		"abcdef1234567890", "hunter2", "xyz987",
		"sk-abcdefghijklmnopqrstuvwxyz",
		"ghp_abcdefghijklmnopqrstuvwxyz012345",
		"user:pass", "alice@example.com", "203.0.113.7",
		"eyJhbGciOiJIUzI1NiJ9",
		"MIIEowIBAAKCAQEA",
	} {
		if strings.Contains(out, secret) {
			t.Errorf("脱敏后仍包含 %q：\n%s", secret, out)
		}
	}
	for _, keep := range []string{
		"<user>", "<redacted>", "<token>", "<email>", "<ip>", "127.0.0.1", "<private-key>",
	} {
		if !strings.Contains(out, keep) {
			t.Errorf("脱敏后应包含 %q：\n%s", keep, out)
		}
	}
}

func TestBuildLogReportRedactsAndMarksSections(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	content := "server error: Authorization: Bearer topsecrettoken123456\n"
	if err := os.WriteFile(filepath.Join(dir, "app.log"), []byte("app 启动\n"+content), 0o600); err != nil {
		t.Fatal(err)
	}
	report := string(buildLogReport(time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)))
	for _, want := range []string{"FairyTerminal log report", "version:", "===== app.log =====", "app 启动"} {
		if !strings.Contains(report, want) {
			t.Errorf("报告中缺少 %q：\n%s", want, report)
		}
	}
	if strings.Contains(report, "topsecrettoken123456") {
		t.Errorf("报告未脱敏：\n%s", report)
	}

	path, err := writeLogReport(time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != filepath.Join(dir, "reports") {
		t.Fatalf("报告路径为 %q", path)
	}
	if b, err := os.ReadFile(path); err != nil || len(b) == 0 {
		t.Fatalf("读取报告失败：%v", err)
	}
}

func TestGuardRecoversPanic(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	guard("测试回调", func() { panic("boom") })
	if !strings.Contains(buf.String(), "panic in 测试回调: boom") {
		t.Fatalf("日志中没有 panic 记录：%q", buf.String())
	}
}

func TestDeveloperMenuLogLevels(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs, oldLevel := prefs, applog.Get()
	t.Cleanup(func() { prefs = oldPrefs; applog.Set(oldLevel) })
	prefs = settings{}
	a := &App{settingsLocale: "zh-Hans-CN"}
	var developer *mygo.MenuItem
	for _, item := range a.menu().Items() {
		if item.Label == "开发者" {
			developer = item
			break
		}
	}
	if developer == nil {
		t.Fatal("菜单栏缺少开发者菜单")
	}
	var levels *mygo.MenuItem
	for _, item := range developer.Submenu {
		if item.Label == "日志级别" {
			levels = item
			break
		}
	}
	if levels == nil || len(levels.Submenu) != len(logLevelChoices) {
		t.Fatalf("开发者菜单缺少四个日志级别项：%+v", levels)
	}
	labels := make([]string, len(levels.Submenu))
	for i, item := range levels.Submenu {
		labels[i] = item.Label
	}
	if got, want := strings.Join(labels, ","), "错误,警告,信息,调试"; got != want {
		t.Fatalf("日志级别菜单为 %q，预期 %q", got, want)
	}
	if !levels.Submenu[0].Checked {
		t.Fatal("默认应选中错误级别")
	}

	a.setLogLevel("debug")
	if prefs.LogLevel != "debug" || applog.Get() != applog.Debug {
		t.Fatalf("切换后日志级别为 %q / %v", prefs.LogLevel, applog.Get())
	}
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"logLevel": "debug"`) {
		t.Fatalf("配置中没有保存日志级别：%s", b)
	}
}

func TestCleanupOldLogs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	reports := filepath.Join(dir, "reports")
	if err := os.MkdirAll(reports, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	recent := time.Now()
	write := func(path string, mod time.Time) {
		t.Helper()
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	oldReport := filepath.Join(reports, "logs-20240101-000000.txt")
	newReport := filepath.Join(reports, "logs-20250101-000000.txt")
	oldBackup := filepath.Join(dir, "app.log.1")
	oldServer := filepath.Join(dir, "server.log.1")
	other := filepath.Join(dir, "layout.json")
	write(oldReport, old)
	write(newReport, recent)
	write(oldBackup, old)
	write(oldServer, old)
	write(other, old)
	cleanupOldLogs(time.Now())
	for _, gone := range []string{oldReport, oldBackup, oldServer} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("应删除过期日志 %s：%v", gone, err)
		}
	}
	for _, kept := range []string{newReport, other} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("不应删除 %s：%v", kept, err)
		}
	}
}
