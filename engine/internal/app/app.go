package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bingking148/JMComicReaderProject/engine/internal/config"
	"github.com/bingking148/JMComicReaderProject/engine/internal/cover"
	"github.com/bingking148/JMComicReaderProject/engine/internal/dataroot"
	"github.com/bingking148/JMComicReaderProject/engine/internal/download"
	"github.com/bingking148/JMComicReaderProject/engine/internal/httpapi"
	"github.com/bingking148/JMComicReaderProject/engine/internal/jm"
	"github.com/bingking148/JMComicReaderProject/engine/internal/library"
	"github.com/bingking148/JMComicReaderProject/engine/internal/transfer"
	"github.com/bingking148/JMComicReaderProject/engine/internal/updatecheck"
	"github.com/bingking148/JMComicReaderProject/engine/internal/version"
)

// StatusError is a user-facing failure with an HTTP status.
type StatusError struct {
	Code int
	Msg  string
}

func (e *StatusError) Error() string   { return e.Msg }
func (e *StatusError) StatusCode() int { return e.Code }

// App is the composition root shared by desktop and mobile.
type App struct {
	DataDir       string
	Config        *config.Store
	Library       *library.Store
	Downloads     *download.Manager
	Covers        *cover.Cache
	Catalog       download.Catalog
	Sync          *transfer.Service
	client        *jm.Client
	comics        string
	releaseClient *http.Client
	releasePinned bool
	releaseURL    string
	netMu         sync.Mutex
	onWifi        bool
	dlMu          sync.Mutex
	dl            updatecheck.DownloadState
}

// Instance is a running localhost server.
type Instance struct {
	Port  int
	Token string
	App   *App
	srv   *http.Server
}

// Open prepares storage and services without listening.
func Open(dataDir string) (*App, error) {
	return open(dataDir, nil)
}

// OpenWith injects a catalog, used by tests.
func OpenWith(dataDir string, cat download.Catalog) (*App, error) {
	return open(dataDir, cat)
}

func open(dataDir string, cat download.Catalog) (*App, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	cfg, err := config.Open(dataDir)
	if err != nil {
		return nil, err
	}
	lib, err := library.Open(dataDir)
	if err != nil {
		return nil, err
	}
	settings := cfg.Get()
	var client *jm.Client
	if cat == nil {
		client = jm.NewClient(settings.APIDomains, settings.ImageDomains, settings.AppVersion, settings.Retry)
		client.SetCacheDir(filepath.Join(dataDir, "cache", "api"))
		client.SetProxy(settings.HTTPProxy)
		cat = client
	} else if c, ok := cat.(*jm.Client); ok {
		client = c
	}
	covers, err := cover.New(dataDir, cat)
	if err != nil {
		return nil, err
	}
	comics := filepath.Join(dataDir, "comics")
	if err := os.MkdirAll(comics, 0o755); err != nil {
		return nil, err
	}
	a := &App{
		DataDir: dataDir,
		Config:  cfg,
		Library: lib,
		Covers:  covers,
		Catalog: cat,
		Sync:    transfer.New(lib, comics),
		client:  client,
		comics:  comics,
		onWifi:  true,
	}
	a.Downloads = download.New(comics, cat, lib, func() int {
		return a.Config.Get().Concurrency
	})
	return a, nil
}

// Listen binds 127.0.0.1 and serves until the process exits.
func (a *App) Listen(port int) (*Instance, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	token, err := newToken()
	if err != nil {
		ln.Close()
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(a.DataDir, "engine.token"), []byte(token), 0o600); err != nil {
		ln.Close()
		return nil, err
	}
	srv := &http.Server{
		Handler:           httpapi.New(a, token),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
	}
	go func() { _ = srv.Serve(ln) }()
	go a.Bootstrap(context.Background())
	tcp := ln.Addr().(*net.TCPAddr)
	return &Instance{Port: tcp.Port, Token: token, App: a, srv: srv}, nil
}

// Bootstrap refreshes API domains and warms cookies. It is safe to call repeatedly.
func (a *App) Bootstrap(ctx context.Context) {
	if a.client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if a.Config.Get().AutoUpdateDomains {
		if domains, err := a.client.RefreshDomains(ctx); err == nil && len(domains) > 0 {
			_, _ = a.Config.Update(func(s *config.Settings) { s.APIDomains = domains })
			a.client.SetAPIDomains(domains)
		}
	}
	// Remember the fastest official host so the next launch does not start on a dead line.
	// A host that never answers is left at the end. This does not make an uncached
	// first download instant when every live host is overseas.
	if ranked := a.client.RankAPI(ctx); len(ranked) > 0 {
		_, _ = a.Config.Update(func(s *config.Settings) { s.APIDomains = ranked })
		a.client.SetAPIDomains(ranked)
	}
	if ranked := a.client.RankImages(ctx); len(ranked) > 0 {
		_, _ = a.Config.Update(func(s *config.Settings) { s.ImageDomains = ranked })
		a.client.SetImageDomains(ranked)
	}
	_ = a.client.Warmup(ctx)
	if ver := a.client.Version(); ver != "" {
		_, _ = a.Config.Update(func(s *config.Settings) { s.AppVersion = ver })
	}
}

// Relocate points the library at a new directory.
// mode "move" transfers the current files and removes them from the old path.
// mode "switch" leaves the old directory untouched.
func (a *App) Relocate(path, mode string) (dataroot.Result, error) {
	next, err := dataroot.CleanAbs(path)
	if err != nil {
		return dataroot.Result{}, &StatusError{Code: 400, Msg: err.Error()}
	}
	current := filepath.Clean(a.DataDir)
	if dataroot.Same(current, next) {
		return dataroot.Result{}, &StatusError{Code: 400, Msg: "新目录和当前数据目录相同"}
	}
	if dataroot.Inside(current, next) || dataroot.Inside(next, current) {
		return dataroot.Result{}, &StatusError{Code: 400, Msg: "数据目录不能放在当前数据目录里面，也不能把当前目录包进去"}
	}
	switch mode {
	case "switch":
		if err := os.MkdirAll(next, 0o755); err != nil {
			return dataroot.Result{}, err
		}
		if err := dataroot.Write(next); err != nil {
			return dataroot.Result{}, err
		}
		return dataroot.Result{OldPath: current, NewPath: next, Moved: false, Restart: true}, nil
	case "move":
		if a.Downloads != nil {
			a.Downloads.Halt()
			time.Sleep(200 * time.Millisecond)
		}
		if a.Library != nil {
			_ = a.Library.Close()
		}
		if err := dataroot.Move(current, next); err != nil {
			return dataroot.Result{Restart: true, OldPath: current, NewPath: next}, &StatusError{Code: 500, Msg: err.Error()}
		}
		if err := dataroot.Write(next); err != nil {
			return dataroot.Result{Restart: true, OldPath: current, NewPath: next, Moved: true}, err
		}
		return dataroot.Result{OldPath: current, NewPath: next, Moved: true, Restart: true}, nil
	default:
		return dataroot.Result{}, &StatusError{Code: 400, Msg: "请选择移动数据或只改路径"}
	}
}

func (a *App) AgeAccepted() bool { return a.Config.Get().AgeAccepted }

func (a *App) Settings() config.Public {
	return a.public(a.Config.Get())
}

func (a *App) public(s config.Settings) config.Public {
	return config.Public{Settings: s, DataDir: a.DataDir, ProductVersion: version.Current}
}

func (a *App) UpdateSettings(in config.Settings) (config.Public, error) {
	canonical, err := config.CanonicalUpdateProxy(in.UpdateProxy)
	if err != nil {
		return config.Public{}, &StatusError{Code: 400, Msg: err.Error()}
	}
	in.UpdateProxy = canonical
	next, err := a.Config.Update(func(s *config.Settings) { *s = in })
	if err != nil {
		return config.Public{}, err
	}
	if a.client != nil {
		a.client.SetAPIDomains(next.APIDomains)
		a.client.SetImageDomains(next.ImageDomains)
		a.client.SetRetry(next.Retry)
		a.client.SetProxy(next.HTTPProxy)
	}
	if a.Downloads != nil {
		a.netMu.Lock()
		onWifi := a.onWifi
		a.netMu.Unlock()
		wifiOnly := next.WifiOnly != nil && *next.WifiOnly
		a.Downloads.SetPolicy(wifiOnly, onWifi)
	}
	return a.public(next), nil
}

func (a *App) RefreshDomains(ctx context.Context) (config.Public, error) {
	if a.client == nil {
		return config.Public{}, &StatusError{Code: 400, Msg: "当前没有在线客户端"}
	}
	domains, err := a.client.RefreshDomains(ctx)
	if err != nil {
		return config.Public{}, err
	}
	next, err := a.Config.Update(func(s *config.Settings) { s.APIDomains = domains })
	if err != nil {
		return config.Public{}, err
	}
	a.client.SetAPIDomains(domains)
	return a.public(next), nil
}

func (a *App) Search(ctx context.Context, query string, page int, order, timeRange string) (jm.SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return jm.SearchResult{}, &StatusError{Code: 400, Msg: "关键词不能为空"}
	}
	if page < 1 {
		page = 1
	}
	order = jm.NormalizeOrder(order)
	timeRange = jm.NormalizeTime(timeRange)
	if id, ok := jm.ParseJMID(query); ok && page == 1 {
		album, err := a.Catalog.Album(ctx, id)
		if err != nil {
			return jm.SearchResult{}, err
		}
		item := album.Summary
		item.Downloaded = a.Library.Has(id)
		_ = a.Library.AddSearch(query)
		return jm.SearchResult{Query: query, Page: 1, Total: 1, Direct: true, Items: []jm.Summary{item}}, nil
	}
	res, err := a.Catalog.SearchOrdered(ctx, query, page, order, timeRange)
	if err != nil {
		return jm.SearchResult{}, err
	}
	a.markDownloaded(res.Items)
	res.Query = query
	res.Page = page
	_ = a.Library.AddSearch(query)
	ids := make([]int64, 0, 12)
	for _, item := range res.Items {
		if len(ids) == 12 {
			break
		}
		ids = append(ids, item.ID)
	}
	a.Covers.Prefetch(ids)
	return res, nil
}

func (a *App) Browse(ctx context.Context, page int, category, order, timeRange string) (jm.SearchResult, error) {
	if page < 1 {
		page = 1
	}
	res, err := a.Catalog.Browse(ctx, page, category, order, timeRange)
	if err != nil {
		return jm.SearchResult{}, err
	}
	a.markDownloaded(res.Items)
	res.Page = page
	return res, nil
}

func (a *App) Discover(ctx context.Context) (jm.Discover, error) {
	latest, err := a.Browse(ctx, 1, "0", "mr", "t")
	if err != nil || len(latest.Items) == 0 {
		latest, err = a.Browse(ctx, 1, "0", "mr", "a")
		if err != nil {
			return jm.Discover{}, err
		}
	}
	favorites, err := a.Browse(ctx, 1, "0", "tf", "a")
	if err != nil {
		return jm.Discover{}, err
	}
	latestItems := clip(latest.Items, 12)
	favoriteItems := clip(favorites.Items, 12)
	source := latestItems
	if !usefulTags(source) {
		ids := make([]int64, 0, 6)
		for _, item := range source {
			if len(ids) == 6 {
				break
			}
			ids = append(ids, item.ID)
		}
		if details, err := a.Enrich(ctx, ids); err == nil {
			copies := append([]jm.Summary(nil), source...)
			for i := range copies {
				if extra, ok := details[strconv.FormatInt(copies[i].ID, 10)]; ok && len(extra.Tags) > 0 {
					copies[i].Tags = extra.Tags
				}
			}
			if usefulTags(copies) {
				source = copies
			} else {
				source = nil
			}
		} else {
			source = nil
		}
	}
	keywords := keywordSuggestions(source)
	return jm.Discover{
		Keywords:      keywords,
		Categories:    jm.Categories(),
		Latest:        latestItems,
		MostFavorited: favoriteItems,
	}, nil
}

func (a *App) markDownloaded(items []jm.Summary) {
	for i := range items {
		items[i].Downloaded = a.Library.Has(items[i].ID)
	}
}

func clip(items []jm.Summary, n int) []jm.Summary {
	if len(items) > n {
		return items[:n]
	}
	if items == nil {
		return []jm.Summary{}
	}
	return items
}

// usefulTags is true when the list carries more than one shared category label.
// Category shelves often repeat the same category title on every item.
func usefulTags(items []jm.Summary) bool {
	counts := map[string]int{}
	withTags := 0
	for _, item := range items {
		seen := map[string]bool{}
		for _, tag := range item.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" || seen[tag] {
				continue
			}
			seen[tag] = true
			counts[tag]++
		}
		if len(seen) > 0 {
			withTags++
		}
	}
	if withTags == 0 {
		return false
	}
	for _, count := range counts {
		if count < withTags {
			return true
		}
	}
	return false
}

func keywordSuggestions(items []jm.Summary) []string {
	counts := map[string]int{}
	var order []string
	for _, item := range items {
		seen := map[string]bool{}
		for _, tag := range item.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" || seen[tag] || len([]rune(tag)) > 12 {
				continue
			}
			seen[tag] = true
			if counts[tag] == 0 {
				order = append(order, tag)
			}
			counts[tag]++
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		if counts[order[i]] == counts[order[j]] {
			return order[i] < order[j]
		}
		return counts[order[i]] > counts[order[j]]
	})
	fallback := []string{"全彩", "中文", "剧情", "校园", "纯爱", "百合", "CG", "韩漫"}
	for _, tag := range fallback {
		if counts[tag] == 0 {
			order = append(order, tag)
			counts[tag] = 1
		}
		if len(order) >= 10 {
			break
		}
	}
	if len(order) > 10 {
		order = order[:10]
	}
	if order == nil {
		order = []string{}
	}
	return order
}

func (a *App) Enrich(ctx context.Context, ids []int64) (map[string]jm.Summary, error) {
	seen := map[int64]bool{}
	var list []int64
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		list = append(list, id)
		if len(list) >= 16 {
			break
		}
	}
	out := map[string]jm.Summary{}
	if len(list) == 0 {
		return out, nil
	}
	type result struct {
		id int64
		s  jm.Summary
		ok bool
	}
	ch := make(chan result, len(list))
	sem := make(chan struct{}, 6)
	for _, id := range list {
		sem <- struct{}{}
		go func(id int64) {
			defer func() { <-sem }()
			album, err := a.Catalog.Album(ctx, id)
			if err != nil {
				ch <- result{id: id}
				return
			}
			s := album.Summary
			s.Downloaded = a.Library.Has(id)
			ch <- result{id: id, s: s, ok: true}
		}(id)
	}
	for range list {
		r := <-ch
		if r.ok {
			out[strconv.FormatInt(r.id, 10)] = r.s
		}
	}
	return out, nil
}

func (a *App) Album(ctx context.Context, id int64) (any, error) {
	album, err := a.Catalog.Album(ctx, id)
	if err != nil {
		return nil, err
	}
	type view struct {
		jm.Album
		Downloaded bool `json:"downloaded"`
		Partial    bool `json:"partial"`
	}
	v := view{Album: album}
	if c, err := a.Library.Get(id); err == nil {
		v.Downloaded = c.Status == "complete"
		v.Partial = c.Status != "complete"
		if c.Pages > 0 {
			v.PageCount = c.Pages
		}
	}
	return v, nil
}

func (a *App) StartDownload(id int64, restart bool) (library.Job, error) {
	if !restart {
		if c, err := a.Library.Get(id); err == nil && c.Status == "complete" {
			return library.Job{}, &StatusError{Code: 409, Msg: "这本漫画已经在书架上"}
		}
	}
	title := fmt.Sprintf("JM-%d", id)
	if c, err := a.Library.Get(id); err == nil && c.Title != "" {
		title = c.Title
	}
	return a.Downloads.Start(id, title, restart), nil
}

func (a *App) ListDownloads() []library.Job { return a.Downloads.List() }

func (a *App) PauseDownload(id int64) error  { return a.Downloads.Pause(id) }
func (a *App) ResumeDownload(id int64) error { return a.Downloads.Resume(id) }
func (a *App) CancelDownload(id int64)       { a.Downloads.Cancel(id) }

func (a *App) ListLibrary() ([]library.Comic, error) {
	items, err := a.Library.List()
	if err != nil {
		return nil, err
	}
	out := make([]library.Comic, 0, len(items))
	for _, c := range items {
		if c.Dir != "" {
			if _, err := os.Stat(c.Dir); err != nil {
				continue
			}
		}
		out = append(out, c)
	}
	return out, nil
}

func (a *App) DeleteComic(id int64) error {
	a.Downloads.Cancel(id)
	if c, err := a.Library.Get(id); err == nil && c.Dir != "" {
		_ = os.RemoveAll(c.Dir)
	} else if dir, ok := library.FindComicDir(a.comics, id); ok {
		_ = os.RemoveAll(dir)
	}
	return a.Library.Delete(id)
}

func (a *App) Reader(id int64) (library.ReaderDoc, error) {
	c, err := a.Library.Get(id)
	if err != nil {
		dir, ok := library.FindComicDir(a.comics, id)
		if !ok {
			return library.ReaderDoc{}, &StatusError{Code: 404, Msg: "还没有下载这本漫画"}
		}
		c = library.Comic{ID: id, Dir: dir, Title: filepath.Base(dir), Page: 1}
	}
	info := library.ReadInfo(c.Dir)
	if info.Title != "" {
		c.Title = info.Title
	}
	chapters := library.ScanComic(c.Dir, info)
	if len(chapters) == 0 {
		return library.ReaderDoc{}, &StatusError{Code: 404, Msg: "没有可读的页面"}
	}
	settings := a.Config.Get()
	if c.Page < 1 {
		c.Page = 1
	}
	_ = a.Library.TouchReading(c.ID)
	return library.ReaderDoc{
		ID: c.ID, Title: c.Title, Chapters: chapters,
		Progress: library.Progress{ChapterID: c.ChapterID, Page: c.Page, Offset: c.ScrollOffset},
		Mode:     settings.ReaderMode, Fit: settings.FitMode, RTL: settings.RTL,
	}, nil
}

func (a *App) SaveProgress(id int64, p library.Progress) error {
	if !p.Finished {
		p.Finished = a.atEnd(id, p)
	}
	if err := a.Library.SaveProgress(id, p); err != nil {
		return &StatusError{Code: 404, Msg: err.Error()}
	}
	return nil
}

func (a *App) atEnd(id int64, p library.Progress) bool {
	comic, err := a.Library.Get(id)
	if err != nil || comic.Dir == "" {
		return false
	}
	chapters := library.ScanComic(comic.Dir, library.ReadInfo(comic.Dir))
	if len(chapters) == 0 {
		return false
	}
	last := chapters[len(chapters)-1]
	return p.ChapterID == last.ID && len(last.Pages) > 0 && p.Page >= len(last.Pages)
}

func (a *App) Rescan() (int, error) {
	entries, err := os.ReadDir(a.comics)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id, ok := library.ParseAlbumID(e.Name())
		if !ok {
			continue
		}
		dir := filepath.Join(a.comics, e.Name())
		info := library.ReadInfo(dir)
		if info.ID == 0 {
			info.ID = id
		}
		if info.Title == "" {
			info.Title = strings.TrimPrefix(e.Name(), strconv.FormatInt(id, 10)+"_")
		}
		chapters := library.ScanComic(dir, info)
		pages := 0
		for _, ch := range chapters {
			pages += len(ch.Pages)
		}
		if pages == 0 {
			continue
		}
		coverPath := filepath.Join(dir, "cover.jpg")
		if st, err := os.Stat(coverPath); err != nil || st.Size() == 0 {
			coverPath = ""
		}
		status := "complete"
		if existing, err := a.Library.Get(id); err == nil && existing.Status == "partial" {
			status = "partial"
		}
		when := info.DownloadTime
		if when == "" {
			when = time.Now().Format(time.RFC3339)
		}
		if err := a.Library.Upsert(library.Comic{
			ID: id, Title: info.Title, Author: info.Author, Tags: info.Tags,
			Description: info.Description, Favorites: info.Favorites, Pages: pages,
			CoverPath: coverPath, Dir: dir, DownloadTime: when,
			FileSize: library.DirSize(dir), Status: status, Page: 1,
		}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func (a *App) RecentSearches() ([]string, error) { return a.Library.RecentSearches(8) }

func (a *App) CoverFile(ctx context.Context, id int64) (string, error) {
	if c, err := a.Library.Get(id); err == nil && c.CoverPath != "" {
		if st, err := os.Stat(c.CoverPath); err == nil && st.Size() > 0 {
			return c.CoverPath, nil
		}
	}
	return a.Covers.File(ctx, id)
}

func (a *App) CacheStatus() (int64, error) {
	return a.Covers.Size(), nil
}

func (a *App) ClearCache() (int64, error) {
	return a.Covers.Clear()
}

func newToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// Version is the product version reported by the engine.
func Version() string { return version.Current }

// ErrClosed is reserved for a future graceful shutdown.
var ErrClosed = errors.New("engine closed")
