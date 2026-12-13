package store

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"testing"
	"time"

	"golang.org/x/image/webp"
)

func TestImageVariants(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) { checkImageVariants(t, openMemoryStore(t)) })
	t.Run("PostgreSQL", func(t *testing.T) { checkImageVariants(t, openTestStore(t, postgresTestURL(t))) })
}

func checkImageVariants(t *testing.T, s *Store) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	list := createList(t, s, "Alex", "Jul")
	legacy := createWish(t, s, list.ID, "Legacy")
	if typ, b, err := s.ImageVariant(ctx, legacy.ID, 400); err != nil || typ != "image/png" || string(b) != "picture" {
		t.Fatalf("legacy fallback = %s, %q, %v", typ, b, err)
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewNRGBA(image.Rect(0, 0, 1800, 900))); err != nil {
		t.Fatal(err)
	}
	wish, err := s.CreateWish(ctx, list.ID, "Wish", "", "image/png", raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{400, 800, 1600} {
		typ, data, err := s.ImageVariant(ctx, wish.ID, size)
		if err != nil || typ != "image/webp" {
			t.Fatalf("variant %d = %s, %v", size, typ, err)
		}
		cfg, err := webp.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != size || cfg.Height != size/2 {
			t.Fatalf("variant %d = %+v, %v", size, cfg, err)
		}
	}
	if _, _, err := s.ImageVariant(ctx, wish.ID, 401); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unexpected width: %v", err)
	}
	if typ, b, err := s.Image(ctx, wish.ID); err != nil || typ != "image/png" || !bytes.Equal(b, raw.Bytes()) {
		t.Fatal("original changed")
	}
	raw.Reset()
	if err := png.Encode(&raw, image.NewNRGBA(image.Rect(0, 0, 8, 20))); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateWish(ctx, list.ID, wish.ID, "Wish", "", "image/png", raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if n, err := s.ImageRevision(ctx, wish.ID); err != nil || n != 1 {
		t.Fatalf("revision = %d, %v", n, err)
	}
	done := make(chan error, 1)
	go func() { done <- s.BackfillImages(ctx) }()
	for {
		var data []byte
		if err := s.queryRowContext(ctx, "SELECT image_1600 FROM wishes WHERE id = ?", wish.ID).Scan(&data); err != nil {
			t.Fatal(err)
		}
		if len(data) > 0 {
			cfg, err := webp.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != 8 || cfg.Height != 20 {
				t.Fatalf("replacement = %+v, %v", cfg, err)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("worker stopped: %v", err)
	}
}
