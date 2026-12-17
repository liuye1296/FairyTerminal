package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"gorex/internal/applog"
	"gorex/internal/rex"
)

const (
	appLogName       = "app.log"
	maxAppLogSize    = 1 << 20 // 超过 1 MiB 时轮转为 app.log.1
	maxServerLogSize = 1 << 20
	// logRetention 是日志、上报报告和崩溃日志的保留时间。
	logRetention = 7 * 24 * time.Hour
	// maxReportSource 是上报中单个日志文件最多带上的字节数（保留末尾）。
	maxReportSource = 1 << 20
)

// initAppLogging 把应用日志同时写到标准错误和数据目录下的 app.log，
// 供用户上报问题时附带。必须在 GOREX_DIR 确定之后调用。
func initAppLogging() {
	dir := rex.Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	path := filepath.Join(dir, appLogName)
	w, err := applog.OpenRotating(path, maxAppLogSize, logRetention)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, w))
	cleanupOldLogs(time.Now())
}

// initServerLogging 把会话服务端的日志写到数据目录下的 server.log，
// 超过 1 MiB 轮转，只保留最近 7 天。由 Spawn 启动的服务端只写文件，
// 因为它的标准错误也重定向到了 server.log；手动运行 -server 时仍写标准错误。
func initServerLogging() {
	dir := rex.Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	w, err := applog.OpenRotating(filepath.Join(dir, "server.log"), maxServerLogSize, logRetention)
	if err != nil {
		return
	}
	if os.Getenv("GOREX_SERVER_LOG") != "" {
		log.SetOutput(w)
	} else {
		log.SetOutput(io.MultiWriter(os.Stderr, w))
	}
}

// cleanupOldLogs 删除超过保留期（7 天）的轮转日志备份、上报报告和
// MyGo 的崩溃日志。当前打开中的 app.log/server.log 由 RotatingFile 在
// 打开或轮转时处理。
func cleanupOldLogs(now time.Time) {
	cutoff := now.Add(-logRetention)
	dir := rex.Dir()
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !isLogBackup(e.Name()) {
				continue
			}
			if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	reports := filepath.Join(dir, "reports")
	if entries, err := os.ReadDir(reports); err == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasPrefix(name, "logs-") || !strings.HasSuffix(name, ".txt") {
				continue
			}
			if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(reports, name))
			}
		}
	}
	if !mygo.App.IsReady() {
		return
	}
	if logsDir, err := mygo.App.Path(mygo.PathLogs); err == nil && logsDir != "" {
		path := filepath.Join(logsDir, "crash.log")
		if info, err := os.Stat(path); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(path)
		}
	}
}

// isLogBackup reports whether name is a numbered backup such as
// app.log.1 or server.log.2.
func isLogBackup(name string) bool {
	for _, base := range []string{appLogName, "server.log"} {
		suffix, ok := strings.CutPrefix(name, base+".")
		if !ok || suffix == "" {
			continue
		}
		digits := true
		for _, r := range suffix {
			if r < '0' || r > '9' {
				digits = false
				break
			}
		}
		if digits {
			return true
		}
	}
	return false
}

// guard 执行 fn，并把其中的 panic 连同堆栈记入日志，避免一个回调或
// 连接的 bug 结束整个程序。
func guard(where string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			applog.Errorf("panic in %s: %v\n%s", where, r, debug.Stack())
		}
	}()
	fn()
}

// reportEndpoint 是脱敏日志的上报地址。
//
// TODO(report): 确定日志上报服务后填写地址，并在 uploadLogReport 中实现上传。
const reportEndpoint = ""

// errReportUploadPending 表示上报尚未接通，调用方只保留本地报告。
var errReportUploadPending = errors.New("日志上报尚未配置")

// uploadLogReport 上传一份已脱敏的报告，返回回执或报告编号。
//
// TODO(report): 向 reportEndpoint 发送 multipart/form-data（附带版本、
// 系统信息和脱敏后的报告），返回服务器给的回执；目前一律返回
// errReportUploadPending。
func uploadLogReport(report []byte) (string, error) {
	if reportEndpoint == "" {
		return "", errReportUploadPending
	}
	return "", errReportUploadPending
}

// logSource 是报告中的一段日志。
type logSource struct {
	name string
	path string
}

func logSources() []logSource {
	dir := rex.Dir()
	sources := []logSource{
		{appLogName, filepath.Join(dir, appLogName)},
		{appLogName + ".1", filepath.Join(dir, appLogName+".1")},
		{"server.log", filepath.Join(dir, "server.log")},
	}
	// MyGo 把未恢复的崩溃写到 PathLogs 的 crash.log。
	if mygo.App.IsReady() {
		if logsDir, err := mygo.App.Path(mygo.PathLogs); err == nil && logsDir != "" {
			sources = append(sources, logSource{"crash.log", filepath.Join(logsDir, "crash.log")})
		}
	}
	return sources
}

// buildLogReport 汇总当前日志并脱敏。
func buildLogReport(now time.Time) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "FairyTerminal log report\n")
	fmt.Fprintf(&b, "version: %s\n", appVersion())
	fmt.Fprintf(&b, "os: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "generated: %s\n", now.Format(time.RFC3339))
	found := false
	for _, src := range logSources() {
		data, err := readLogTail(src.path, maxReportSource)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			fmt.Fprintf(&b, "\n===== %s (unreadable: %v) =====\n", src.name, err)
			continue
		}
		found = true
		fmt.Fprintf(&b, "\n===== %s =====\n", src.name)
		b.Write(data)
		if len(data) > 0 && data[len(data)-1] != '\n' {
			b.WriteByte('\n')
		}
	}
	if !found {
		b.WriteString("\n(no log files)\n")
	}
	return []byte(redactLogs(b.String()))
}

// readLogTail 读取文件的末尾至多 limit 字节。
func readLogTail(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := fi.Size()
	truncated := size > limit
	if truncated {
		size = limit
		if _, err := f.Seek(fi.Size()-limit, io.SeekStart); err != nil {
			return nil, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, size))
	if err != nil {
		return nil, err
	}
	if truncated {
		data = append([]byte("(truncated)\n"), data...)
	}
	return data, nil
}

// writeLogReport 生成脱敏后的日志报告文件，返回其路径。
func writeLogReport(now time.Time) (string, error) {
	cleanupOldLogs(now)
	report := buildLogReport(now)
	dir := filepath.Join(rex.Dir(), "reports")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "logs-"+now.Format("20060102-150405")+".txt")
	if err := os.WriteFile(path, report, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// reportLogs 保存一份脱敏后的当前日志；配置好上报地址后会在这里上传。
func (a *App) reportLogs() {
	t := settingsStringsFor(a.settingsLocale)
	path, err := writeLogReport(time.Now())
	if err != nil {
		applog.Errorf("生成日志上报文件失败：%v", err)
		win := a.win
		go func() {
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{
				Parent: win, Type: mygo.MessageError,
				Title: t.reportTitle, Message: t.reportFailed,
				Detail: err.Error(),
			})
		}()
		return
	}
	applog.Infof("日志报告已生成：%s", path)
	if data, err := os.ReadFile(path); err == nil {
		// TODO(report): 接通 uploadLogReport 后，把返回的回执展示给用户。
		_, _ = uploadLogReport(data)
	}
	win := a.win
	go func() {
		if _, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageInfo,
			Title: t.reportTitle, Message: t.reportSaved,
			Detail: fmt.Sprintf(t.reportDetail, path),
		}); err != nil {
			applog.Errorf("显示日志上报提示失败：%v", err)
		}
	}()
}

var (
	// URL 中的 user:pass@ 凭据。
	reURLCreds = regexp.MustCompile(`(://[^/\s:@]+):([^/\s@]+)@`)
	// Authorization 的 Bearer/Basic 凭据。
	reAuthScheme = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{6,}`)
	// KEY=value、token: "value" 之类的凭据字段。
	reSecretAssign = regexp.MustCompile(`(?i)\b([A-Za-z0-9_]*(?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|credential|cookie|session[_-]?id|authorization)[A-Za-z0-9_]*)(\s*["']?\s*[:=]\s*["']?)([^\s"',;}\]]+)`)
	// 常见令牌前缀。
	reTokenPrefix = regexp.MustCompile(`\b(?:sk-(?:ant-)?[A-Za-z0-9_-]{10,}|gh[pousr]_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{20,}|xox[baprs]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{30,})\b`)
	// JWT。
	reJWT = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`)
	// 私有密钥块。
	rePrivateKey = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	// 邮箱。
	reEmail = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
	// IPv4。
	reIPv4 = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	// POSIX 与 Windows 用户目录里的用户名。
	rePosixUser = regexp.MustCompile(`(/home/|/Users/)[^/\s:"']+`)
	reWinUser   = regexp.MustCompile(`(?i)([A-Z]:\\Users\\)[^\\\s:"']+`)
)

// redactLogs 对准备上报的日志脱敏：隐藏用户名、主目录、主机名、邮箱、
// IP 和常见凭据/令牌，保留排查问题所需的上下文。
func redactLogs(text string) string {
	text = rePrivateKey.ReplaceAllString(text, "<private-key>")
	text = reTokenPrefix.ReplaceAllString(text, "<token>")
	text = reJWT.ReplaceAllString(text, "<jwt>")
	text = reAuthScheme.ReplaceAllString(text, "${1} <redacted>")
	text = reSecretAssign.ReplaceAllString(text, "${1}${2}<redacted>")
	text = reURLCreds.ReplaceAllString(text, "://<redacted>@")
	text = reEmail.ReplaceAllString(text, "<email>")
	text = reIPv4.ReplaceAllStringFunc(text, func(ip string) string {
		if strings.HasPrefix(ip, "127.") || ip == "0.0.0.0" || ip == "255.255.255.255" {
			return ip
		}
		return "<ip>"
	})

	home, homeErr := os.UserHomeDir()
	if homeErr == nil && home != "" {
		text = strings.ReplaceAll(text, home, "~")
		// Windows 日志里可能用正斜杠，或 JSON 转义成双反斜杠。
		slash := strings.ReplaceAll(home, `\`, `/`)
		if slash != home {
			text = strings.ReplaceAll(text, slash, "~")
		}
		escaped := strings.ReplaceAll(home, `\`, `\\`)
		if escaped != home {
			text = strings.ReplaceAll(text, escaped, "~")
		}
	}
	text = rePosixUser.ReplaceAllString(text, "${1}<user>")
	text = reWinUser.ReplaceAllString(text, "${1}<user>")

	for _, name := range localNames(home) {
		if len(name) < 3 {
			continue
		}
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
		text = re.ReplaceAllString(text, "<user>")
	}
	if host, err := os.Hostname(); err == nil && len(host) >= 4 {
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(host) + `\b`)
		text = re.ReplaceAllString(text, "<host>")
	}
	return text
}

var (
	localNamesOnce sync.Once
	localNamesList []string
)

// localNames 返回本机可能出现在日志里的用户名候选。
func localNames(home string) []string {
	localNamesOnce.Do(func() {
		seen := map[string]bool{}
		add := func(s string) {
			s = strings.TrimSpace(s)
			if s != "" && !seen[s] {
				seen[s] = true
				localNamesList = append(localNamesList, s)
			}
		}
		if home != "" {
			add(filepath.Base(home))
		}
		add(os.Getenv("USER"))
		add(os.Getenv("USERNAME"))
		add(os.Getenv("LOGNAME"))
	})
	return localNamesList
}
