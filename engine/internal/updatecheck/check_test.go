package updatecheck

import (
	"context"
	"net/http"
	"net/http/httptest"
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
