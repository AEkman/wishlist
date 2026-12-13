package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/disintegration/imaging"
	"github.com/gen2brain/webp"
)

func (s *Store) ImageRevision(ctx context.Context, wishID string) (int, error) {
	var revision int
	err := s.queryRowContext(ctx, "SELECT image_revision FROM wishes WHERE id = ?", wishID).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return revision, err
}

// ImageVariant only reads the requested column on a cache hit.
func (s *Store) ImageVariant(ctx context.Context, wishID string, width int) (string, []byte, error) {
	var column string
	switch width {
	case 400:
		column = "image_400"
	case 800:
		column = "image_800"
	case 1600:
		column = "image_1600"
	default:
		return "", nil, ErrInvalid
	}
	for {
		var pending bool
		var data []byte
		err := s.queryRowContext(ctx, "SELECT image_400 IS NULL, "+column+" FROM wishes WHERE id = ?", wishID).Scan(&pending, &data)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, ErrNotFound
		}
		if err != nil {
			return "", nil, err
		}
		if !pending {
			if len(data) == 0 {
				return s.Image(ctx, wishID)
			}
			return "image/webp", data, nil
		}
		if err := s.generateImages(ctx, wishID); err != nil {
			return "", nil, err
		}
	}
}

// One wake-up covers all pending writes. The database is the durable queue.
func (s *Store) wakeImages() {
	select {
	case s.imageWake <- struct{}{}:
	default:
	}
}

// BackfillImages processes existing images, then waits for uploads until cancellation.
func (s *Store) BackfillImages(ctx context.Context) error {
	for {
		var id string
		err := s.queryRowContext(ctx, "SELECT id FROM wishes WHERE image_400 IS NULL ORDER BY id LIMIT 1").Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-s.imageWake:
				continue
			}
		}
		if err != nil {
			return err
		}
		if err := s.generateImages(ctx, id); err != nil {
			return err
		}
	}
}

func (s *Store) generateImages(ctx context.Context, id string) error {
	// Serialize decoding so several simultaneous cache misses cannot exhaust memory.
	// Never hold the database connection while resizing.
	s.imageLock.Lock()
	defer s.imageLock.Unlock()
	var revision int
	var original []byte
	err := s.queryRowContext(ctx, "SELECT image_revision, image FROM wishes WHERE id = ? AND image_400 IS NULL", id).Scan(&revision, &original)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	variants, err := resizeImages(ctx, original)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// A legacy image may be undecodable. Remember to serve the original instead.
		variants[0] = []byte{}
	}
	_, err = s.execContext(ctx, `
		UPDATE wishes SET image_400 = ?, image_800 = ?, image_1600 = ?
		WHERE id = ? AND image_revision = ? AND image_400 IS NULL
	`, variants[0], variants[1], variants[2], id, revision)
	return err
}

func resizeImages(ctx context.Context, original []byte) ([3][]byte, error) {
	var variants [3][]byte
	cfg, _, err := image.DecodeConfig(bytes.NewReader(original))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 24_000_000/cfg.Height {
		return variants, ErrInvalid
	}
	src, err := imaging.Decode(bytes.NewReader(original), imaging.AutoOrientation(true))
	if err != nil {
		return variants, err
	}
	// Reduce the original once and use that result for the smaller previews.
	sizes := [...]int{400, 800, 1600}
	for i := len(sizes) - 1; i >= 0; i-- {
		size := sizes[i]
		if err := ctx.Err(); err != nil {
			return variants, err
		}
		if max(src.Bounds().Dx(), src.Bounds().Dy()) > size {
			src = imaging.Fit(src, size, size, imaging.Linear)
		} else if i+1 < len(sizes) {
			variants[i] = variants[i+1]
			continue
		}
		var buf bytes.Buffer
		if err := webp.Encode(&buf, src, webp.Options{Quality: 82, Method: 2}); err != nil {
			return [3][]byte{}, err
		}
		variants[i] = buf.Bytes()
	}
	return variants, nil
}
