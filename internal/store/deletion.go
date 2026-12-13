package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const undoWindow = 5 * time.Minute

type Deletion struct {
	Token, Title string
}

func (s *Store) RecentDeletion(ctx context.Context, listID string) (Deletion, error) {
	var d Deletion
	err := s.queryRowContext(ctx, "SELECT token, title FROM deleted_wishes WHERE wishlist_id = ? AND expires_at > ?", listID, time.Now().Unix()).Scan(&d.Token, &d.Title)
	if errors.Is(err, sql.ErrNoRows) {
		return Deletion{}, nil
	}
	return d, err
}

func (s *Store) PurgeDeletedWishes(ctx context.Context) error {
	_, err := s.execContext(ctx, "DELETE FROM deleted_wishes WHERE expires_at <= ?", time.Now().Unix())
	return err
}

const savedWishColumns = "id, title, description, media_type, image, image_revision, position, buyer"

type savedWish struct {
	Wish
	mediaType string
	image     []byte
	position  int
}

func (w *savedWish) scan(row *sql.Row) error {
	err := row.Scan(&w.ID, &w.Title, &w.Description, &w.mediaType, &w.image, &w.ImageRevision, &w.position, &w.Buyer)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// DeleteWish keeps only the last deletion for each list. Use a fresh token
// so an old form cannot undo a later deletion of the same wish.
func (s *Store) DeleteWish(ctx context.Context, listID, wishID string) error {
	token, err := newID()
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockWishlist(ctx, tx, listID); err != nil {
		return err
	}
	var w savedWish
	if err := w.scan(tx.QueryRowContext(ctx, s.bind("DELETE FROM wishes WHERE wishlist_id = ? AND id = ? RETURNING "+savedWishColumns), listID, wishID)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.bind("DELETE FROM deleted_wishes WHERE wishlist_id = ?"), listID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.bind("INSERT INTO deleted_wishes (wishlist_id, token, expires_at, "+savedWishColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"),
		listID, token, time.Now().Add(undoWindow).Unix(), w.ID, w.Title, w.Description, w.mediaType, w.image, w.ImageRevision, w.position, w.Buyer); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.bind("UPDATE wishes SET position = position - 1 WHERE wishlist_id = ? AND position > ?"), listID, w.position); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UndoDeleteWish(ctx context.Context, listID, token string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockWishlist(ctx, tx, listID); err != nil {
		return err
	}
	var w savedWish
	if err := w.scan(tx.QueryRowContext(ctx, s.bind("DELETE FROM deleted_wishes WHERE wishlist_id = ? AND token = ? AND expires_at > ? RETURNING "+savedWishColumns), listID, token, time.Now().Unix())); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.bind("UPDATE wishes SET position = position + 1 WHERE wishlist_id = ? AND position >= ?"), listID, w.position); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.bind("INSERT INTO wishes (wishlist_id, "+savedWishColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)"),
		listID, w.ID, w.Title, w.Description, w.mediaType, w.image, w.ImageRevision, w.position, w.Buyer); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.wakeImages()
	return nil
}
