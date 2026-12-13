-- +goose Up
ALTER TABLE wishes
    ADD COLUMN image_400 BYTEA,
    ADD COLUMN image_800 BYTEA,
    ADD COLUMN image_1600 BYTEA;
CREATE INDEX wishes_pending_images ON wishes(id) WHERE image_400 IS NULL;

-- +goose Down
DROP INDEX wishes_pending_images;
ALTER TABLE wishes
    DROP COLUMN image_400,
    DROP COLUMN image_800,
    DROP COLUMN image_1600;
