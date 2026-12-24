package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"gorex/internal/applog"
)

const (
	// updateRepo 是 FairyTerminal 在 GitHub 上的开源仓库路径。
	updateRepo             = "liuye1296/FairyTerminal"
	githubReleasesURL      = "https://github.com/" + updateRepo + "/releases"
	githubLatestReleaseAPI = "https://api.github.com/repos/" + updateRepo + "/releases/latest"
)

var (
	// updateChecking 防止自动检查和手动检查同时触发多个请求。
	updateChecking atomic.Bool

	// updateStatusMu 保护设置界面展示的最近一次更新检查状态。
	updateStatusMu     sync.Mutex
	updateStatusText   string
	updateStatusIsErr  bool
	updateInProgress   bool
	updateCheckHTTPCli = &http.Client{Timeout: 15 * time.Second}
)

type githubRelease struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	Body    string `json:"body"`
	HTMLURL string `json:"html_url"`
	Draft   bool   `json:"draft"`
}

// setUpdateStatus 更新设置页的更新状态提示，并在设置窗口打开时触发重绘。
func setUpdateStatus(checking bool, text string, isErr bool) {
	updateStatusMu.Lock()
	updateInProgress = checking
	updateStatusText = text
	updateStatusIsErr = isErr
	updateStatusMu.Unlock()

	if win := settingsWindow; win != nil {
		win.Update(func() { settingsViewCurrent.refresh() })
	}
}

func currentUpdateStatus() (checking bool, text string, isErr bool) {
	updateStatusMu.Lock()
	defer updateStatusMu.Unlock()
	return updateInProgress, updateStatusText, updateStatusIsErr
}

// shouldAutoCheckUpdates 判断今天是否需要执行一次每日首次打开的自动更新检测。
func shouldAutoCheckUpdates(now time.Time) bool {
	if !autoCheckUpdatesEnabled() {
		return false
	}
	today := now.Format("2006-01-02")
	return strings.TrimSpace(prefs.LastUpdateCheckDate) != today
}

// maybeAutoCheckUpdates 在应用启动后执行：若用户开启了自动更新，
// 且今天尚未自动检测过，则记录今天日期并在后台静默检查一次。
func maybeAutoCheckUpdates() {
	now := time.Now()
	if !shouldAutoCheckUpdates(now) {
		return
	}
	today := now.Format("2006-01-02")
	if err := recordAutoUpdateCheckDate(today); err != nil {
		applog.Warnf("记录自动更新检查日期失败：%v", err)
	}
	go runUpdateCheck(false)
}

// checkForUpdatesManual 由用户点击菜单、命令面板或设置页按钮手动触发。
func checkForUpdatesManual() {
	go runUpdateCheck(true)
}

func currentUpdateTexts() settingsStrings {
	return settingsStringsFor(uiLocale())
}

// runUpdateCheck 执行一次版本检查；manual 为 true 时会在已是最新或出错时给出弹窗反馈。
func runUpdateCheck(manual bool) {
	if !updateChecking.CompareAndSwap(false, true) {
		return
	}
	defer updateChecking.Store(false)

	t := currentUpdateTexts()
	if manual {
		setUpdateStatus(true, t.checkingUpdates, false)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// 优先使用 MyGo 原生自更新引擎（支持 macOS .app / Windows 安装版 / Linux 用户目录版原地增量更新与验签）。
	if mygo.Updater.Enabled() {
		up, err := mygo.Updater.Check(ctx)
		if err != nil {
			applog.Warnf("原生更新检查失败：%v", err)
			if manual {
				msg := fmt.Sprintf(t.updateFailed, err.Error())
				setUpdateStatus(false, msg, true)
				mygo.Dialog.Message(mygo.MessageOptions{
					Title:   t.updateErrorTitle,
					Message: msg,
				})
			}
			return
		}
		if up == nil {
			ver := displayVersion(appVersion())
			msg := fmt.Sprintf(t.updateUpToDate, ver)
			setUpdateStatus(false, msg, false)
			if manual {
				mygo.Dialog.Message(mygo.MessageOptions{
					Title:   t.updateUpToDateTitle,
					Message: msg,
				})
			}
			return
		}
		handleNativeUpdateAvailable(up, t)
		return
	}

	// Debian (.deb) / Fedora (.rpm) 等包管理器安装版或开发版，降级查询 GitHub Releases API。
	rel, err := fetchLatestGitHubRelease(ctx, githubLatestReleaseAPI)
	if err != nil {
		applog.Warnf("GitHub Releases 检查失败：%v", err)
		if manual {
			msg := fmt.Sprintf(t.updateFailed, err.Error())
			setUpdateStatus(false, msg, true)
			mygo.Dialog.Message(mygo.MessageOptions{
				Title:   t.updateErrorTitle,
				Message: msg,
			})
		}
		return
	}

	curVer := appVersion()
	if !isNewerVersion(curVer, rel.TagName) {
		ver := displayVersion(curVer)
		msg := fmt.Sprintf(t.updateUpToDate, ver)
		setUpdateStatus(false, msg, false)
		if manual {
			mygo.Dialog.Message(mygo.MessageOptions{
				Title:   t.updateUpToDateTitle,
				Message: msg,
			})
		}
		return
	}

	latestVer := displayVersion(rel.TagName)
	title := fmt.Sprintf(t.updateAvailableTitle, latestVer)
	setUpdateStatus(false, title, false)
	detail := buildUpdateDetail(t, curVer, latestVer, rel.Body)
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Title:   title,
		Message: title,
		Detail:  detail,
		Buttons: []string{t.updateDownloadPage, t.updateLater},
	})
	if err == nil && res.Button == 0 {
		targetURL := strings.TrimSpace(rel.HTMLURL)
		if targetURL == "" {
			targetURL = githubReleasesURL
		}
		_ = mygo.Shell.OpenExternal(targetURL)
	}
}

func handleNativeUpdateAvailable(up *mygo.Update, t settingsStrings) {
	curVer := appVersion()
	latestVer := displayVersion(up.Version)
	title := fmt.Sprintf(t.updateAvailableTitle, latestVer)
	setUpdateStatus(false, title, false)
	detail := buildUpdateDetail(t, curVer, latestVer, up.Notes)

	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Title:   title,
		Message: title,
		Detail:  detail,
		Buttons: []string{t.updateInstallNow, t.updateDownloadPage, t.updateLater},
	})
	if err != nil {
		return
	}
	switch res.Button {
	case 0:
		setUpdateStatus(true, t.updateInstalling, false)
		installCtx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		lastPct := -1
		err := up.Install(installCtx, func(downloaded, total int64) {
			if total <= 0 {
				return
			}
			pct := int(downloaded * 100 / total)
			if pct > 100 {
				pct = 100
			}
			if pct != lastPct {
				lastPct = pct
				setUpdateStatus(true, fmt.Sprintf(t.updateDownloading, pct), false)
			}
		})
		if err != nil {
			applog.Errorf("安装更新失败：%v", err)
			msg := fmt.Sprintf(t.updateInstallFailed, err.Error())
			setUpdateStatus(false, msg, true)
			mygo.Dialog.Message(mygo.MessageOptions{
				Title:   t.updateErrorTitle,
				Message: msg,
			})
			return
		}
		setUpdateStatus(true, t.updateInstalling, false)
		mygo.App.Relaunch()
	case 1:
		_ = mygo.Shell.OpenExternal(githubReleasesURL)
	}
}

func buildUpdateDetail(t settingsStrings, curVer, latestVer, notes string) string {
	base := fmt.Sprintf(t.updateAvailableDetail, displayVersion(curVer), latestVer)
	notes = strings.TrimSpace(notes)
	if notes == "" {
		return base
	}
	// 对话框里避免超长更新日志刷屏，截断到合理长度。
	runes := []rune(notes)
	if len(runes) > 600 {
		notes = string(runes[:600]) + "…"
	}
	return base + "\n\n" + notes
}

func fetchLatestGitHubRelease(ctx context.Context, apiURL string) (*githubRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "FairyTerminal/"+appVersion())

	resp, err := updateCheckHTTPCli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("no release published yet")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	if rel.Draft || strings.TrimSpace(rel.TagName) == "" {
		return nil, errors.New("no release published yet")
	}
	return &rel, nil
}

func displayVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "dev"
	}
	if strings.EqualFold(v, "dev") {
		return "dev"
	}
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		return "v" + v[1:]
	}
	return "v" + v
}

// isNewerVersion 比较语义化版本号，判断 latest 是否严格高于 current。
func isNewerVersion(current, latest string) bool {
	lat, ok := parseSemver(latest)
	if !ok {
		return false
	}
	cur, ok := parseSemver(current)
	if !ok {
		// 本地 dev 构建或非标准版本号时不误报，避免开发时反复打扰。
		return false
	}
	for i := range 3 {
		if lat.core[i] != cur.core[i] {
			return lat.core[i] > cur.core[i]
		}
	}
	// 相同主次修订号时：正式版 > 预发布版。
	if cur.prerelease == "" && lat.prerelease == "" {
		return false
	}
	if cur.prerelease != "" && lat.prerelease == "" {
		return true
	}
	if cur.prerelease == "" && lat.prerelease != "" {
		return false
	}
	return comparePrerelease(lat.prerelease, cur.prerelease) > 0
}

type semver struct {
	core       [3]int
	prerelease string
}

func parseSemver(raw string) (semver, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return semver{}, false
	}
	// 忽略构建元数据（+build）
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return semver{}, false
	}
	var out semver
	out.prerelease = pre
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return semver{}, false
		}
		out.core[i] = n
	}
	return out, true
}

func comparePrerelease(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := min(len(pa), len(pb))
	for i := range n {
		if pa[i] == pb[i] {
			continue
		}
		na, erra := strconv.Atoi(pa[i])
		nb, errb := strconv.Atoi(pb[i])
		switch {
		case erra == nil && errb == nil:
			if na > nb {
				return 1
			}
			return -1
		case erra == nil:
			return -1
		case errb == nil:
			return 1
		default:
			if pa[i] > pb[i] {
				return 1
			}
			return -1
		}
	}
	if len(pa) > len(pb) {
		return 1
	}
	if len(pa) < len(pb) {
		return -1
	}
	return 0
}
