package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		current string
		latest  string
		want    bool
	}{
		{"0.0.1-rc.1", "v0.0.1", true},
		{"0.0.1-rc.1", "v0.0.1-rc.2", true},
		{"0.0.1-rc.2", "v0.0.1-rc.10", true},
		{"0.0.1", "v0.0.1", false},
		{"0.0.1", "v0.0.1-rc.9", false},
		{"0.1.0", "v0.2.0", true},
		{"1.0.0", "v0.9.9", false},
		{"dev", "v1.0.0", false},
		{"0.1.0", "invalid", false},
	}
	for _, tc := range cases {
		if got := isNewerVersion(tc.current, tc.latest); got != tc.want {
			t.Errorf("isNewerVersion(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestShouldAutoCheckUpdatesOncePerDay(t *testing.T) {
	orig := prefs
	t.Cleanup(func() { prefs = orig })

	prefs = settings{}
	day1 := time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local)
	day1Later := time.Date(2026, 12, 17, 21, 30, 0, 0, time.Local)
	day2 := time.Date(2026, 12, 18, 8, 0, 0, 0, time.Local)

	// 默认开启自动更新，当天首次打开应检测。
	if !shouldAutoCheckUpdates(day1) {
		t.Fatal("默认开启自动更新时，当天首次打开应该触发检查")
	}

	// 记录当天已检测后，同一天再次打开不再检测。
	prefs.LastUpdateCheckDate = day1.Format("2006-01-02")
	if shouldAutoCheckUpdates(day1Later) {
		t.Fatal("同一天已经自动检查过，不应重复触发")
	}

	// 次日首次打开应再次检测。
	if !shouldAutoCheckUpdates(day2) {
		t.Fatal("次日首次打开应再次触发自动检查")
	}

	// 关闭自动更新开关后，永不自动检测。
	disabled := false
	prefs.AutoCheckUpdates = &disabled
	if shouldAutoCheckUpdates(day2) {
		t.Fatal("关闭自动更新后不应触发自动检查")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFetchLatestGitHubRelease(t *testing.T) {
	origCli := updateCheckHTTPCli
	t.Cleanup(func() { updateCheckHTTPCli = origCli })

	updateCheckHTTPCli = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v0.2.0","html_url":"https://github.com/liuye1296/FairyTerminal/releases/tag/v0.2.0","body":"- 新增自动更新"}`)),
			}, nil
		}),
	}

	rel, err := fetchLatestGitHubRelease(context.Background(), "https://api.github.com/repos/liuye1296/FairyTerminal/releases/latest")
	if err != nil {
		t.Fatalf("fetchLatestGitHubRelease failed: %v", err)
	}
	if rel.TagName != "v0.2.0" {
		t.Fatalf("TagName = %q, want v0.2.0", rel.TagName)
	}
}
