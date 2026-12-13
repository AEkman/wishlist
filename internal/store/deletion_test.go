package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestUndoDeletion(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { testUndoDeletion(t, filepath.Join(t.TempDir(), "undo.db")) })
	t.Run("postgres", func(t *testing.T) { testUndoDeletion(t, postgresTestURL(t)) })
}

func testUndoDeletion(t *testing.T, dsn string) {
	s := openTestStore(t, dsn)
	ctx := t.Context()
	list := createList(t, s, "Alex", "Jul")
	first := createWish(t, s, list.ID, "Bok")
	w := createWish(t, s, list.ID, "Boll")
	last := createWish(t, s, list.ID, "Tåg")
	if err := s.MarkBought(ctx, list.ID, w.ID, "Anna"); err != nil {
		t.Fatal(err)
	}
	want, err := s.UpdateWish(ctx, list.ID, w.ID, "Boll", "Röd", "image/png", []byte("updated"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWish(ctx, list.ID, w.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openTestStore(t, dsn)
	d, err := s.RecentDeletion(ctx, list.ID)
	if err != nil || d.Token == "" || d.Title != w.Title {
		t.Fatalf("missing deletion: %+v, %v", d, err)
	}
	if err := s.UndoDeleteWish(ctx, list.ID, d.Token); err != nil {
		t.Fatal(err)
	}
	got, err := s.Wishes(ctx, list.ID)
	if err != nil || len(got) != 3 || got[0] != first || got[1] != want || got[2] != last {
		t.Fatalf("restored wishes = %+v, %v", got, err)
	}
	media, image, err := s.Image(ctx, w.ID)
	if err != nil || media != "image/png" || string(image) != "updated" {
		t.Fatalf("restored image = %s %s, %v", media, image, err)
	}
	if err := s.DeleteWish(ctx, list.ID, w.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.UndoDeleteWish(ctx, list.ID, d.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("replayed undo = %v", err)
	}
}

func TestUndoDeletionExpiry(t *testing.T) {
	s := openMemoryStore(t)
	ctx := t.Context()
	list := createList(t, s, "Alex", "Jul")
	for _, name := range []string{"Bil", "Cykel"} {
		w := createWish(t, s, list.ID, name)
		if err := s.DeleteWish(ctx, list.ID, w.ID); err != nil {
			t.Fatal(err)
		}
	}
	d, err := s.RecentDeletion(ctx, list.ID)
	if err != nil || d.Title != "Cykel" {
		t.Fatalf("latest deletion = %+v, %v", d, err)
	}
	if _, err := s.execContext(ctx, "UPDATE deleted_wishes SET expires_at = 0"); err != nil {
		t.Fatal(err)
	}
	if err := s.UndoDeleteWish(ctx, list.ID, d.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired undo = %v", err)
	}
	if d, err := s.RecentDeletion(ctx, list.ID); err != nil || d.Token != "" {
		t.Fatalf("expired deletion visible: %+v, %v", d, err)
	}
	if err := s.PurgeDeletedWishes(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.queryRowContext(ctx, "SELECT COUNT(*) FROM deleted_wishes").Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired rows = %d, %v", count, err)
	}
}
