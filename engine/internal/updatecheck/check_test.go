package updatecheck

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestCompare(t *testing.T) {
	cmp, ok := Compare("2.2.0", "v2.3.0")
	if !ok || cmp >= 0 {
		t.Fatalf("2.2 vs 2.3 = %d ok=%v", cmp, ok)
	}
	cmp, ok = Compare("2.3.0", "2.3.0")
	if !ok || cmp != 0 {
		t.Fatalf("equal = %d ok=%v", cmp, ok)
	}
	if _, ok := Compare("latest", "2.3.0"); ok {
		t.Fatal("non-numeric version was accepted")
	}
}

func TestFetchUsesTheGivenServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("missing user agent")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v2.4.0","html_url":"http://example.test/r","body":"说明"}`))
	}))
	defer srv.Close()
	info, err := Fetch(context.Background(), srv.Client(), srv.URL, "2.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || info.Latest != "2.4.0" || info.URL != "http://example.test/r" {
		t.Fatalf("info %+v", info)
	}
}

func TestEmptyProxyTargets7897(t *testing.T) {
	if got := ProxyURL(NewClient("")); got != "http://127.0.0.1:7897" {
		t.Fatalf("empty client proxy %q", got)
	}
}

func TestCheckAndDownloadUseTheGivenProxy(t *testing.T) {
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"tag_name":"v2.4.0","html_url":"http://127.0.0.1/r","body":"说明","assets":[{"name":"JMComicReader-2.4.0-arm64.apk","browser_download_url":"`+r.Host+`","size":4}]}`)
		case "/file":
			_, _ = io.WriteString(w, "apk!")
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	// The asset URL has to be absolute. Rewrite the release body with the real upstream URL.
	upstream.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"tag_name":"v2.4.0","html_url":"http://127.0.0.1/r","body":"说明","assets":[{"name":"JMComicReader-2.4.0-arm64.apk","browser_download_url":"`+upstream.URL+`/file","size":4}]}`)
		case "/file":
			_, _ = io.WriteString(w, "apk!")
		default:
			http.NotFound(w, r)
		}
	})

	direct := &http.Client{Transport: &http.Transport{Proxy: nil}}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Host == "" {
			t.Errorf("proxy did not receive an absolute URL: %s", r.URL)
		}
		req, err := http.NewRequest(r.Method, r.URL.String(), nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		resp, err := direct.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxy.Close()

	client := NewClient(proxy.URL)
	if ProxyURL(client) != proxy.URL {
		t.Fatalf("custom proxy %q", ProxyURL(client))
	}
	info, err := Fetch(context.Background(), client, upstream.URL+"/release", "2.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || len(info.Assets) != 1 || info.Assets[0].Name != "JMComicReader-2.4.0-arm64.apk" {
		t.Fatalf("info %+v", info)
	}
	saved, err := DownloadAsset(context.Background(), client, info.Assets[0].URL, t.TempDir(), info.Assets[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(saved.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "apk!" || hits.Load() < 2 {
		t.Fatalf("body %q hits %d path %s", body, hits.Load(), saved.Path)
	}
	if filepath.Base(saved.Path) != "JMComicReader-2.4.0-arm64.apk" {
		t.Fatalf("name %s", saved.Path)
	}
	if _, err := DownloadAsset(context.Background(), client, "http://8.8.8.8/evil", t.TempDir(), "evil.bin"); err == nil {
		t.Fatal("public asset host was accepted")
	}
}
