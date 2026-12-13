-- +goose Up
CREATE TABLE deleted_wishes (
    wishlist_id TEXT PRIMARY KEY REFERENCES wishlists(id) ON DELETE CASCADE,
    token TEXT NOT NULL,
    expires_at BIGINT NOT NULL,
    id TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    media_type TEXT NOT NULL,
    image BYTEA NOT NULL,
    image_revision INTEGER NOT NULL,
    position INTEGER NOT NULL,
    buyer TEXT NOT NULL
);

-- +goose Down
DROP TABLE deleted_wishes;
