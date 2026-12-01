package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bingking148/JMComicReaderProject/engine/internal/updatecheck"
)

func TestUpdateProxyStaysSeparateFromComicProxy(t *testing.T) {
	application, err := OpenWith(t.TempDir(), &fakeCatalog{})
	if err != nil {
		t.Fatal(err)
	}
	if got := updatecheck.ProxyURL(application.updateClient()); got != "http://127.0.0.1:7897" {
		t.Fatalf("default proxy %q", got)
	}
	settings := application.Config.Get()
	settings.HTTPProxy = "http://127.0.0.1:7890"
	settings.UpdateProxy = "127.0.0.1:10090"
	next, err := application.UpdateSettings(settings)
	if err != nil {
		t.Fatal(err)
	}
	if next.HTTPProxy != "http://127.0.0.1:7890" {
		t.Fatalf("comic proxy %q", next.HTTPProxy)
	}
	if next.UpdateProxy != "http://127.0.0.1:10090" {
		t.Fatalf("stored update proxy %q", next.UpdateProxy)
	}
	if got := updatecheck.ProxyURL(application.updateClient()); got != "http://127.0.0.1:10090" {
		t.Fatalf("custom client %q", got)
	}
	settings = next.Settings
	settings.UpdateProxy = ""
	next, err = application.UpdateSettings(settings)
	if err != nil {
		t.Fatal(err)
	}
	if next.UpdateProxy != "" {
		t.Fatalf("empty should stay empty, got %q", next.UpdateProxy)
	}
	if next.HTTPProxy != "http://127.0.0.1:7890" {
		t.Fatalf("clearing the update proxy changed the comic proxy %q", next.HTTPProxy)
	}
	if got := updatecheck.ProxyURL(application.updateClient()); got != "http://127.0.0.1:7897" {
		t.Fatalf("empty client %q", got)
	}
	settings.UpdateProxy = "not a proxy"
	if _, err := application.UpdateSettings(settings); err == nil {
		t.Fatal("invalid update proxy was saved")
	}
	if application.Config.Get().HTTPProxy != "http://127.0.0.1:7890" {
		t.Fatal("rejected update proxy changed the comic proxy")
	}
}

func TestReleaseCheckAndDownloadGoThroughUpdateProxy(t *testing.T) {
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			_, _ = io.WriteString(w, `{"tag_name":"v2.4.0","html_url":"http://127.0.0.1/r","assets":[{"name":"app.apk","browser_download_url":"PLACE","size":3}]}`)
		case "/file":
			_, _ = io.WriteString(w, "bin")
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	upstream.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			_, _ = io.WriteString(w, `{"tag_name":"v2.4.0","html_url":"http://127.0.0.1/r","assets":[{"name":"app.apk","browser_download_url":"`+upstream.URL+`/file","size":3}]}`)
		case "/file":
			_, _ = io.WriteString(w, "bin")
		default:
			http.NotFound(w, r)
		}
	})
	direct := &http.Client{Transport: &http.Transport{Proxy: nil}}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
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

	application, err := OpenWith(t.TempDir(), &fakeCatalog{})
	if err != nil {
		t.Fatal(err)
	}
	settings := application.Config.Get()
	settings.HTTPProxy = ""
	settings.UpdateProxy = proxy.URL
	if _, err := application.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	application.releaseURL = upstream.URL + "/release"
	info, err := application.CheckAppUpdate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || len(info.Assets) != 1 {
		t.Fatalf("%+v", info)
	}
	if err := application.StartAppDownload(info.Assets[0].URL, info.Assets[0].Name); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var state updatecheck.DownloadState
	for time.Now().Before(deadline) {
		state = application.AppDownload()
		if state.Finished {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if state.Error != "" || !state.Finished {
		t.Fatalf("download %+v", state)
	}
	body, err := os.ReadFile(state.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "bin" || hits.Load() < 2 {
		t.Fatalf("body %q hits %d", body, hits.Load())
	}
}
