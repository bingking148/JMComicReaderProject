package config

import "testing"

func TestNormalizeProxy(t *testing.T) {
	if got := NormalizeProxy("  http://127.0.0.1:7890/ "); got != "http://127.0.0.1:7890/" {
		t.Fatalf("proxy %q", got)
	}
	if got := NormalizeProxy(""); got != "" {
		t.Fatalf("empty %q", got)
	}
	if got := NormalizeProxy("not a proxy"); got != "" {
		t.Fatalf("junk %q", got)
	}
}

func TestUpdateProxyDefaultAndCustom(t *testing.T) {
	if got := EffectiveUpdateProxy(""); got != "http://127.0.0.1:7897" {
		t.Fatalf("empty %q", got)
	}
	if got := EffectiveUpdateProxy("   "); got != "http://127.0.0.1:7897" {
		t.Fatalf("blank %q", got)
	}
	stored, err := CanonicalUpdateProxy("")
	if err != nil || stored != "" {
		t.Fatalf("stored empty %q %v", stored, err)
	}
	got, err := CanonicalUpdateProxy("127.0.0.1:10090")
	if err != nil || got != "http://127.0.0.1:10090" {
		t.Fatalf("host:port %q %v", got, err)
	}
	if EffectiveUpdateProxy(got) != "http://127.0.0.1:10090" {
		t.Fatalf("effective custom %q", EffectiveUpdateProxy(got))
	}
	got, err = CanonicalUpdateProxy("http://127.0.0.1:10090")
	if err != nil || got != "http://127.0.0.1:10090" {
		t.Fatalf("url %q %v", got, err)
	}
	if _, err := CanonicalUpdateProxy("not a proxy"); err == nil {
		t.Fatal("junk was accepted")
	}
	if NormalizeProxy("") != "" {
		t.Fatal("comic proxy empty should stay direct")
	}
}
