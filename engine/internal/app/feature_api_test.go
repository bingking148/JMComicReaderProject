package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bingking148/JMComicReaderProject/engine/internal/httpapi"
	"github.com/bingking148/JMComicReaderProject/engine/internal/library"
)

func TestFeatureRoutesStayOnDevice(t *testing.T) {
	dir := t.TempDir()
	application, err := OpenWith(dir, &fakeCatalog{})
	if err != nil {
		t.Fatal(err)
	}
	settings := application.Config.Get()
	settings.AgeAccepted = true
	if _, err := application.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := application.Library.Upsert(library.Comic{
		ID: 21, Title: "校园日记", Author: "甲", Tags: []string{"校园", "全彩"},
		Status: "complete", Page: 1, Dir: dir, DownloadTime: "2026-12-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := application.Library.Upsert(library.Comic{
		ID: 22, Title: "另一本校园", Author: "乙", Tags: []string{"校园"},
		Status: "partial", Page: 1, Dir: dir, DownloadTime: "2026-12-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := application.SaveProgress(21, library.Progress{ChapterID: "1", Page: 3}); err != nil {
		t.Fatal(err)
	}
	h := httpapi.New(application, "token")

	res := getAuth(t, h, "/v1/reading/continue")
	if res.Code != 200 || !strings.Contains(res.Body.String(), "校园日记") {
		t.Fatalf("continue %d %s", res.Code, res.Body.String())
	}
	req := httptest.NewRequest(http.MethodPut, "/v1/library/21/tags", strings.NewReader(`{"tags":["想重读"]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Engine-Token", "token")
	res = httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != 200 {
		t.Fatalf("tags %d %s", res.Code, res.Body.String())
	}
	res = postJSON(t, h, "/v1/collections", `{"name":"想看"}`, "token")
	if res.Code != 200 {
		t.Fatalf("shelf %d %s", res.Code, res.Body.String())
	}
	res = getAuth(t, h, "/v1/discover/similar")
	if res.Code != 200 || !strings.Contains(res.Body.String(), "另一本校园") {
		t.Fatalf("similar %d %s", res.Code, res.Body.String())
	}
	res = getAuth(t, h, "/v1/discover/random")
	if res.Code != 200 {
		t.Fatalf("random %d %s", res.Code, res.Body.String())
	}
	res = postJSON(t, h, "/v1/downloads/batch", `{"albumIds":[22,21]}`, "token")
	if res.Code != 200 || !strings.Contains(res.Body.String(), "21") {
		t.Fatalf("batch %d %s", res.Code, res.Body.String())
	}
	_ = application.PauseAllDownloads()
	res = postJSON(t, h, "/v1/library/updates", `{"ids":[21]}`, "token")
	if res.Code != 200 || !strings.Contains(res.Body.String(), `"hasUpdate":true`) {
		t.Fatalf("updates %d %s", res.Code, res.Body.String())
	}
	res = getAuth(t, h, "/v1/reading/stats")
	if res.Code != 200 || !strings.Contains(res.Body.String(), `"pagesRead"`) {
		t.Fatalf("stats %d %s", res.Code, res.Body.String())
	}

	release := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v2.2.0","html_url":"http://example.test/r","body":"旧"}`))
	}))
	defer release.Close()
	application.SetUpdateSource(release.URL, release.Client())
	res = getAuth(t, h, "/v1/app/update")
	if res.Code != 200 || !strings.Contains(res.Body.String(), `"available":false`) {
		t.Fatalf("app update %d %s", res.Code, res.Body.String())
	}
	res = postJSON(t, h, "/v1/sync/pull", `{"host":"8.8.8.8","port":9,"code":"123456"}`, "token")
	if res.Code == 200 {
		t.Fatalf("public pull was accepted: %s", res.Body.String())
	}
}

func getAuth(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Engine-Token", "token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
