package app

import (
	"context"
	"math/rand"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/bingking148/JMComicReaderProject/engine/internal/config"
	"github.com/bingking148/JMComicReaderProject/engine/internal/library"
	"github.com/bingking148/JMComicReaderProject/engine/internal/transfer"
	"github.com/bingking148/JMComicReaderProject/engine/internal/updatecheck"
	"github.com/bingking148/JMComicReaderProject/engine/internal/version"
)

func (a *App) ReadingHistory() ([]library.HistoryEntry, error) {
	return a.Library.ReadingHistory(40)
}

func (a *App) ContinueReading() (library.HistoryEntry, bool, error) {
	return a.Library.ContinueReading()
}

func (a *App) ReadingStats() (library.Stats, error) {
	return a.Library.Stats(7)
}

func (a *App) SetLocalTags(id int64, tags []string) error {
	if err := a.Library.SetLocalTags(id, tags); err != nil {
		return &StatusError{Code: 400, Msg: err.Error()}
	}
	return nil
}

func (a *App) ListTagCounts() ([]library.TagCount, error) {
	return a.Library.ListTagCounts()
}

func (a *App) ListCollections() ([]library.Collection, error) {
	return a.Library.ListCollections()
}

func (a *App) CreateCollection(name string) (library.Collection, error) {
	item, err := a.Library.CreateCollection(name)
	if err != nil {
		return library.Collection{}, &StatusError{Code: 400, Msg: err.Error()}
	}
	return item, nil
}

func (a *App) RenameCollection(id int64, name string) error {
	if err := a.Library.RenameCollection(id, name); err != nil {
		return &StatusError{Code: 400, Msg: err.Error()}
	}
	return nil
}

func (a *App) DeleteCollection(id int64) error {
	return a.Library.DeleteCollection(id)
}

func (a *App) AddToCollection(id, album int64) error {
	if err := a.Library.AddToCollection(id, album); err != nil {
		return &StatusError{Code: 400, Msg: err.Error()}
	}
	return nil
}

func (a *App) RemoveFromCollection(id, album int64) error {
	return a.Library.RemoveFromCollection(id, album)
}

func (a *App) ListLibraryFiltered(tag, collection string) ([]library.Comic, error) {
	items, err := a.ListLibrary()
	if err != nil {
		return nil, err
	}
	return library.FilterLibrary(items, tag, collection), nil
}

func (a *App) CheckUpdates(ctx context.Context, ids []int64) ([]library.UpdateReport, error) {
	if len(ids) == 0 {
		items, err := a.Library.List()
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			ids = append(ids, item.ID)
		}
	}
	seen := map[int64]bool{}
	var list []int64
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		list = append(list, id)
		if len(list) >= 80 {
			break
		}
	}
	reports := make([]library.UpdateReport, len(list))
	var fetches atomic.Int32
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, id := range list {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, id int64) {
			defer wg.Done()
			defer func() { <-sem }()
			reports[i] = a.oneUpdate(ctx, id, &fetches)
		}(i, id)
	}
	wg.Wait()
	if reports == nil {
		reports = []library.UpdateReport{}
	}
	return reports, nil
}

func (a *App) oneUpdate(ctx context.Context, id int64, fetches *atomic.Int32) library.UpdateReport {
	comic, err := a.Library.Get(id)
	title := ""
	if err == nil {
		title = comic.Title
	}
	if err != nil {
		return library.UpdateReport{AlbumID: id, Error: "书架里没有这本漫画"}
	}
	info := library.ReadInfo(comic.Dir)
	if info.Title != "" {
		title = info.Title
	}
	album, err := a.Catalog.Album(ctx, id)
	if err != nil {
		return library.UpdateReport{AlbumID: id, Title: title, Error: err.Error()}
	}
	if album.Title != "" {
		title = album.Title
	}
	counts := pageCounts(comic.Dir, info.Chapters)
	remote := make([]library.ChapterSnap, 0, len(album.Chapters))
	for _, ch := range album.Chapters {
		pages := ch.Pages
		if pages == 0 && fetches.Load() < 80 {
			fetches.Add(1)
			detail, err := a.Catalog.Chapter(ctx, ch.ID)
			if err == nil {
				pages = len(detail.Images)
			}
		}
		remote = append(remote, library.ChapterSnap{ID: ch.ID, Name: ch.Name, Pages: pages})
	}
	return library.DiffChapters(id, title, info.Chapters, counts, remote)
}

func pageCounts(dir string, chapters []library.DiskChapter) map[int64]int {
	counts := map[int64]int{}
	for _, ch := range library.ScanComic(dir, library.DiskInfo{Chapters: chapters, ID: 0}) {
		id, err := strconv.ParseInt(ch.ID, 10, 64)
		if err != nil {
			continue
		}
		counts[id] = len(ch.Pages)
	}
	return counts
}

// StartUpdate queues missing chapters and pages without deleting what is already on disk.
func (a *App) StartUpdate(id int64) (library.Job, error) {
	title := ""
	if c, err := a.Library.Get(id); err == nil {
		title = c.Title
	}
	return a.Downloads.Start(id, title, false), nil
}

func (a *App) EnqueueDownloads(ids []int64) (library.QueueBatch, error) {
	batch := library.QueueBatch{Items: []library.Job{}, Skipped: []int64{}}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if len(batch.Items)+len(batch.Skipped) >= 40 {
			break
		}
		if c, err := a.Library.Get(id); err == nil && c.Status == "complete" {
			batch.Skipped = append(batch.Skipped, id)
			continue
		}
		title := ""
		if c, err := a.Library.Get(id); err == nil {
			title = c.Title
		}
		batch.Items = append(batch.Items, a.Downloads.Enqueue(id, title))
	}
	return batch, nil
}

func (a *App) ReorderDownloads(ids []int64) error {
	a.Downloads.Reorder(ids)
	return nil
}

func (a *App) PauseAllDownloads() error {
	a.Downloads.PauseAll()
	return nil
}

func (a *App) ResumeAllDownloads() error {
	a.Downloads.ResumeAll()
	return nil
}

func (a *App) SetDownloadNetwork(wifiOnly, onWifi bool) error {
	a.netMu.Lock()
	a.onWifi = onWifi
	a.netMu.Unlock()
	a.Downloads.SetPolicy(wifiOnly, onWifi)
	return nil
}

func (a *App) RandomBook() (library.Comic, error) {
	items, err := a.ListLibrary()
	if err != nil {
		return library.Comic{}, err
	}
	if len(items) == 0 {
		return library.Comic{}, &StatusError{Code: 404, Msg: "书架是空的"}
	}
	return items[rand.Intn(len(items))], nil
}

func (a *App) SimilarBooks() ([]library.Comic, error) {
	items, err := a.ListLibrary()
	if err != nil {
		return nil, err
	}
	history, err := a.Library.ReadingHistory(8)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(history))
	for _, item := range history {
		ids = append(ids, item.AlbumID)
	}
	return library.SimilarBooks(items, ids, 12), nil
}

// SetUpdateSource points the release check at a chosen URL. Tests use a local server.
func (a *App) SetUpdateSource(rawURL string, client *http.Client) {
	a.releaseURL = rawURL
	a.releaseClient = client
	a.releasePinned = client != nil
}

func (a *App) updateClient() *http.Client {
	if a.releasePinned && a.releaseClient != nil {
		return a.releaseClient
	}
	return updatecheck.NewClient(config.EffectiveUpdateProxy(a.Config.Get().UpdateProxy))
}

func (a *App) CheckAppUpdate(ctx context.Context) (updatecheck.Info, error) {
	info, err := updatecheck.Fetch(ctx, a.updateClient(), a.releaseURL, version.Current)
	if err != nil {
		return updatecheck.Info{}, &StatusError{Code: 502, Msg: err.Error()}
	}
	return info, nil
}

// StartAppDownload fetches one release asset through the update proxy.
func (a *App) StartAppDownload(rawURL, name string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" || !updatecheck.AllowedAssetHost(parsed.Host) {
		return &StatusError{Code: 400, Msg: "只能下载这个仓库发布页上的安装包"}
	}
	a.dlMu.Lock()
	if a.dl.Running {
		a.dlMu.Unlock()
		return &StatusError{Code: 400, Msg: "正在下载安装包"}
	}
	a.dl = updatecheck.DownloadState{Running: true, Message: "正在下载"}
	a.dlMu.Unlock()
	client := a.updateClient()
	dir := filepath.Join(a.DataDir, "updates")
	go func() {
		saved, err := updatecheck.DownloadAsset(context.Background(), client, rawURL, dir, name)
		a.dlMu.Lock()
		defer a.dlMu.Unlock()
		a.dl = saved
		a.dl.Running = false
		a.dl.Finished = true
		if err != nil {
			a.dl.Error = err.Error()
			a.dl.Message = err.Error()
		}
	}()
	return nil
}

func (a *App) AppDownload() updatecheck.DownloadState {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	return a.dl
}

func (a *App) StartSync() (transfer.Offer, error) {
	return a.Sync.Start(version.Current)
}

func (a *App) StopSync() error {
	a.Sync.Stop()
	return nil
}

func (a *App) SyncStatus() transfer.Offer {
	return a.Sync.Status()
}

func (a *App) BeginPull(host string, port int, code string) error {
	if err := a.Sync.BeginPull(host, port, code); err != nil {
		return &StatusError{Code: 400, Msg: err.Error()}
	}
	return nil
}

func (a *App) PullState() transfer.PullStatus {
	return a.Sync.Pull()
}
