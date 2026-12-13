package web

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// Only URLs with the current content hash are safe to cache indefinitely.
var assetVersions = func() map[string]string {
	versions := make(map[string]string)
	files, err := fs.Glob(assets, "static/*")
	if err != nil {
		panic(err)
	}
	for _, file := range files {
		data, err := assets.ReadFile(file)
		if err != nil {
			panic(err)
		}
		versions[strings.TrimPrefix(file, "static/")] = fmt.Sprintf("%.12x", sha256.Sum256(data))
	}
	return versions
}()

func assetURL(file string) string { return "/static/" + file + "?v=" + assetVersions[file] }

func unchanged(c fiber.Ctx, tag string) bool {
	c.Set("ETag", "W/"+tag)
	for entry := range strings.SplitSeq(c.Get("If-None-Match"), ",") {
		value := strings.TrimSpace(entry)
		if value == "*" || strings.TrimPrefix(value, "W/") == tag {
			c.Status(fiber.StatusNotModified)
			return true
		}
	}
	return false
}

func (s server) image(c fiber.Ctx) error {
	rev, err := s.db.ImageRevision(c.Context(), c.Params("wish"))
	if err != nil {
		return err
	}
	return s.sendImage(c, rev)
}

func (s server) sendImage(c fiber.Ctx, rev int) error {
	id := c.Params("wish")
	width := 0
	if size := c.Query("w"); size != "" {
		switch size {
		case "400", "800", "1600":
			width, _ = strconv.Atoi(size)
		default:
			return fiber.ErrBadRequest
		}
	}
	// Check the PIN or share scope and revision before reusing a cached photo.
	c.Set("Cache-Control", "private, no-cache")
	if unchanged(c, fmt.Sprintf(`"wish-%s-%d-%d"`, id, rev, width)) {
		return nil
	}
	var mediaType string
	var image []byte
	var err error
	if width == 0 {
		mediaType, image, err = s.db.Image(c.Context(), id)
	} else {
		mediaType, image, err = s.db.ImageVariant(c.Context(), id, width)
	}
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, mediaType)
	return c.Send(image)
}
