package web

import (
	"encoding/base64"
	"html/template"
	"time"

	"github.com/gofiber/fiber/v3"
)

type offlineItem struct {
	Title, Description string
	Photo              template.URL
}

// Only the owner can download a copy. Never include share tokens or purchases.
func (s server) offline(c fiber.Ctx) error {
	list, err := s.db.Wishlist(c.Context(), c.Params("list"))
	if err != nil {
		return err
	}
	child, err := s.db.Child(c.Context(), list.ChildID)
	if err != nil {
		return err
	}
	wishes, err := s.db.Wishes(c.Context(), list.ID)
	if err != nil {
		return err
	}
	data := struct {
		Child, Title, Date string
		Items              []offlineItem
	}{Child: child.Name, Title: list.Title, Date: time.Now().Format(time.DateOnly)}
	for _, wish := range wishes {
		kind, img, err := s.db.ImageVariant(c.Context(), wish.ID, 400)
		if err != nil {
			return err
		}
		item := offlineItem{Title: wish.Title, Description: wish.Description}
		// Only embed the generated thumbnail, never an arbitrary uploaded data URL.
		if kind == "image/webp" {
			item.Photo = template.URL("data:image/webp;base64," + base64.StdEncoding.EncodeToString(img))
		}
		data.Items = append(data.Items, item)
	}
	c.Set("Cache-Control", "private, no-store")
	c.Set("Content-Disposition", `attachment; filename="onskelista-`+data.Date+`.html"`)
	c.Set("Content-Type", "text/html; charset=utf-8")
	return s.pages.ExecuteTemplate(c.Response().BodyWriter(), "offline", data)
}
