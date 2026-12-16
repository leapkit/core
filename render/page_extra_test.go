package render

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

type errorReadFile struct{}

func (errorReadFile) Read([]byte) (int, error) {
	return 0, errors.New("read boom")
}
func (errorReadFile) Close() error               { return nil }
func (errorReadFile) Stat() (fs.FileInfo, error) { return nil, errors.New("stat boom") }

type errorReadFS struct{}

func (errorReadFS) Open(string) (fs.File, error) {
	return errorReadFile{}, nil
}

func TestPageRenderErrors(t *testing.T) {
	t.Run("Render returns error when default layout is missing", func(t *testing.T) {
		templates := fstest.MapFS{
			"page.html": {Data: []byte("hello")},
		}
		engine := NewEngine(templates)

		var buf bytes.Buffer
		err := engine.HTML(&buf).Render("page.html")
		if err == nil || !strings.Contains(err.Error(), "could not read file") {
			t.Fatalf("expected missing layout error, got %v", err)
		}
	})

	t.Run("Render returns write error", func(t *testing.T) {
		engine := NewEngine(testTemplates)

		page := engine.HTML(&failingWriter{})
		page.Set("title", "t")
		page.Set("name", "n")

		err := page.Render("simple.html")
		if err == nil || !strings.Contains(err.Error(), "could not write to response") {
			t.Fatalf("expected write error, got %v", err)
		}
	})

	t.Run("RenderClean returns write error", func(t *testing.T) {
		engine := NewEngine(testTemplates)

		page := engine.HTML(&failingWriter{})
		page.Set("name", "n")

		err := page.RenderClean("simple.html")
		if err == nil || !strings.Contains(err.Error(), "could not write to response") {
			t.Fatalf("expected write error, got %v", err)
		}
	})

	badTemplates := fstest.MapFS{
		"simple.html": {Data: []byte("Hello, <%= name %>!")},
		"bad.html":    {Data: []byte("<%= 1 + %>")},
		"bad_layout.html": {Data: []byte(
			"<%= 1 + %> <%= yield %>",
		)},
	}

	t.Run("RenderWithLayout returns template render error", func(t *testing.T) {
		engine := NewEngine(badTemplates)

		var buf bytes.Buffer
		err := engine.HTML(&buf).RenderWithLayout("bad.html", "bad_layout.html")
		if err == nil {
			t.Fatal("expected template render error")
		}
		if strings.Contains(err.Error(), "could not read file") {
			t.Fatalf("expected render error, got %v", err)
		}
	})

	t.Run("RenderWithLayout returns layout render error", func(t *testing.T) {
		engine := NewEngine(badTemplates)

		page := engine.HTML(&bytes.Buffer{})
		page.Set("name", "n")

		err := page.RenderWithLayout("simple.html", "bad_layout.html")
		if err == nil {
			t.Fatal("expected layout render error")
		}
		if strings.Contains(err.Error(), "could not read file") {
			t.Fatalf("expected layout render error, got %v", err)
		}
	})

	t.Run("RenderWithLayout returns write error", func(t *testing.T) {
		engine := NewEngine(testTemplates)

		page := engine.HTML(&failingWriter{})
		page.Set("title", "t")
		page.Set("name", "n")

		err := page.RenderWithLayout("simple.html", "custom_layout.html")
		if err == nil || !strings.Contains(err.Error(), "could not write to response") {
			t.Fatalf("expected write error, got %v", err)
		}
	})

	t.Run("RenderClean returns template render error", func(t *testing.T) {
		engine := NewEngine(badTemplates)

		err := engine.HTML(&bytes.Buffer{}).RenderClean("bad.html")
		if err == nil {
			t.Fatal("expected template render error")
		}
		if strings.Contains(err.Error(), "could not read file") {
			t.Fatalf("expected render error, got %v", err)
		}
	})

	t.Run("RenderClean returns read error from file system", func(t *testing.T) {
		engine := NewEngine(errorReadFS{})

		err := engine.HTML(&bytes.Buffer{}).RenderClean("anything.html")
		if err == nil || !strings.Contains(err.Error(), "read boom") {
			t.Fatalf("expected read error, got %v", err)
		}
	})
}

func TestEngineRenderHTMLReadError(t *testing.T) {
	engine := NewEngine(errorReadFS{})

	_, err := engine.RenderHTML("anything.html", nil)
	if err == nil || !strings.Contains(err.Error(), "read boom") {
		t.Fatalf("expected read error, got %v", err)
	}
}
