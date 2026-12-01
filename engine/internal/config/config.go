package config

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Settings is the on-disk equivalent of the old jm_option.yml knobs that
// the product actually exposes, plus reader preferences.
type Settings struct {
	APIDomains        []string `json:"apiDomains"`
	ImageDomains      []string `json:"imageDomains"`
	Concurrency       int      `json:"concurrency"`
	Retry             int      `json:"retry"`
	AppVersion        string   `json:"appVersion"`
	AutoUpdateDomains bool     `json:"autoUpdateDomains"`
	AgeAccepted       bool     `json:"ageAccepted"`
	ReaderMode        string   `json:"readerMode"`
	FitMode           string   `json:"fitMode"`
	RTL               bool     `json:"rtl"`
	ReaderBackground  string   `json:"readerBackground"`
	KeepAwake         string   `json:"keepAwake"`
	Orientation       string   `json:"orientation"`
	ReaderDim         float64  `json:"readerDim"`
	StripSpeed        float64  `json:"stripSpeed"`
	// KeepScreenOn stays on while a book is open. Nil means the user has not
	// chosen, which is treated as on.
	KeepScreenOn *bool `json:"keepScreenOn,omitempty"`
	// HTTPProxy is optional. Empty means a direct connection.
	// It applies to the comic site only.
	HTTPProxy string `json:"httpProxy,omitempty"`
	// UpdateProxy is optional and separate from HTTPProxy.
	// Empty means the default local proxy http://127.0.0.1:7897, used only
	// when checking for and downloading a new app release.
	UpdateProxy string `json:"updateProxy,omitempty"`
	// WifiOnly holds the download queue unless the device reports an unmetered network.
	// Nil means the user has not asked for it.
	WifiOnly *bool `json:"wifiOnly,omitempty"`
	// VolumeKeys turns Android volume buttons into page turns while a book is open.
	// Nil means on. Desktop builds ignore the value.
	VolumeKeys *bool `json:"volumeKeys,omitempty"`
}

// Public is what the UI is allowed to see and edit. DataDir and the product
// version are read-only.
type Public struct {
	Settings
	DataDir        string `json:"dataDir"`
	ProductVersion string `json:"productVersion"`
}

var (
	DefaultAPI = []string{
		"www.cdnhjk.net",
		"www.cdngwc.cc",
		"www.cdngwc.net",
		"www.cdngwc.club",
	}
	DefaultImage = []string{
		"cdn-msp.jmapiproxy1.cc",
		"cdn-msp.jmapiproxy2.cc",
		"cdn-msp2.jmapiproxy2.cc",
		"cdn-msp3.jmapiproxy2.cc",
		"cdn-msp.jmapinodeudzn.net",
		"cdn-msp3.jmapinodeudzn.net",
	}
)

func Defaults() Settings {
	return Settings{
		APIDomains:        append([]string{}, DefaultAPI...),
		ImageDomains:      append([]string{}, DefaultImage...),
		Concurrency:       5,
		Retry:             5,
		AppVersion:        "2.1.12",
		AutoUpdateDomains: true,
		ReaderMode:        "smart",
		FitMode:           "width",
		KeepScreenOn:      boolPtr(true),
	}
}

func boolPtr(v bool) *bool { return &v }

// Store persists settings atomically.
type Store struct {
	mu   sync.Mutex
	path string
	cur  Settings
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dataDir, "config.json"), cur: Defaults()}
	b, err := os.ReadFile(s.path)
	if err == nil {
		_ = json.Unmarshal(b, &s.cur)
	}
	s.cur = sanitize(s.cur)
	if err := s.persist(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.cur)
}

func (s *Store) Update(fn func(*Settings)) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.cur)
	s.cur = sanitize(s.cur)
	if err := s.persist(); err != nil {
		return Settings{}, err
	}
	return clone(s.cur), nil
}

func (s *Store) persist() error {
	b, err := json.MarshalIndent(s.cur, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func sanitize(in Settings) Settings {
	def := Defaults()
	if len(in.APIDomains) == 0 {
		in.APIDomains = def.APIDomains
	}
	if len(in.ImageDomains) == 0 {
		in.ImageDomains = def.ImageDomains
	}
	in.APIDomains = trimList(in.APIDomains, 20)
	in.ImageDomains = trimList(in.ImageDomains, 20)
	if in.Concurrency < 1 {
		in.Concurrency = 1
	}
	if in.Concurrency > 16 {
		in.Concurrency = 16
	}
	if in.Retry < 1 {
		in.Retry = 1
	}
	if in.Retry > 8 {
		in.Retry = 8
	}
	switch in.ReaderMode {
	case "smart", "single", "spread", "strip":
	default:
		in.ReaderMode = "smart"
	}
	switch in.FitMode {
	case "width", "contain", "height":
	default:
		in.FitMode = "width"
	}
	switch in.ReaderBackground {
	case "ink", "paper", "gray":
	default:
		in.ReaderBackground = "ink"
	}
	switch in.KeepAwake {
	case "", "on", "off":
	default:
		in.KeepAwake = ""
	}
	switch in.Orientation {
	case "", "free", "portrait", "landscape":
	default:
		in.Orientation = "free"
	}
	if in.ReaderDim < 0 || in.ReaderDim > 0.6 {
		in.ReaderDim = 0
	}
	if in.StripSpeed < 0 || in.StripSpeed > 240 {
		in.StripSpeed = 0
	}
	if in.AppVersion == "" {
		in.AppVersion = def.AppVersion
	}
	if in.KeepScreenOn == nil {
		in.KeepScreenOn = boolPtr(true)
	}
	if in.WifiOnly == nil {
		in.WifiOnly = boolPtr(false)
	}
	if in.VolumeKeys == nil {
		in.VolumeKeys = boolPtr(true)
	}
	in.HTTPProxy = NormalizeProxy(in.HTTPProxy)
	canonical, err := CanonicalUpdateProxy(in.UpdateProxy)
	if err != nil {
		in.UpdateProxy = ""
	} else {
		in.UpdateProxy = canonical
	}
	return in
}

// DefaultUpdateProxy is used when the update-proxy field is left empty.
const DefaultUpdateProxy = "http://127.0.0.1:7897"

// CanonicalUpdateProxy stores a custom update proxy.
// An empty value stays empty so the settings screen can show the default as
// placeholder text. host:port is accepted and stored as an http URL.
func CanonicalUpdateProxy(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	candidate := raw
	if !strings.Contains(candidate, "://") {
		candidate = "http://" + candidate
	}
	u, err := url.Parse(candidate)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errUpdateProxy
	}
	return u.String(), nil
}

// EffectiveUpdateProxy is the proxy actually used for release checks and downloads.
func EffectiveUpdateProxy(stored string) string {
	canonical, err := CanonicalUpdateProxy(stored)
	if err != nil || canonical == "" {
		return DefaultUpdateProxy
	}
	return canonical
}

var errUpdateProxy = errors.New("更新代理地址不正确")

// NormalizeProxy returns a usable http(s) proxy URL, or empty for a direct connection.
// Anything that is not an http or https URL is treated as direct so a bad value
// cannot force traffic through an unintended proxy.
func NormalizeProxy(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.String()
}

func trimList(in []string, max int) []string {
	var out []string
	seen := map[string]bool{}
	for _, item := range in {
		item = stringsTrim(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
		if len(out) >= max {
			break
		}
	}
	return out
}

func stringsTrim(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\t' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n' || s[len(s)-1] == '\t' || s[len(s)-1] == '\r' || s[len(s)-1] == '/') {
		s = s[:len(s)-1]
	}
	return s
}

func clone(s Settings) Settings {
	out := s
	out.APIDomains = append([]string{}, s.APIDomains...)
	out.ImageDomains = append([]string{}, s.ImageDomains...)
	if s.KeepScreenOn != nil {
		out.KeepScreenOn = boolPtr(*s.KeepScreenOn)
	}
	if s.WifiOnly != nil {
		out.WifiOnly = boolPtr(*s.WifiOnly)
	}
	if s.VolumeKeys != nil {
		out.VolumeKeys = boolPtr(*s.VolumeKeys)
	}
	return out
}
