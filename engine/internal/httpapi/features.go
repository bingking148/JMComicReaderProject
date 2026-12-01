package httpapi

import (
	"net/http"
	"strconv"

	"github.com/bingking148/JMComicReaderProject/engine/internal/library"
)

func (s *server) readingHistory(w http.ResponseWriter, _ *http.Request) {
	items, err := s.b.ReadingHistory()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) readingContinue(w http.ResponseWriter, _ *http.Request) {
	item, ok, err := s.b.ContinueReading()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": item, "ok": ok})
}

func (s *server) readingStats(w http.ResponseWriter, _ *http.Request) {
	stats, err := s.b.ReadingStats()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *server) setTags(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Tags []string `json:"tags"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "标签格式不正确")
		return
	}
	if err := s.b.SetLocalTags(id, body.Tags); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) tags(w http.ResponseWriter, _ *http.Request) {
	items, err := s.b.ListTagCounts()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) collections(w http.ResponseWriter, _ *http.Request) {
	items, err := s.b.ListCollections()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) createCollection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "书架名称不正确")
		return
	}
	item, err := s.b.CreateCollection(body.Name)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *server) renameCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "书架名称不正确")
		return
	}
	if err := s.b.RenameCollection(id, body.Name); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) deleteCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.b.DeleteCollection(id); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) addCollectionItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		AlbumID int64 `json:"albumId"`
	}
	if err := readJSON(r, &body); err != nil || body.AlbumID <= 0 {
		writeError(w, http.StatusBadRequest, "缺少漫画编号")
		return
	}
	if err := s.b.AddToCollection(id, body.AlbumID); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) removeCollectionItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	album, err := strconv.ParseInt(r.PathValue("albumId"), 10, 64)
	if err != nil || album <= 0 {
		writeError(w, http.StatusBadRequest, "编号不正确")
		return
	}
	if err := s.b.RemoveFromCollection(id, album); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) checkUpdates(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "更新参数不正确")
		return
	}
	items, err := s.b.CheckUpdates(r.Context(), body.IDs)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) applyUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	job, err := s.b.StartUpdate(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *server) batchDownloads(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AlbumIDs []int64 `json:"albumIds"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "下载参数不正确")
		return
	}
	batch, err := s.b.EnqueueDownloads(body.AlbumIDs)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *server) reorderDownloads(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "队列顺序不正确")
		return
	}
	if err := s.b.ReorderDownloads(body.IDs); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": s.b.ListDownloads()})
}

func (s *server) pauseAll(w http.ResponseWriter, _ *http.Request) {
	if err := s.b.PauseAllDownloads(); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) resumeAll(w http.ResponseWriter, _ *http.Request) {
	if err := s.b.ResumeAllDownloads(); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) downloadNetwork(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WifiOnly bool `json:"wifiOnly"`
		OnWifi   bool `json:"onWifi"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "网络参数不正确")
		return
	}
	if err := s.b.SetDownloadNetwork(body.WifiOnly, body.OnWifi); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) randomBook(w http.ResponseWriter, _ *http.Request) {
	item, err := s.b.RandomBook()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *server) similarBooks(w http.ResponseWriter, _ *http.Request) {
	items, err := s.b.SimilarBooks()
	if err != nil {
		writeErr(w, err)
		return
	}
	if items == nil {
		items = []library.Comic{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) appUpdate(w http.ResponseWriter, r *http.Request) {
	info, err := s.b.CheckAppUpdate(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *server) appDownloadStart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL  string `json:"url"`
		Name string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil || body.URL == "" {
		writeError(w, http.StatusBadRequest, "安装包地址不正确")
		return
	}
	if err := s.b.StartAppDownload(body.URL, body.Name); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.b.AppDownload())
}

func (s *server) appDownloadStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.b.AppDownload())
}

func (s *server) syncStart(w http.ResponseWriter, _ *http.Request) {
	offer, err := s.b.StartSync()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, offer)
}

func (s *server) syncStop(w http.ResponseWriter, _ *http.Request) {
	if err := s.b.StopSync(); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) syncStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.b.SyncStatus())
}

func (s *server) syncPull(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Host string `json:"host"`
		Port int    `json:"port"`
		Code string `json:"code"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "接收参数不正确")
		return
	}
	if err := s.b.BeginPull(body.Host, body.Port, body.Code); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.b.PullState())
}

func (s *server) syncPullStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.b.PullState())
}
