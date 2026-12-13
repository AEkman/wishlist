package web

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestUploadFirstWishStoresImageAndOffersNoComparison(t *testing.T) {
	db, app := testApp(t)
	child, err := db.CreateChild(t.Context(), "Alex")
	if err != nil {
		t.Fatal(err)
	}
	list, err := db.CreateWishlist(t.Context(), child.ID, "Jul")
	if err != nil {
		t.Fatal(err)
	}
	path := "/lists/" + list.ID
	request := wishUploadRequest(t, path+"/wishes/new", func(file io.Writer) error {
		return png.Encode(file, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	})
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("upload returned %d, want 303", response.StatusCode)
	}
	response, err = app.Test(httptest.NewRequest(http.MethodGet, response.Header.Get("Location"), nil))
	if err != nil {
		t.Fatal(err)
	}
	view := readBody(t, response)
	if response.StatusCode != http.StatusOK || !strings.Contains(view, "LEGO") || strings.Contains(view, "Välj din favorit") {
		t.Fatalf("first wish returned %d, want a page showing LEGO without a comparison", response.StatusCode)
	}
	wishes, err := db.Wishes(t.Context(), list.ID)
	if err != nil || len(wishes) != 1 {
		t.Fatalf("stored wishes = %v, %v", wishes, err)
	}
	response, err = app.Test(httptest.NewRequest(http.MethodGet, "/images/"+wishes[0].ID, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("image returned %d with type %q", response.StatusCode, response.Header.Get("Content-Type"))
	}
	if _, err := png.Decode(response.Body); err != nil {
		t.Fatal(err)
	}
}

func TestUploadRejectsCorruptImage(t *testing.T) {
	db, app := testApp(t)
	child, err := db.CreateChild(t.Context(), "Alex")
	if err != nil {
		t.Fatal(err)
	}
	list, err := db.CreateWishlist(t.Context(), child.ID, "Jul")
	if err != nil {
		t.Fatal(err)
	}
	request := wishUploadRequest(t, "/lists/"+list.ID+"/wishes/new", func(file io.Writer) error {
		_, err := io.WriteString(file, "\x89PNG\r\n\x1a\nnot a PNG image")
		return err
	})
	res, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("corrupt image returned %d, want 400", res.StatusCode)
	}
	wishes, err := db.Wishes(t.Context(), list.ID)
	if err != nil || len(wishes) != 0 {
		t.Fatalf("stored wishes = %v, %v", wishes, err)
	}
}

func TestEditImageChangesItsURL(t *testing.T) {
	db, app := testApp(t)
	child, err := db.CreateChild(t.Context(), "Alex")
	if err != nil {
		t.Fatal(err)
	}
	list, err := db.CreateWishlist(t.Context(), child.ID, "Jul")
	if err != nil {
		t.Fatal(err)
	}
	var original bytes.Buffer
	if err := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	wish, err := db.CreateWish(t.Context(), list.ID, "LEGO", "", "image/png", original.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	path := "/lists/" + list.ID
	imageURL := func() string {
		t.Helper()
		res, err := app.Test(httptest.NewRequest(http.MethodGet, path+"/ranked", nil))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		doc, err := html.Parse(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		content := htmlNodes(doc, func(n *html.Node) bool { return htmlAttr(n, "id") == "content" })
		if len(content) != 1 {
			t.Fatal("page must contain one main content region")
		}
		images := htmlNodes(content[0], isElement("img"))
		if len(images) != 1 {
			t.Fatalf("ranked page has %d images, want one", len(images))
		}
		return htmlAttr(images[0], "src")
	}
	before := imageURL()
	request := wishUploadRequest(t, path+"/wishes/"+wish.ID+"/edit", func(file io.Writer) error {
		return png.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	})
	res, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("image edit returned %d, want 303", res.StatusCode)
	}
	if after := imageURL(); before == after {
		t.Fatalf("image URL stayed at %q after editing", after)
	}
}

func wishUploadRequest(t *testing.T, path string, writeImage func(io.Writer) error) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("title", "LEGO"); err != nil {
		t.Fatal(err)
	}
	file, err := form.CreateFormFile("image", "lego.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeImage(file); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, path, &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	return request
}

func TestDeleteWishFromRankedList(t *testing.T) {
	db, app := testApp(t)
	child, err := db.CreateChild(t.Context(), "Alex")
	if err != nil {
		t.Fatal(err)
	}
	list, err := db.CreateWishlist(t.Context(), child.ID, "Jul")
	if err != nil {
		t.Fatal(err)
	}
	var wishes []string
	for _, title := range []string{"Cykel", "LEGO", "Boll"} {
		wish, err := db.CreateWish(t.Context(), list.ID, title, "", "image/png", []byte{1})
		if err != nil {
			t.Fatal(err)
		}
		wishes = append(wishes, wish.ID)
	}
	rankedURL := "/lists/" + list.ID + "/ranked"
	sharedURL := "/" + list.ShareID
	deleteURL := "/lists/" + list.ID + "/wishes/" + wishes[1] + "/delete"
	request := func(method, path string, status int) *http.Response {
		t.Helper()
		res, err := app.Test(httptest.NewRequest(method, path, nil))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = res.Body.Close() })
		if res.StatusCode != status {
			t.Fatalf("%s %s returned %d, want %d", method, path, res.StatusCode, status)
		}
		return res
	}
	ranked := readBody(t, request(http.MethodGet, rankedURL, http.StatusOK))
	if !strings.Contains(ranked, `href="`+deleteURL+`"`) ||
		!strings.Contains(ranked, `href="`+sharedURL+`" hx-boost="false">Visa önskelistan`) {
		t.Fatal("ranked view must link to the delete confirmation and shared wishlist")
	}
	confirm := readBody(t, request(http.MethodGet, deleteURL, http.StatusOK))
	if !strings.Contains(confirm, `action="`+deleteURL+`" method="post"`) ||
		!strings.Contains(confirm, "<strong>LEGO</strong>") {
		t.Fatal("confirmation must name the wish and submit a POST")
	}
	request(http.MethodGet, "/images/"+wishes[1], http.StatusOK)
	res := request(http.MethodPost, deleteURL, http.StatusSeeOther)
	if res.Header.Get("Location") != rankedURL {
		t.Fatalf("delete redirects to %q, want %q", res.Header.Get("Location"), rankedURL)
	}
	request(http.MethodPost, deleteURL, http.StatusNotFound)
	request(http.MethodGet, "/images/"+wishes[1], http.StatusNotFound)
	shared := readBody(t, request(http.MethodGet, sharedURL, http.StatusOK))
	if strings.Contains(shared, "LEGO") || !strings.Contains(shared, "Cykel") || !strings.Contains(shared, "Boll") {
		t.Fatal("shared view must show only the remaining wishes")
	}
	if err := db.MoveWish(t.Context(), list.ID, wishes[0], 2); err != nil {
		t.Fatal(err)
	}
	remaining, err := db.Wishes(t.Context(), list.ID)
	if err != nil || len(remaining) != 2 || remaining[0].ID != wishes[2] || remaining[1].ID != wishes[0] {
		t.Fatalf("remaining wishes after move = %v, %v", remaining, err)
	}
}

func TestOnlyOwnerCanUndoDeletion(t *testing.T) {
	db, app := testApp(t)
	child, _ := db.CreateChild(t.Context(), "Alex")
	list, _ := db.CreateWishlist(t.Context(), child.ID, "Jul")
	wish, _ := db.CreateWish(t.Context(), list.ID, "Bok", "", "image/png", []byte{1})
	if err := db.DeleteWish(t.Context(), list.ID, wish.ID); err != nil {
		t.Fatal(err)
	}
	d, err := db.RecentDeletion(t.Context(), list.ID)
	if err != nil || d.Token == "" {
		t.Fatal("missing undo token")
	}
	base := "/lists/" + list.ID
	for _, path := range []string{base + "/ranked", "/" + list.ShareID} {
		res, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatal(err)
		}
		body := readBody(t, res)
		owner := path == base+"/ranked"
		if strings.Contains(body, d.Token) != owner || strings.Contains(body, base+"/undo-delete") != owner {
			t.Fatalf("wrong undo visibility on %s", path)
		}
	}
	undo := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, base+"/undo-delete", strings.NewReader("token="+d.Token))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return req
	}
	t.Setenv("FAMILY_PIN", "123456")
	protected, err := New(db, "")
	if err != nil {
		t.Fatal(err)
	}
	res, err := protected.Test(undo())
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized restore status = %d", res.StatusCode)
	}
	res, err = app.Test(undo())
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != base+"/ranked" {
		t.Fatalf("undo returned %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	if _, err := db.Wish(t.Context(), list.ID, wish.ID); err != nil {
		t.Fatal(err)
	}
}
