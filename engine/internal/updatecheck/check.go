// Package updatecheck compares the running app with the GitHub release list.
package updatecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultURL is the latest-release endpoint for this repository.
const DefaultURL = "https://api.github.com/repos/bingking148/JMComicReaderProject/releases/latest"

// Info is what the settings screen shows after a check.
type Info struct {
	Current   string  `json:"current"`
	Latest    string  `json:"latest"`
	URL       string  `json:"url"`
	Notes     string  `json:"notes"`
	Available bool    `json:"available"`
	Assets    []Asset `json:"assets"`
}

// Asset is one file attached to a GitHub release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

// DownloadState is the in-app installer download.
type DownloadState struct {
	Running  bool   `json:"running"`
	Finished bool   `json:"finished"`
	Path     string `json:"path,omitempty"`
	Name     string `json:"name,omitempty"`
	Bytes    int64  `json:"bytes"`
	Message  string `json:"message,omitempty"`
	Error    string `json:"error,omitempty"`
}

type releasePayload struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// NewClient routes release checks and asset downloads through proxyURL.
// An empty proxyURL uses http://127.0.0.1:7897. Environment proxies are ignored.
func NewClient(proxyURL string) *http.Client {
	if strings.TrimSpace(proxyURL) == "" {
		proxyURL = "http://127.0.0.1:7897"
	}
	parsed, err := url.Parse(proxyURL)
	if err != nil || parsed.Host == "" {
		parsed, _ = url.Parse("http://127.0.0.1:7897")
	}
	return &http.Client{
		Timeout: 2 * time.Minute,
		Transport: &http.Transport{
			Proxy:               http.ProxyURL(parsed),
			TLSHandshakeTimeout: 10 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 8 {
				return fmt.Errorf("重定向过多")
			}
			if !AllowedAssetHost(req.URL.Host) {
				return fmt.Errorf("地址不在发布页")
			}
			return nil
		},
	}
}

// ProxyURL reports the proxy a client built by NewClient will use.
func ProxyURL(client *http.Client) string {
	if client == nil {
		return ""
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport == nil || transport.Proxy == nil {
		return ""
	}
	req, err := http.NewRequest(http.MethodGet, DefaultURL, nil)
	if err != nil {
		return ""
	}
	got, err := transport.Proxy(req)
	if err != nil || got == nil {
		return ""
	}
	return got.String()
}

// AllowedAssetHost is true for this repository's release hosts and for loopback tests.
func AllowedAssetHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	switch host {
	case "github.com", "www.github.com", "api.github.com",
		"objects.githubusercontent.com", "release-assets.githubusercontent.com",
		"github-releases.githubusercontent.com":
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Fetch reads one GitHub release document and compares it with current.
// client may be nil. The caller supplies the URL so tests never touch the public internet.
func Fetch(ctx context.Context, client *http.Client, rawURL, current string) (Info, error) {
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	if rawURL == "" {
		rawURL = DefaultURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Info{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "JMComicReader/"+strings.TrimPrefix(current, "v"))
	res, err := client.Do(req)
	if err != nil {
		return Info{}, fmt.Errorf("没有连上发布页")
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Info{}, err
	}
	if res.StatusCode >= 300 {
		return Info{}, fmt.Errorf("发布页返回 %d", res.StatusCode)
	}
	var payload releasePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return Info{}, fmt.Errorf("发布页格式无法识别")
	}
	info := Info{
		Current: current,
		Latest:  strings.TrimPrefix(payload.TagName, "v"),
		URL:     payload.HTMLURL,
		Notes:   payload.Body,
		Assets:  []Asset{},
	}
	for _, asset := range payload.Assets {
		if asset.Name == "" || asset.URL == "" {
			continue
		}
		info.Assets = append(info.Assets, Asset{Name: asset.Name, URL: asset.URL, Size: asset.Size})
	}
	if info.Latest == "" {
		return info, fmt.Errorf("发布页没有版本号")
	}
	cmp, ok := Compare(current, info.Latest)
	if !ok {
		info.Notes = "发布页的版本号无法比较"
		return info, nil
	}
	info.Available = cmp < 0
	return info, nil
}

// Compare reports whether a is older (-1), the same (0), or newer (1) than b.
// The boolean is false when either side is not a dotted numeric version.
func Compare(a, b string) (int, bool) {
	left, ok := parse(a)
	if !ok {
		return 0, false
	}
	right, ok := parse(b)
	if !ok {
		return 0, false
	}
	n := len(left)
	if len(right) > n {
		n = len(right)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(left) {
			x = left[i]
		}
		if i < len(right) {
			y = right[i]
		}
		if x < y {
			return -1, true
		}
		if x > y {
			return 1, true
		}
	}
	return 0, true
}

func parse(raw string) ([]int, bool) {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "v"))
	if cut := strings.IndexAny(raw, "-+"); cut >= 0 {
		raw = raw[:cut]
	}
	if raw == "" {
		return nil, false
	}
	parts := strings.Split(raw, ".")
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// DownloadAsset saves one release file. rawURL must be a release host or loopback.
func DownloadAsset(ctx context.Context, client *http.Client, rawURL, dir, name string) (DownloadState, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return DownloadState{}, fmt.Errorf("安装包地址不正确")
	}
	if !AllowedAssetHost(parsed.Host) {
		return DownloadState{}, fmt.Errorf("只能下载这个仓库发布页上的安装包")
	}
	if client == nil {
		client = NewClient("")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return DownloadState{}, err
	}
	req.Header.Set("User-Agent", "JMComicReader")
	res, err := client.Do(req)
	if err != nil {
		return DownloadState{}, fmt.Errorf("没有通过更新代理下到安装包")
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return DownloadState{}, fmt.Errorf("安装包返回 %d", res.StatusCode)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return DownloadState{}, err
	}
	safe := safeAssetName(name)
	if safe == "" {
		safe = safeAssetName(filepath.Base(parsed.Path))
	}
	if safe == "" {
		safe = "update.bin"
	}
	dest := filepath.Join(dir, safe)
	part := dest + ".part"
	file, err := os.Create(part)
	if err != nil {
		return DownloadState{}, err
	}
	n, copyErr := io.Copy(file, io.LimitReader(res.Body, 512<<20))
	closeErr := file.Close()
	if copyErr != nil {
		os.Remove(part)
		return DownloadState{}, copyErr
	}
	if closeErr != nil {
		os.Remove(part)
		return DownloadState{}, closeErr
	}
	if err := os.Rename(part, dest); err != nil {
		os.Remove(part)
		return DownloadState{}, err
	}
	return DownloadState{Finished: true, Path: dest, Name: safe, Bytes: n, Message: "已下载"}, nil
}

func safeAssetName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "." || name == string(filepath.Separator) || name == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '<', '>', ':', '"', '|', '?', '*', '\\', '/':
			b.WriteByte('_')
		default:
			if r < 32 {
				continue
			}
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), ". ")
	if out == "" || out == "." {
		return ""
	}
	return out
}
