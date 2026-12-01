// Package updatecheck compares the running app with the GitHub release list.
package updatecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultURL is the latest-release endpoint for this repository.
const DefaultURL = "https://api.github.com/repos/bingking148/JMComicReaderProject/releases/latest"

// Info is what the settings screen shows after a check.
type Info struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	URL       string `json:"url"`
	Notes     string `json:"notes"`
	Available bool   `json:"available"`
}

type releasePayload struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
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
