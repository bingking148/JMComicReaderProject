package library

import (
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryStatsTagsAndShelves(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	restore := UseClock(func() time.Time { return base })
	defer restore()

	if err := store.Upsert(Comic{ID: 7, Title: "旧书", Author: "甲", Tags: []string{"校园"}, Dir: filepath.Join(dir, "comics", "7_旧书"), Status: "complete", Page: 1, DownloadTime: base.Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	if err := store.Upsert(Comic{
		ID: 8, Title: "新书", Author: "乙", Tags: []string{"校园", "全彩"},
		Dir: filepath.Join(dir, "comics", "8_新书"), Status: "complete", Page: 3, ChapterID: "2",
		LastRead: base.Add(-time.Hour).Format(time.RFC3339), DownloadTime: base.Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	store = reopened
	defer store.Close()

	history, err := store.ReadingHistory(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].AlbumID != 8 || history[0].Page != 3 {
		t.Fatalf("backfill %+v", history)
	}

	if err := store.SaveProgress(7, Progress{ChapterID: "1", Page: 4, Offset: 0}); err != nil {
		t.Fatal(err)
	}
	restore()
	restore = UseClock(func() time.Time { return base.Add(30 * time.Second) })
	if err := store.SaveProgress(7, Progress{ChapterID: "1", Page: 6, Offset: 0, Finished: true}); err != nil {
		t.Fatal(err)
	}
	stats, err := store.Stats(7)
	if err != nil {
		t.Fatal(err)
	}
	if stats.PagesRead != 5 || stats.Finished != 1 || stats.Seconds != 30 || stats.WindowFinished != 1 {
		t.Fatalf("stats %+v", stats)
	}
	entry, ok, err := store.ContinueReading()
	if err != nil || !ok || entry.AlbumID != 8 {
		t.Fatalf("continue %+v ok=%v err=%v", entry, ok, err)
	}

	if err := store.SetLocalTags(7, []string{" 想重读 ", "想重读", "深夜"}); err != nil {
		t.Fatal(err)
	}
	shelf, err := store.CreateCollection("想看")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AddToCollection(shelf.ID, 7); err != nil {
		t.Fatal(err)
	}
	items, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	filtered := FilterLibrary(items, "想重读", "想看")
	if len(filtered) != 1 || filtered[0].ID != 7 || !filtered[0].Finished {
		t.Fatalf("filter %+v", filtered)
	}
	similar := SimilarBooks(items, []int64{8, 7}, 5)
	if len(similar) != 1 || similar[0].ID != 7 {
		t.Fatalf("similar %+v", similar)
	}
}

func TestAdvancedPagesAndDiff(t *testing.T) {
	if got := advancedPages("1", 2, "1", 5); got != 3 {
		t.Fatalf("same chapter %d", got)
	}
	if got := advancedPages("1", 8, "1", 2); got != 0 {
		t.Fatalf("rewind %d", got)
	}
	if got := advancedPages("1", 10, "2", 1); got != 1 {
		t.Fatalf("next chapter %d", got)
	}
	report := DiffChapters(4, "连载", []DiskChapter{{ID: 1, Name: "一"}}, map[int64]int{1: 10}, []ChapterSnap{
		{ID: 1, Name: "一", Pages: 12},
		{ID: 2, Name: "二", Pages: 8},
	})
	if !report.HasUpdate || report.MissingPages != 10 || len(report.NewChapters) != 1 || report.NewChapters[0] != "二" {
		t.Fatalf("diff %+v", report)
	}
}

func TestMergeKeepsNewerProgress(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Upsert(Comic{ID: 3, Title: "本地", Page: 9, ChapterID: "1", LastRead: "2026-12-02T00:00:00Z", Status: "complete", Dir: "/tmp/x"}); err != nil {
		t.Fatal(err)
	}
	added, err := store.MergeTransfer(Comic{
		ID: 3, Title: "远端", LocalTags: []string{"收藏"}, Dir: "/tmp/y", Status: "complete", Page: 1,
	}, HistoryEntry{
		AlbumID: 3, Title: "远端", ChapterID: "1", Page: 2, OpenedAt: "2026-12-01T00:00:00Z",
	}, []string{"旅行"}, []DayStat{{Day: "2026-12-01", Pages: 4, Seconds: 10}})
	if err != nil || added {
		t.Fatalf("added=%v err=%v", added, err)
	}
	got, err := store.Get(3)
	if err != nil {
		t.Fatal(err)
	}
	if got.Page != 9 || len(got.LocalTags) != 1 || len(got.Collections) != 1 {
		t.Fatalf("merge kept %+v", got)
	}
}
