package library

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// clock is the time source for reading history. Tests replace it.
var clock = time.Now

// UseClock swaps the clock for the duration of a test.
func UseClock(now func() time.Time) func() {
	prev := clock
	clock = now
	return func() { clock = prev }
}

// HistoryEntry is one book's most recent reading position.
type HistoryEntry struct {
	AlbumID   int64   `json:"albumId"`
	Title     string  `json:"title"`
	Author    string  `json:"author,omitempty"`
	ChapterID string  `json:"chapterId"`
	Page      int     `json:"page"`
	Offset    float64 `json:"offset"`
	OpenedAt  string  `json:"openedAt"`
	Finished  bool    `json:"finished"`
	CoverPath string  `json:"coverPath,omitempty"`
}

// Stats summarizes reading inside a rolling window and across the whole library.
type Stats struct {
	Finished       int `json:"finished"`
	PagesRead      int `json:"pagesRead"`
	Seconds        int `json:"seconds"`
	Opened         int `json:"opened"`
	WindowDays     int `json:"windowDays"`
	WindowPages    int `json:"windowPages"`
	WindowSeconds  int `json:"windowSeconds"`
	WindowFinished int `json:"windowFinished"`
}

// TagCount is one local tag and how many books carry it.
type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// Collection is a reader-made shelf.
type Collection struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	AlbumIDs []int64 `json:"albumIds"`
}

// UpdateReport is the difference between a local book and the remote chapter list.
type UpdateReport struct {
	AlbumID        int64    `json:"albumId"`
	Title          string   `json:"title"`
	LocalChapters  int      `json:"localChapters"`
	RemoteChapters int      `json:"remoteChapters"`
	NewChapters    []string `json:"newChapters"`
	MissingPages   int      `json:"missingPages"`
	HasUpdate      bool     `json:"hasUpdate"`
	Error          string   `json:"error,omitempty"`
}

// ChapterSnap is the remote chapter shape used by DiffChapters.
type ChapterSnap struct {
	ID    int64
	Name  string
	Pages int
}

// QueueBatch is the result of adding several albums to the download queue.
type QueueBatch struct {
	Items   []Job   `json:"items"`
	Skipped []int64 `json:"skipped"`
}

func (s *Store) ensureQueuePos() error {
	rows, err := s.db.Query(`PRAGMA table_info(jobs)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "queue_pos" {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE jobs ADD COLUMN queue_pos INTEGER NOT NULL DEFAULT 0`)
	return err
}

func (s *Store) backfillHistory() error {
	_, err := s.db.Exec(`INSERT INTO reading_history (jm_id, title, chapter_id, page, scroll_offset, opened_at, finished)
		SELECT jm_id, title, COALESCE(chapter_id, ''), CASE WHEN page < 1 THEN 1 ELSE page END, scroll_offset, last_read_time, 0
		FROM comics
		WHERE last_read_time IS NOT NULL AND last_read_time != ''
		  AND jm_id NOT IN (SELECT jm_id FROM reading_history)`)
	return err
}

func (s *Store) forgetMetaLocked(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM reading_history WHERE jm_id=?`, id); err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM local_tags WHERE jm_id=?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM collection_items WHERE jm_id=?`, id)
	return err
}

func (s *Store) attachLocked(list []Comic) error {
	if len(list) == 0 {
		return nil
	}
	tags := map[int64][]string{}
	rows, err := s.db.Query(`SELECT jm_id, tag FROM local_tags ORDER BY tag`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var tag string
		if err := rows.Scan(&id, &tag); err != nil {
			rows.Close()
			return err
		}
		tags[id] = append(tags[id], tag)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	names := map[int64][]string{}
	rows, err = s.db.Query(`SELECT ci.jm_id, c.name
		FROM collection_items ci JOIN collections c ON c.id = ci.collection_id
		ORDER BY c.name`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return err
		}
		names[id] = append(names[id], name)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	finished := map[int64]bool{}
	rows, err = s.db.Query(`SELECT jm_id FROM reading_history WHERE finished = 1`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		finished[id] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for i := range list {
		list[i].LocalTags = tags[list[i].ID]
		list[i].Collections = names[list[i].ID]
		list[i].Finished = finished[list[i].ID]
	}
	return nil
}

func (s *Store) saveProgressLocked(id int64, p Progress) error {
	if p.Page < 1 {
		p.Page = 1
	}
	var title, prevChapter string
	var prevPage int
	err := s.db.QueryRow(`SELECT title, COALESCE(chapter_id, ''), page FROM comics WHERE jm_id=?`, id).
		Scan(&title, &prevChapter, &prevPage)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("书架里没有这本漫画")
		}
		return err
	}
	var wasFinished int
	var lastTick sql.NullString
	_ = s.db.QueryRow(`SELECT finished, last_tick FROM reading_history WHERE jm_id=?`, id).Scan(&wasFinished, &lastTick)

	now := clock()
	stamp := now.Format(time.RFC3339)
	res, err := s.db.Exec(`UPDATE comics SET chapter_id=?, page=?, scroll_offset=?, last_read_time=? WHERE jm_id=?`,
		p.ChapterID, p.Page, p.Offset, stamp, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("书架里没有这本漫画")
	}
	pages := advancedPages(prevChapter, prevPage, p.ChapterID, p.Page)
	seconds := 0
	if lastTick.Valid && lastTick.String != "" {
		if tick, err := time.Parse(time.RFC3339, lastTick.String); err == nil {
			delta := now.Sub(tick)
			if delta >= time.Second && delta <= 180*time.Second {
				seconds = int(delta.Seconds())
			}
		}
	}
	finished := wasFinished
	dayFinished := 0
	if p.Finished {
		if wasFinished == 0 {
			dayFinished = 1
		}
		finished = 1
	}
	if _, err := s.db.Exec(`INSERT INTO reading_history (
			jm_id, title, chapter_id, page, scroll_offset, opened_at, finished, last_tick
		) VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(jm_id) DO UPDATE SET
			title=excluded.title,
			chapter_id=excluded.chapter_id,
			page=excluded.page,
			scroll_offset=excluded.scroll_offset,
			opened_at=excluded.opened_at,
			finished=excluded.finished,
			last_tick=excluded.last_tick`,
		id, title, p.ChapterID, p.Page, p.Offset, stamp, finished, stamp); err != nil {
		return err
	}
	if pages == 0 && seconds == 0 && dayFinished == 0 {
		return nil
	}
	day := now.Format("2006-01-02")
	_, err = s.db.Exec(`INSERT INTO reading_days (day, pages, seconds, finished) VALUES (?,?,?,?)
		ON CONFLICT(day) DO UPDATE SET
			pages = reading_days.pages + excluded.pages,
			seconds = reading_days.seconds + excluded.seconds,
			finished = reading_days.finished + excluded.finished`,
		day, pages, seconds, dayFinished)
	return err
}

// TouchReading records that a book was opened without counting pages.
func (s *Store) TouchReading(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var title, chapter string
	var page int
	var offset float64
	err := s.db.QueryRow(`SELECT title, COALESCE(chapter_id, ''), page, scroll_offset FROM comics WHERE jm_id=?`, id).
		Scan(&title, &chapter, &page, &offset)
	if err != nil {
		return err
	}
	if page < 1 {
		page = 1
	}
	now := clock().Format(time.RFC3339)
	_, err = s.db.Exec(`INSERT INTO reading_history (
			jm_id, title, chapter_id, page, scroll_offset, opened_at, finished, last_tick
		) VALUES (?,?,?,?,?,?,0,?)
		ON CONFLICT(jm_id) DO UPDATE SET
			title=excluded.title,
			opened_at=excluded.opened_at,
			last_tick=excluded.last_tick`,
		id, title, chapter, page, offset, now, now)
	return err
}

func (s *Store) ReadingHistory(limit int) ([]HistoryEntry, error) {
	if limit <= 0 {
		limit = 40
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT h.jm_id, COALESCE(NULLIF(c.title, ''), h.title, ''), COALESCE(c.author, ''),
			COALESCE(h.chapter_id, ''), h.page, h.scroll_offset, COALESCE(h.opened_at, ''), h.finished,
			COALESCE(c.cover_path, '')
		FROM reading_history h
		LEFT JOIN comics c ON c.jm_id = h.jm_id
		ORDER BY h.opened_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanHistory(rows)
}

func (s *Store) ContinueReading() (HistoryEntry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT h.jm_id, COALESCE(NULLIF(c.title, ''), h.title, ''), COALESCE(c.author, ''),
			COALESCE(h.chapter_id, ''), h.page, h.scroll_offset, COALESCE(h.opened_at, ''), h.finished,
			COALESCE(c.cover_path, '')
		FROM reading_history h
		JOIN comics c ON c.jm_id = h.jm_id
		WHERE h.finished = 0 AND c.comic_dir != ''
		ORDER BY h.opened_at DESC
		LIMIT 1`)
	if err != nil {
		return HistoryEntry{}, false, err
	}
	defer rows.Close()
	items, err := scanHistory(rows)
	if err != nil || len(items) == 0 {
		return HistoryEntry{}, false, err
	}
	return items[0], true, nil
}

func scanHistory(rows *sql.Rows) ([]HistoryEntry, error) {
	var out []HistoryEntry
	for rows.Next() {
		var item HistoryEntry
		var finished int
		if err := rows.Scan(&item.AlbumID, &item.Title, &item.Author, &item.ChapterID, &item.Page, &item.Offset, &item.OpenedAt, &finished, &item.CoverPath); err != nil {
			return nil, err
		}
		item.Finished = finished == 1
		if item.Page < 1 {
			item.Page = 1
		}
		out = append(out, item)
	}
	if out == nil {
		out = []HistoryEntry{}
	}
	return out, rows.Err()
}

func (s *Store) Stats(windowDays int) (Stats, error) {
	if windowDays <= 0 {
		windowDays = 7
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var stats Stats
	stats.WindowDays = windowDays
	if err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(finished), 0) FROM reading_history`).Scan(&stats.Opened, &stats.Finished); err != nil {
		return Stats{}, err
	}
	if err := s.db.QueryRow(`SELECT COALESCE(SUM(pages), 0), COALESCE(SUM(seconds), 0) FROM reading_days`).Scan(&stats.PagesRead, &stats.Seconds); err != nil {
		return Stats{}, err
	}
	since := clock().AddDate(0, 0, -(windowDays - 1)).Format("2006-01-02")
	if err := s.db.QueryRow(`SELECT COALESCE(SUM(pages), 0), COALESCE(SUM(seconds), 0), COALESCE(SUM(finished), 0)
		FROM reading_days WHERE day >= ?`, since).Scan(&stats.WindowPages, &stats.WindowSeconds, &stats.WindowFinished); err != nil {
		return Stats{}, err
	}
	return stats, nil
}

// SetLocalTags replaces the reader's tags on one book.
func (s *Store) SetLocalTags(id int64, tags []string) error {
	clean := normalizeTags(tags)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireComic(id); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM local_tags WHERE jm_id=?`, id); err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, tag := range clean {
		if _, err := tx.Exec(`INSERT INTO local_tags (jm_id, tag) VALUES (?, ?)`, id, tag); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListTagCounts() ([]TagCount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT tag, COUNT(*) FROM local_tags GROUP BY tag ORDER BY COUNT(*) DESC, tag`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TagCount
	for rows.Next() {
		var item TagCount
		if err := rows.Scan(&item.Tag, &item.Count); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if out == nil {
		out = []TagCount{}
	}
	return out, rows.Err()
}

func (s *Store) ListCollections() ([]Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, name FROM collections ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var out []Collection
	for rows.Next() {
		var item Collection
		if err := rows.Scan(&item.ID, &item.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		ids, err := s.collectionAlbums(out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].AlbumIDs = ids
	}
	if out == nil {
		out = []Collection{}
	}
	return out, nil
}

func (s *Store) collectionAlbums(id int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT jm_id FROM collection_items WHERE collection_id=? ORDER BY jm_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var album int64
		if err := rows.Scan(&album); err != nil {
			return nil, err
		}
		ids = append(ids, album)
	}
	if ids == nil {
		ids = []int64{}
	}
	return ids, rows.Err()
}

func (s *Store) CreateCollection(name string) (Collection, error) {
	name, ok := normalizeName(name, 24)
	if !ok {
		return Collection{}, errors.New("书架名称不正确")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := clock().Format(time.RFC3339)
	res, err := s.db.Exec(`INSERT INTO collections (name, created_at) VALUES (?, ?)
		ON CONFLICT(name) DO NOTHING`, name, now)
	if err != nil {
		return Collection{}, err
	}
	id, _ := res.LastInsertId()
	if id == 0 {
		if err := s.db.QueryRow(`SELECT id FROM collections WHERE name=?`, name).Scan(&id); err != nil {
			return Collection{}, err
		}
	}
	ids, err := s.collectionAlbums(id)
	if err != nil {
		return Collection{}, err
	}
	return Collection{ID: id, Name: name, AlbumIDs: ids}, nil
}

func (s *Store) RenameCollection(id int64, name string) error {
	name, ok := normalizeName(name, 24)
	if !ok {
		return errors.New("书架名称不正确")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`UPDATE collections SET name=? WHERE id=?`, name, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("没有这个书架")
	}
	return nil
}

func (s *Store) DeleteCollection(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec(`DELETE FROM collection_items WHERE collection_id=?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM collections WHERE id=?`, id)
	return err
}

func (s *Store) AddToCollection(id, album int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireComic(album); err != nil {
		return err
	}
	var name string
	if err := s.db.QueryRow(`SELECT name FROM collections WHERE id=?`, id).Scan(&name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("没有这个书架")
		}
		return err
	}
	_, err := s.db.Exec(`INSERT INTO collection_items (collection_id, jm_id) VALUES (?, ?)
		ON CONFLICT(collection_id, jm_id) DO NOTHING`, id, album)
	return err
}

func (s *Store) RemoveFromCollection(id, album int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM collection_items WHERE collection_id=? AND jm_id=?`, id, album)
	return err
}

func (s *Store) requireComic(id int64) error {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM comics WHERE jm_id=?`, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return errors.New("书架里没有这本漫画")
	}
	return nil
}

// MergeTransfer applies one book received from another device.
// Existing pages stay; a newer reading position replaces the local one.
func (s *Store) MergeTransfer(c Comic, entry HistoryEntry, collectionNames []string, days []DayStat) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var existing int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM comics WHERE jm_id=?`, c.ID).Scan(&existing); err != nil {
		return false, err
	}
	added := existing == 0
	if added {
		if c.Page < 1 {
			c.Page = 1
		}
		if c.Status == "" {
			c.Status = "partial"
		}
		if err := s.upsertLocked(c); err != nil {
			return false, err
		}
	} else if entry.OpenedAt != "" {
		var local string
		_ = s.db.QueryRow(`SELECT COALESCE(last_read_time, '') FROM comics WHERE jm_id=?`, c.ID).Scan(&local)
		if local == "" || entry.OpenedAt > local {
			page := entry.Page
			if page < 1 {
				page = 1
			}
			if _, err := s.db.Exec(`UPDATE comics SET chapter_id=?, page=?, scroll_offset=?, last_read_time=? WHERE jm_id=?`,
				entry.ChapterID, page, entry.Offset, entry.OpenedAt, c.ID); err != nil {
				return false, err
			}
		}
	}
	if len(c.LocalTags) > 0 {
		for _, tag := range normalizeTags(c.LocalTags) {
			if _, err := s.db.Exec(`INSERT INTO local_tags (jm_id, tag) VALUES (?, ?) ON CONFLICT DO NOTHING`, c.ID, tag); err != nil {
				return false, err
			}
		}
	}
	if entry.AlbumID != 0 && entry.OpenedAt != "" {
		finished := 0
		if entry.Finished {
			finished = 1
		}
		if _, err := s.db.Exec(`INSERT INTO reading_history (
				jm_id, title, chapter_id, page, scroll_offset, opened_at, finished, last_tick
			) VALUES (?,?,?,?,?,?,?,?)
			ON CONFLICT(jm_id) DO UPDATE SET
				title=CASE WHEN excluded.opened_at > reading_history.opened_at THEN excluded.title ELSE reading_history.title END,
				chapter_id=CASE WHEN excluded.opened_at > reading_history.opened_at THEN excluded.chapter_id ELSE reading_history.chapter_id END,
				page=CASE WHEN excluded.opened_at > reading_history.opened_at THEN excluded.page ELSE reading_history.page END,
				scroll_offset=CASE WHEN excluded.opened_at > reading_history.opened_at THEN excluded.scroll_offset ELSE reading_history.scroll_offset END,
				opened_at=CASE WHEN excluded.opened_at > reading_history.opened_at THEN excluded.opened_at ELSE reading_history.opened_at END,
				finished=MAX(reading_history.finished, excluded.finished)`,
			c.ID, entry.Title, entry.ChapterID, entry.Page, entry.Offset, entry.OpenedAt, finished, entry.OpenedAt); err != nil {
			return false, err
		}
	}
	for _, name := range collectionNames {
		name, ok := normalizeName(name, 24)
		if !ok {
			continue
		}
		if _, err := s.db.Exec(`INSERT INTO collections (name, created_at) VALUES (?, ?) ON CONFLICT(name) DO NOTHING`, name, clock().Format(time.RFC3339)); err != nil {
			return false, err
		}
		var cid int64
		if err := s.db.QueryRow(`SELECT id FROM collections WHERE name=?`, name).Scan(&cid); err != nil {
			return false, err
		}
		if _, err := s.db.Exec(`INSERT INTO collection_items (collection_id, jm_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, cid, c.ID); err != nil {
			return false, err
		}
	}
	for _, day := range days {
		if len(day.Day) != 10 {
			continue
		}
		if _, err := s.db.Exec(`INSERT INTO reading_days (day, pages, seconds, finished) VALUES (?,?,?,?)
			ON CONFLICT(day) DO UPDATE SET
				pages=MAX(reading_days.pages, excluded.pages),
				seconds=MAX(reading_days.seconds, excluded.seconds),
				finished=MAX(reading_days.finished, excluded.finished)`,
			day.Day, day.Pages, day.Seconds, day.Finished); err != nil {
			return false, err
		}
	}
	return added, nil
}

func (s *Store) upsertLocked(c Comic) error {
	_, err := s.db.Exec(`INSERT INTO comics (
		jm_id, title, author, tags, description, favorites, pages, cover_path, comic_dir,
		download_time, last_read_time, file_size, status, chapter_id, page, scroll_offset
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(jm_id) DO UPDATE SET
		title=excluded.title,
		author=excluded.author,
		tags=excluded.tags,
		description=excluded.description,
		favorites=excluded.favorites,
		pages=excluded.pages,
		cover_path=CASE WHEN excluded.cover_path != '' THEN excluded.cover_path ELSE comics.cover_path END,
		comic_dir=excluded.comic_dir,
		download_time=excluded.download_time,
		file_size=excluded.file_size,
		status=excluded.status`,
		c.ID, c.Title, c.Author, strings.Join(c.Tags, "\n"), c.Description, c.Favorites, c.Pages,
		c.CoverPath, c.Dir, c.DownloadTime, nullIfEmpty(c.LastRead), c.FileSize, c.Status,
		c.ChapterID, c.Page, c.ScrollOffset)
	return err
}

// DayStat is one day's reading counters, used when two libraries are merged.
type DayStat struct {
	Day      string `json:"day"`
	Pages    int    `json:"pages"`
	Seconds  int    `json:"seconds"`
	Finished int    `json:"finished"`
}

// MergeDays keeps the larger counter for each day so a repeated transfer does not double the totals.
func (s *Store) MergeDays(days []DayStat) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, day := range days {
		if len(day.Day) != 10 {
			continue
		}
		if _, err := s.db.Exec(`INSERT INTO reading_days (day, pages, seconds, finished) VALUES (?,?,?,?)
			ON CONFLICT(day) DO UPDATE SET
				pages=MAX(reading_days.pages, excluded.pages),
				seconds=MAX(reading_days.seconds, excluded.seconds),
				finished=MAX(reading_days.finished, excluded.finished)`,
			day.Day, day.Pages, day.Seconds, day.Finished); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ReadingDays() ([]DayStat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT day, pages, seconds, finished FROM reading_days ORDER BY day`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DayStat
	for rows.Next() {
		var day DayStat
		if err := rows.Scan(&day.Day, &day.Pages, &day.Seconds, &day.Finished); err != nil {
			return nil, err
		}
		out = append(out, day)
	}
	if out == nil {
		out = []DayStat{}
	}
	return out, rows.Err()
}

func normalizeTags(tags []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, tag := range tags {
		tag, ok := normalizeName(tag, 16)
		if !ok || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
		if len(out) >= 12 {
			break
		}
	}
	return out
}

func normalizeName(name string, max int) (string, bool) {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\n", "")
	runes := []rune(name)
	if len(runes) == 0 {
		return "", false
	}
	if len(runes) > max {
		name = string(runes[:max])
	}
	return name, true
}

func advancedPages(prevChapter string, prevPage int, nextChapter string, nextPage int) int {
	if nextPage < 1 {
		nextPage = 1
	}
	if prevPage < 1 {
		prevPage = 1
	}
	if prevChapter == "" || prevChapter == nextChapter {
		delta := nextPage - prevPage
		if delta < 0 {
			return 0
		}
		if delta > 40 {
			return 40
		}
		return delta
	}
	if nextPage > 20 {
		return 20
	}
	return nextPage
}

// FilterLibrary keeps books that carry the requested local tag and collection name.
func FilterLibrary(items []Comic, tag, collection string) []Comic {
	tag = strings.TrimSpace(tag)
	collection = strings.TrimSpace(collection)
	if tag == "" && collection == "" {
		return items
	}
	var out []Comic
	for _, item := range items {
		if tag != "" && !hasText(item.LocalTags, tag) {
			continue
		}
		if collection != "" && !hasText(item.Collections, collection) {
			continue
		}
		out = append(out, item)
	}
	if out == nil {
		out = []Comic{}
	}
	return out
}

func hasText(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// SimilarBooks ranks library items that share tags with recently opened books.
func SimilarBooks(items []Comic, recent []int64, limit int) []Comic {
	if limit <= 0 {
		limit = 12
	}
	byID := map[int64]Comic{}
	for _, item := range items {
		byID[item.ID] = item
	}
	weight := map[string]int{}
	seenRecent := map[int64]bool{}
	used := 0
	for _, id := range recent {
		book, ok := byID[id]
		if !ok || seenRecent[id] {
			continue
		}
		seenRecent[id] = true
		for _, tag := range bookTags(book) {
			weight[tag]++
		}
		used++
		if used == 8 {
			break
		}
	}
	if len(weight) == 0 {
		return []Comic{}
	}
	skip := int64(0)
	if len(recent) > 0 {
		skip = recent[0]
	}
	type scored struct {
		book  Comic
		score int
		read  bool
	}
	var ranked []scored
	for _, item := range items {
		if item.ID == skip {
			continue
		}
		score := 0
		seen := map[string]bool{}
		for _, tag := range bookTags(item) {
			if seen[tag] {
				continue
			}
			seen[tag] = true
			score += weight[tag]
		}
		if score <= 0 {
			continue
		}
		ranked = append(ranked, scored{book: item, score: score, read: seenRecent[item.ID]})
	}
	// Higher overlap first. Unread books come before a book already in the recent list
	// when the overlap is the same.
	for i := 1; i < len(ranked); i++ {
		j := i
		for j > 0 && betterMatch(ranked[j].score, ranked[j].read, ranked[j].book.Title, ranked[j-1].score, ranked[j-1].read, ranked[j-1].book.Title) {
			ranked[j], ranked[j-1] = ranked[j-1], ranked[j]
			j--
		}
	}
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	out := make([]Comic, 0, len(ranked))
	for _, item := range ranked {
		out = append(out, item.book)
	}
	return out
}

func betterMatch(score int, read bool, title string, otherScore int, otherRead bool, otherTitle string) bool {
	if score != otherScore {
		return score > otherScore
	}
	if read != otherRead {
		return !read
	}
	return title < otherTitle
}

func bookTags(c Comic) []string {
	var out []string
	for _, tag := range append(append([]string{}, c.Tags...), c.LocalTags...) {
		tag = strings.TrimSpace(tag)
		if tag != "" {
			out = append(out, tag)
		}
	}
	return out
}

// DiffChapters reports chapters and pages the local copy does not have yet.
func DiffChapters(id int64, title string, local []DiskChapter, localPages map[int64]int, remote []ChapterSnap) UpdateReport {
	report := UpdateReport{
		AlbumID:        id,
		Title:          title,
		LocalChapters:  len(local),
		RemoteChapters: len(remote),
		NewChapters:    []string{},
	}
	have := map[int64]bool{}
	for _, ch := range local {
		have[ch.ID] = true
	}
	for _, ch := range remote {
		want := ch.Pages
		got := localPages[ch.ID]
		if !have[ch.ID] && got == 0 {
			name := ch.Name
			if name == "" {
				name = "新章节"
			}
			report.NewChapters = append(report.NewChapters, name)
			if want > 0 {
				report.MissingPages += want
			} else {
				report.MissingPages++
			}
			continue
		}
		if want > got {
			report.MissingPages += want - got
		}
	}
	report.HasUpdate = len(report.NewChapters) > 0 || report.MissingPages > 0
	return report
}
