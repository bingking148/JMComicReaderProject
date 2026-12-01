package download

import (
	"context"
	"testing"
	"time"

	"github.com/bingking148/JMComicReaderProject/engine/internal/jm"
	"github.com/bingking148/JMComicReaderProject/engine/internal/library"
)

type gateCatalog struct {
	started chan int64
}

func (g *gateCatalog) Search(context.Context, string, int) (jm.SearchResult, error) {
	return jm.SearchResult{}, nil
}
func (g *gateCatalog) SearchOrdered(context.Context, string, int, string, string) (jm.SearchResult, error) {
	return jm.SearchResult{}, nil
}
func (g *gateCatalog) Browse(context.Context, int, string, string, string) (jm.SearchResult, error) {
	return jm.SearchResult{}, nil
}
func (g *gateCatalog) Album(ctx context.Context, id int64) (jm.Album, error) {
	select {
	case g.started <- id:
	case <-ctx.Done():
		return jm.Album{}, ctx.Err()
	}
	<-ctx.Done()
	return jm.Album{}, ctx.Err()
}
func (g *gateCatalog) Chapter(context.Context, int64) (jm.ChapterDetail, error) {
	return jm.ChapterDetail{}, nil
}
func (g *gateCatalog) ScrambleID(context.Context, int64) (int, error) { return 0, nil }
func (g *gateCatalog) FetchImage(context.Context, int64, string) ([]byte, error) {
	return nil, context.Canceled
}
func (g *gateCatalog) FetchCover(context.Context, int64) ([]byte, error) { return nil, nil }

func TestReorderAndWifiHold(t *testing.T) {
	store, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cat := &gateCatalog{started: make(chan int64, 1)}
	mgr := New(t.TempDir(), cat, store, func() int { return 1 })
	mgr.Enqueue(1, "一")
	mgr.Enqueue(2, "二")
	mgr.Enqueue(3, "三")
	select {
	case id := <-cat.started:
		if id != 1 {
			t.Fatalf("started %d", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("queue did not start")
	}
	mgr.Reorder([]int64{3, 2, 1})
	list := mgr.List()
	if len(list) != 3 || list[0].AlbumID != 3 || list[1].AlbumID != 2 || list[2].AlbumID != 1 {
		t.Fatalf("order %+v", list)
	}
	mgr.SetPolicy(true, false)
	deadline := time.Now().Add(2 * time.Second)
	held := false
	for time.Now().Before(deadline) {
		ok := true
		for _, job := range mgr.List() {
			if job.Status != "held" {
				ok = false
			}
		}
		if ok && len(mgr.List()) == 3 {
			held = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !held {
		t.Fatalf("not held: %+v", mgr.List())
	}
	mgr.SetPolicy(true, true)
	resumed := false
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, job := range mgr.List() {
			if job.AlbumID == 3 && (job.Status == "running" || job.Status == "queued") {
				resumed = true
			}
		}
		if resumed {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !resumed {
		t.Fatalf("wifi return did not resume %+v", mgr.List())
	}
	mgr.PauseAll()
}
