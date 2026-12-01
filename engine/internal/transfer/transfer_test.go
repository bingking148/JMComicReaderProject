package transfer

import (
	"archive/zip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bingking148/JMComicReaderProject/engine/internal/library"
)

func TestPrivateHosts(t *testing.T) {
	if !PrivateHost("127.0.0.1:9") || !PrivateHost("192.168.1.20:80") || !PrivateHost("[::1]:9") {
		t.Fatal("private addresses were rejected")
	}
	if PrivateHost("8.8.8.8:9") || PrivateHost("1.1.1.1") || PrivateHost("0.0.0.0:1") {
		t.Fatal("public or unspecified address was accepted")
	}
	if err := ValidatePeer("8.8.8.8"); err == nil {
		t.Fatal("public peer was accepted")
	}
	if err := ValidatePeer("192.168.0.2"); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsForwardedAndPublicPeers(t *testing.T) {
	svc := New(nil, t.TempDir())
	svc.live = &session{expires: time.Now().Add(time.Minute), code: "123456", token: "token"}
	h := svc.guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	public := httptest.NewRequest(http.MethodGet, "/manifest", nil)
	public.RemoteAddr = "8.8.8.8:443"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, public)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("public %d", rec.Code)
	}
	forwarded := httptest.NewRequest(http.MethodGet, "/manifest", nil)
	forwarded.RemoteAddr = "127.0.0.1:9"
	forwarded.Header.Set("X-Forwarded-For", "8.8.8.8")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, forwarded)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("forwarded %d", rec.Code)
	}
}

func TestZipSlipRejected(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "bad.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("../evil.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("nope")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil || f.Close() != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "out")
	if err := os.Mkdir(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractZip(archive, dest); err == nil {
		t.Fatal("zip slip was extracted")
	}
	if _, err := os.Stat(filepath.Join(dir, "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("escaped file exists")
	}
}

func TestShelfRoundTrip(t *testing.T) {
	leftDir := t.TempDir()
	rightDir := t.TempDir()
	left, err := library.Open(leftDir)
	if err != nil {
		t.Fatal(err)
	}
	defer left.Close()
	right, err := library.Open(rightDir)
	if err != nil {
		t.Fatal(err)
	}
	defer right.Close()
	comics := filepath.Join(leftDir, "comics")
	dir, err := library.EnsureComicDir(comics, 15, "同步")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "00001.jpg"), []byte("page"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := left.Upsert(library.Comic{
		ID: 15, Title: "同步", Author: "甲", Tags: []string{"校园"}, Dir: dir,
		Status: "complete", Page: 2, ChapterID: "15", DownloadTime: "2026-12-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := left.SetLocalTags(15, []string{"想看"}); err != nil {
		t.Fatal(err)
	}
	if err := left.SaveProgress(15, library.Progress{ChapterID: "15", Page: 2}); err != nil {
		t.Fatal(err)
	}
	shelf, err := left.CreateCollection("旅途")
	if err != nil {
		t.Fatal(err)
	}
	if err := left.AddToCollection(shelf.ID, 15); err != nil {
		t.Fatal(err)
	}

	sender := New(left, comics)
	offer, err := sender.Start("2.3.0")
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Stop()
	if offer.Code == "" || offer.Port == 0 || offer.QR == "" {
		t.Fatalf("offer %+v", offer)
	}
	receiver := New(right, filepath.Join(rightDir, "comics"))
	wrong := "000000"
	if offer.Code == wrong {
		wrong = "111111"
	}
	if err := receiver.BeginPull("127.0.0.1", offer.Port, wrong); err != nil {
		t.Fatal(err)
	}
	waitPull(t, receiver, true)
	if err := receiver.BeginPull("127.0.0.1", offer.Port, offer.Code); err != nil {
		t.Fatal(err)
	}
	status := waitPull(t, receiver, false)
	if status.Error != "" || status.Added != 1 {
		t.Fatalf("pull %+v", status)
	}
	got, err := right.Get(15)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "同步" || got.Page != 2 || len(got.LocalTags) != 1 || len(got.Collections) != 1 {
		t.Fatalf("received %+v", got)
	}
	if _, err := os.Stat(filepath.Join(got.Dir, "00001.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := receiver.BeginPull("8.8.8.8", offer.Port, offer.Code); err == nil {
		t.Fatal("public pull was accepted")
	}
}

func waitPull(t *testing.T, svc *Service, wantErr bool) PullStatus {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		status := svc.Pull()
		if status.Finished && !status.Running {
			if wantErr && status.Error == "" {
				t.Fatalf("expected an error, got %+v", status)
			}
			if !wantErr && status.Error != "" {
				t.Fatalf("pull failed: %s", status.Error)
			}
			return status
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("pull did not finish")
	return PullStatus{}
}
