// Package transfer moves a local bookshelf between two devices on the same LAN.
// The listener is opt-in, expires on its own, and refuses peers that are not
// on a private, loopback, or link-local address.
package transfer

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bingking148/JMComicReaderProject/engine/internal/library"
	"github.com/skip2/go-qrcode"
)

const (
	headerToken = "X-Transfer-Token"
	productName = "JMComicReader"
)

// Offer is the pairing card shown while this device is sending.
type Offer struct {
	Active    bool     `json:"active"`
	Code      string   `json:"code,omitempty"`
	Port      int      `json:"port,omitempty"`
	Hosts     []string `json:"hosts,omitempty"`
	ExpiresAt string   `json:"expiresAt,omitempty"`
	Payload   string   `json:"payload,omitempty"`
	QR        string   `json:"qr,omitempty"`
}

// PullStatus is the receiver's progress.
type PullStatus struct {
	Running  bool   `json:"running"`
	Done     int    `json:"done"`
	Total    int    `json:"total"`
	Added    int    `json:"added"`
	Updated  int    `json:"updated"`
	Message  string `json:"message"`
	Error    string `json:"error,omitempty"`
	Finished bool   `json:"finished"`
}

// Service hosts a short-lived sender and performs a pull into the local library.
type Service struct {
	lib     *library.Store
	comics  string
	ttl     time.Duration
	version string

	mu     sync.Mutex
	live   *session
	pull   PullStatus
	cancel context.CancelFunc
}

type session struct {
	code    string
	token   string
	port    int
	expires time.Time
	hosts   []string
	payload string
	qr      string
	fails   int
	srv     *http.Server
	stop    context.CancelFunc
}

type book struct {
	library.Comic
	OpenedAt string  `json:"openedAt,omitempty"`
	Finished bool    `json:"historyFinished,omitempty"`
	Offset   float64 `json:"offset,omitempty"`
}

type manifest struct {
	Product string            `json:"product"`
	Version string            `json:"version"`
	Books   []book            `json:"books"`
	Days    []library.DayStat `json:"days"`
}

// New prepares a service. Nothing is listening until Start.
func New(lib *library.Store, comics string) *Service {
	return &Service{lib: lib, comics: comics, ttl: 10 * time.Minute}
}

// Start opens a LAN listener. A second call replaces the previous one.
func (s *Service) Start(version string) (Offer, error) {
	s.Stop()
	ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		return Offer{}, err
	}
	code, err := randomDigits(6)
	if err != nil {
		ln.Close()
		return Offer{}, err
	}
	token, err := randomToken()
	if err != nil {
		ln.Close()
		return Offer{}, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	hosts := PrivateIPv4()
	host := "127.0.0.1"
	if len(hosts) > 0 {
		host = hosts[0]
	}
	payload := fmt.Sprintf("jmcomic://sync?host=%s&port=%d&code=%s", host, port, code)
	qr := ""
	if png, err := qrcode.Encode(payload, qrcode.Medium, 256); err == nil {
		qr = base64.StdEncoding.EncodeToString(png)
	}
	ctx, stop := context.WithCancel(context.Background())
	sess := &session{
		code: code, token: token, port: port,
		expires: time.Now().Add(s.ttl),
		hosts:   hosts, payload: payload, qr: qr, stop: stop,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /pair", s.pair)
	mux.HandleFunc("GET /manifest", s.manifest)
	mux.HandleFunc("GET /v1/file/{id}", s.file)
	srv := &http.Server{
		Handler:           s.guard(mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	sess.srv = srv
	s.mu.Lock()
	s.live = sess
	if version != "" {
		s.version = version
	}
	s.mu.Unlock()
	go func() { _ = srv.Serve(ln) }()
	go func() {
		timer := time.NewTimer(s.ttl)
		defer timer.Stop()
		select {
		case <-timer.C:
			s.Stop()
		case <-ctx.Done():
		}
	}()
	return s.Status(), nil
}

// Stop closes the listener. It is safe to call more than once.
func (s *Service) Stop() {
	s.mu.Lock()
	sess := s.live
	s.live = nil
	s.mu.Unlock()
	if sess == nil {
		return
	}
	sess.stop()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = sess.srv.Shutdown(ctx)
}

// Status returns the current pairing card. Inactive when nothing is listening.
func (s *Service) Status() Offer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live == nil {
		return Offer{}
	}
	return Offer{
		Active: true, Code: s.live.code, Port: s.live.port, Hosts: append([]string{}, s.live.hosts...),
		ExpiresAt: s.live.expires.Format(time.RFC3339), Payload: s.live.payload, QR: s.live.qr,
	}
}

// BeginPull copies another device's shelf into this library. It returns as soon
// as the work is queued. Progress is visible through Pull.
func (s *Service) BeginPull(host string, port int, code string) error {
	if err := ValidatePeer(host); err != nil {
		return err
	}
	if port <= 0 || port > 65535 {
		return errors.New("端口不正确")
	}
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return errors.New("配对码是 6 位数字")
	}
	s.mu.Lock()
	if s.pull.Running {
		s.mu.Unlock()
		return errors.New("已经在接收")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.pull = PullStatus{Running: true, Message: "正在配对"}
	s.mu.Unlock()
	go s.pullFrom(ctx, host, port, code)
	return nil
}

// Pull returns the receiver progress.
func (s *Service) Pull() PullStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pull
}

func (s *Service) setPull(fn func(*PullStatus)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.pull)
}

func (s *Service) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" {
			http.Error(w, "只接受局域网直连", http.StatusForbidden)
			return
		}
		if !PrivateHost(r.RemoteAddr) {
			http.Error(w, "只接受局域网", http.StatusForbidden)
			return
		}
		s.mu.Lock()
		sess := s.live
		s.mu.Unlock()
		if sess == nil || time.Now().After(sess.expires) {
			http.Error(w, "同步已经停止", http.StatusGone)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) pair(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1024))
	if err := dec.Decode(&body); err != nil {
		http.Error(w, "配对码不正确", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	sess := s.live
	if sess == nil {
		s.mu.Unlock()
		http.Error(w, "同步已经停止", http.StatusGone)
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(body.Code)), []byte(sess.code)) != 1 {
		sess.fails++
		tooMany := sess.fails >= 8
		s.mu.Unlock()
		time.Sleep(200 * time.Millisecond)
		if tooMany {
			s.Stop()
		}
		http.Error(w, "配对码不正确", http.StatusUnauthorized)
		return
	}
	token := sess.token
	expires := sess.expires.Format(time.RFC3339)
	s.mu.Unlock()
	writeJSON(w, map[string]string{"token": token, "expiresAt": expires})
}

func (s *Service) manifest(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		http.Error(w, "未授权", http.StatusUnauthorized)
		return
	}
	body, err := s.buildManifest()
	if err != nil {
		http.Error(w, "书架没有准备好", http.StatusInternalServerError)
		return
	}
	writeJSON(w, body)
}

func (s *Service) file(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		http.Error(w, "未授权", http.StatusUnauthorized)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "编号不正确", http.StatusBadRequest)
		return
	}
	comic, err := s.lib.Get(id)
	if err != nil || !insideRoot(s.comics, comic.Dir) {
		http.Error(w, "没有这本漫画", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%d.zip\"", id))
	if err := writeComicZip(w, comic.Dir); err != nil {
		return
	}
}

func (s *Service) authorized(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live == nil {
		return false
	}
	got := r.Header.Get(headerToken)
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.live.token)) == 1
}

func (s *Service) buildManifest() (manifest, error) {
	items, err := s.lib.List()
	if err != nil {
		return manifest{}, err
	}
	history, err := s.lib.ReadingHistory(200)
	if err != nil {
		return manifest{}, err
	}
	byID := map[int64]library.HistoryEntry{}
	for _, item := range history {
		byID[item.AlbumID] = item
	}
	days, err := s.lib.ReadingDays()
	if err != nil {
		return manifest{}, err
	}
	s.mu.Lock()
	version := s.version
	s.mu.Unlock()
	if version == "" {
		version = "2.3.0"
	}
	out := manifest{Product: productName, Version: version, Days: days, Books: []book{}}
	for _, item := range items {
		item.Dir = ""
		item.CoverPath = ""
		entry := byID[item.ID]
		out.Books = append(out.Books, book{
			Comic: item, OpenedAt: entry.OpenedAt, Finished: entry.Finished, Offset: entry.Offset,
		})
	}
	return out, nil
}

func (s *Service) pullFrom(ctx context.Context, host string, port int, code string) {
	defer func() {
		s.setPull(func(p *PullStatus) {
			p.Running = false
			p.Finished = true
			if p.Error == "" && p.Message == "正在配对" {
				p.Message = "没有完成"
			}
		})
	}()
	client := &http.Client{
		Timeout: 30 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				host, _, err := net.SplitHostPort(address)
				if err != nil || !PrivateHost(host) {
					return nil, errors.New("只接受局域网地址")
				}
				dialer := &net.Dialer{Timeout: 5 * time.Second}
				return dialer.DialContext(ctx, network, address)
			},
		},
	}
	base := "http://" + hostPort(host, port)
	token, err := s.pairWith(ctx, client, base, code)
	if err != nil {
		s.failPull(err)
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/manifest", nil)
	if err != nil {
		s.failPull(err)
		return
	}
	req.Header.Set(headerToken, token)
	res, err := client.Do(req)
	if err != nil {
		s.failPull(fmt.Errorf("没有连上对方"))
		return
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	res.Body.Close()
	if err != nil || res.StatusCode >= 300 {
		s.failPull(fmt.Errorf("没有拿到书架清单"))
		return
	}
	var doc manifest
	if err := json.Unmarshal(body, &doc); err != nil || doc.Product != productName {
		s.failPull(fmt.Errorf("对方不是 JMComicReader"))
		return
	}
	s.setPull(func(p *PullStatus) {
		p.Total = len(doc.Books)
		p.Message = "正在接收"
	})
	tmp, err := os.MkdirTemp("", "jm-sync-")
	if err != nil {
		s.failPull(err)
		return
	}
	defer os.RemoveAll(tmp)
	for i, item := range doc.Books {
		if ctx.Err() != nil {
			s.failPull(fmt.Errorf("已停止"))
			return
		}
		if err := s.pullBook(ctx, client, base, token, tmp, item); err != nil {
			s.failPull(err)
			return
		}
		done := i + 1
		s.setPull(func(p *PullStatus) { p.Done = done })
	}
	if err := s.lib.MergeDays(doc.Days); err != nil {
		s.failPull(err)
		return
	}
	s.setPull(func(p *PullStatus) { p.Message = "接收完成" })
}

func (s *Service) pullBook(ctx context.Context, client *http.Client, base, token, tmp string, item book) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/v1/file/%d", base, item.ID), nil)
	if err != nil {
		return err
	}
	req.Header.Set(headerToken, token)
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("没有拿到《%s》", item.Title)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("没有拿到《%s》", item.Title)
	}
	zipPath := filepath.Join(tmp, fmt.Sprintf("%d.zip", item.ID))
	f, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, io.LimitReader(res.Body, 8<<30))
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	dir, err := library.EnsureComicDir(s.comics, item.ID, item.Title)
	if err != nil {
		return err
	}
	if err := extractZip(zipPath, dir); err != nil {
		return err
	}
	item.Dir = dir
	cover := filepath.Join(dir, "cover.jpg")
	if st, err := os.Stat(cover); err == nil && st.Size() > 0 {
		item.CoverPath = cover
	}
	item.FileSize = library.DirSize(dir)
	page := item.Page
	if page < 1 {
		page = 1
	}
	added, err := s.lib.MergeTransfer(item.Comic, library.HistoryEntry{
		AlbumID: item.ID, Title: item.Title, ChapterID: item.ChapterID, Page: page,
		Offset: item.Offset, OpenedAt: item.OpenedAt, Finished: item.Finished,
	}, item.Collections, nil)
	if err != nil {
		return err
	}
	s.setPull(func(p *PullStatus) {
		if added {
			p.Added++
		} else {
			p.Updated++
		}
	})
	return nil
}

func (s *Service) pairWith(ctx context.Context, client *http.Client, base, code string) (string, error) {
	payload, _ := json.Marshal(map[string]string{"code": code})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/pair", strings.NewReader(string(payload)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("没有连上对方")
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("配对没有成功")
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Token == "" {
		return "", fmt.Errorf("配对没有成功")
	}
	return out.Token, nil
}

func (s *Service) failPull(err error) {
	s.setPull(func(p *PullStatus) {
		p.Error = err.Error()
		p.Message = err.Error()
	})
}

func writeComicZip(w io.Writer, dir string) error {
	zw := zip.NewWriter(w)
	err := filepath.WalkDir(dir, func(name string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !safeZipName(rel) {
			return fmt.Errorf("不安全的路径")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = rel
		hdr.Method = zip.Deflate
		out, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		in, err := os.Open(name)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := in.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	closeErr := zw.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func extractZip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	root := filepath.Clean(dest)
	for _, file := range r.File {
		if !safeZipName(file.Name) {
			return fmt.Errorf("压缩包里有不安全的路径")
		}
		target := filepath.Join(root, filepath.FromSlash(file.Name))
		if !insideRoot(root, target) && filepath.Clean(target) != root {
			return fmt.Errorf("压缩包里有不安全的路径")
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if _, err := os.Stat(target); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := file.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			in.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(in, 64<<20))
		closeErr := out.Close()
		in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func safeZipName(name string) bool {
	name = strings.TrimPrefix(name, "/")
	if name == "" || strings.Contains(name, "\\") || strings.Contains(name, ":") {
		return false
	}
	clean := path.Clean(name)
	return clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

func insideRoot(root, target string) bool {
	root = filepath.Clean(root)
	target = filepath.Clean(target)
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func randomDigits(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i := range buf {
		buf[i] = '0' + buf[i]%10
	}
	return string(buf), nil
}

func randomToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", buf), nil
}

func hostPort(host string, port int) string {
	if strings.Contains(host, ":") {
		return fmt.Sprintf("[%s]:%d", host, port)
	}
	return fmt.Sprintf("%s:%d", host, port)
}

// PrivateHost reports whether addr is loopback, link-local, or a private LAN address.
func PrivateHost(addr string) bool {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	if ip == nil || ip.IsUnspecified() {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// PrivateIPv4 lists addresses this device can advertise on a LAN.
func PrivateIPv4() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []string{}
	}
	var out []string
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || !ip.IsPrivate() || seen[ip.String()] {
				continue
			}
			seen[ip.String()] = true
			out = append(out, ip.String())
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// ValidatePeer rejects public hosts before a connection is attempted.
func ValidatePeer(host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return errors.New("请填写对方地址")
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil {
		if !PrivateHost(ip.String()) {
			return errors.New("只接受局域网地址")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return errors.New("没有解析到对方地址")
	}
	for _, ip := range ips {
		if !PrivateHost(ip.IP.String()) {
			return errors.New("只接受局域网地址")
		}
	}
	return nil
}
