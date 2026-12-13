package web

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImageRevalidationAndOfflineCopy(t *testing.T) {
	db, app := testApp(t)
	ctx := t.Context()
	child, err := db.CreateChild(ctx, "Ella")
	if err != nil {
		t.Fatal(err)
	}
	list, err := db.CreateWishlist(ctx, child.ID, "Jul")
	if err != nil {
		t.Fatal(err)
	}
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 16, 12))); err != nil {
		t.Fatal(err)
	}
	wish, err := db.CreateWish(ctx, list.ID, "<script>", "Bok", "image/png", photo.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err = db.MarkBought(ctx, list.ID, wish.ID, "Anna"); err != nil {
		t.Fatal(err)
	}
	if err = db.SetFamilyVisible(ctx, list.ID, true); err != nil {
		t.Fatal(err)
	}
	token, err := db.FamilyShareID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path, etag string, code int) (http.Header, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != code {
			t.Fatalf("%s returned %d, want %d", path, res.StatusCode, code)
		}
		return res.Header, readBody(t, res)
	}
	path := "/images/" + wish.ID + "?v=0&w=400"
	family := "/family/" + token + "/lists/" + list.ID + path
	for _, url := range []string{path, "/" + list.ShareID + path, family} {
		hdr, body := get(url, "", 200)
		tag := hdr.Get("ETag")
		if len(body) == 0 || tag == "" || hdr.Get("Cache-Control") != "private, no-cache" || hdr.Get("Content-Type") != "image/webp" {
			t.Fatalf("missing thumbnail or cache policy: %v", hdr)
		}
		if _, body = get(url, tag, 304); body != "" {
			t.Fatal("304 response included image data")
		}
		get(strings.Replace(url, "w=400", "w=800", 1), tag, 200)
	}
	hdr, _ := get(family, "", 200)
	if err = db.SetFamilyVisible(ctx, list.ID, false); err != nil {
		t.Fatal(err)
	}
	get(family, hdr.Get("ETag"), 404)
	if _, err = db.UpdateWish(ctx, list.ID, wish.ID, wish.Title, wish.Description, "image/png", photo.Bytes()); err != nil {
		t.Fatal(err)
	}
	updated, _ := get(path, hdr.Get("ETag"), 200)
	if updated.Get("ETag") == hdr.Get("ETag") {
		t.Fatal("replacement image needs new validator")
	}
	hdr, body := get("/lists/"+list.ID+"/offline", "", 200)
	if !strings.HasPrefix(hdr.Get("Content-Disposition"), "attachment") || !strings.Contains(body, "data:image/webp;base64,") || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("expected a standalone download with escaped title and thumbnail")
	}
	for _, secret := range []string{"Anna", list.ShareID, token, "<script>"} {
		if strings.Contains(body, secret) {
			t.Fatal("unexpected private or executable content in offline file")
		}
	}
}

func TestStaticCachingAndCompression(t *testing.T) {
	_, app := testApp(t)
	for _, path := range []string{"/", assetURL("app.css"), assetURL("htmx.min.js"), "/static/app.css?v=stale"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.Header.Get("Content-Encoding") != "gzip" {
			t.Errorf("missing gzip for %s", path)
		}
		immutable := strings.Contains(res.Header.Get("Cache-Control"), "immutable")
		if immutable != (path == assetURL("app.css") || path == assetURL("htmx.min.js")) {
			t.Errorf("incorrect caching for %s", path)
		}
	}
}

func TestComparisonPreloadsNextImages(t *testing.T) {
	db, app := testApp(t)
	ctx := t.Context()
	child, err := db.CreateChild(ctx, "Ella")
	if err != nil {
		t.Fatal(err)
	}
	list, err := db.CreateWishlist(ctx, child.ID, "Jul")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, title := range []string{"A", "B", "C", "D", "E"} {
		w, err := db.CreateWish(ctx, list.ID, title, "", "image/png", []byte{1})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, w.ID)
	}
	for mode, want := range map[string][]string{"": {ids[2]}, "?focus=" + ids[4]: {ids[1], ids[3]}, "?upload=" + ids[4]: {ids[1], ids[3]}} {
		res, err := app.Test(httptest.NewRequest(http.MethodGet, "/lists/"+list.ID+mode, nil))
		if err != nil {
			t.Fatal(err)
		}
		body := readBody(t, res)
		if strings.Count(body, `fetchpriority="low"`) != len(want) {
			t.Errorf("wrong number of predicted images for %q", mode)
		}
		for _, id := range want {
			if !strings.Contains(body, `fetchpriority="low" src="/images/`+id+`?v=0&amp;w=800"`) {
				t.Errorf("missing predicted comparison image for %q", mode)
			}
		}
	}
}
