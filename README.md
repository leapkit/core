<img width="300" alt="logo" src="https://github.com/LeapKit/template/assets/645522/d5bcb8ed-c763-4b39-8cfb-aed694b87646">

## Leapkit Core
**Leapkit Core** is a Go web framework library that provides essential building blocks for building web applications. It's designed to be a lightweight, modular foundation with clean APIs and sensible defaults.

## 🏗️ Core Components

### Server Module (`server/`)
- HTTP server with routing capabilities
- Middleware support
- Session management
- Error handling with templating support
- Built on top of standard Go `net/http`

### Database Module (`db/`)
- Database connection management
- Support for SQLite and PostgreSQL
- Database migration system
- Database creation utilities

### Rendering Primitives (`render/`)
- Template-engine-agnostic `Node` interface and buffered `HTML`/`OK` response writers
- Works out of the box with Gomponents, Plush, `templ`, or `html/template`
- File system fallback helper (`TemplateFS`) for local development vs embedded production templates

### Form Handling (`form/`)
- Form data decoding
- Form validation system
- HTTP request form processing

### Environment (`env/`)
- Environment variable loading utilities

## 🎯 Purpose

This library serves as a foundational component for the Leapkit ecosystem - a Go-based web framework that aims to provide:

- **Simplicity**: Clean, straightforward APIs for common web development tasks
- **Modularity**: Each component can be used independently
- **Convention over Configuration**: Sensible defaults for HTTP servers, sessions, and asset serving
- **Database Agnostic**: Support for multiple database systems
- **Modern Go Practices**: Uses Go 1.27+ and follows contemporary Go patterns

## 🧩 Rendering Examples

Because `render` is template-engine-agnostic, you can pair it with any Go rendering library in your application.

### Gomponents

`gomponents.Node` implements `render.Node` (`Render(io.Writer) error`) directly, so you can pass components straight to `render.OK` or `render.HTML`, and pull typed helpers from the request context:

```go
package ui

import (
	"net/http"

	g "maragu.dev/gomponents"
	"maragu.dev/gomponents/html"

	"go.leapkit.dev/core/assets"
	"go.leapkit.dev/core/render"
	"go.leapkit.dev/core/server"
	"go.leapkit.dev/core/server/session"
)

func Layout(r *http.Request, title string, body ...g.Node) g.Node {
	flash := session.Flash(r, "")

	return html.Doctype(
		html.HTML(
			html.Head(
				html.TitleEl(g.Text(title)),
				html.Link(html.Rel("stylesheet"), html.Href(assets.Path(r.Context(), "application.css"))),
			),
			html.Body(
				g.If(flash != "", html.Div(html.Class("flash"), g.Text(flash))),
				html.Main(body...),
			),
		),
	)
}

func HomeHandler(w http.ResponseWriter, r *http.Request) {
	page := Layout(r, "Home", html.H1(g.Text("Welcome to LeapKit")))
	if err := render.OK(w, page); err != nil {
		server.Errorf(w, http.StatusInternalServerError, "rendering page: %v", err)
	}
}
```

For HTMX fragments, pass the component directly to `render.OK(w, fragment)` without wrapping it in `Layout`.

### Plush

For file-based templates with [Plush](https://github.com/gobuffalo/plush), pair `render.TemplateFS` (local files in development, embedded files in production), `server.Valuer` (which carries `assetPath`, `importMap`, `flash`, `session`, `request`, and `currentURL`), and `render.NodeFunc`:

```go
package views

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gobuffalo/plush/v5"

	"go.leapkit.dev/core/render"
	"go.leapkit.dev/core/server"
)

//go:embed **/*.html
var embedded embed.FS

var templates = render.TemplateFS(embedded, "internal")

func Render(w http.ResponseWriter, r *http.Request, name string, data map[string]any) error {
	ctx := plush.NewContextWith(server.Valuer(r.Context()).Values())
	for k, v := range data {
		ctx.Set(k, v)
	}
	ctx.Set("partialFeeder", func(partial string) (string, error) {
		b, err := fs.ReadFile(templates, partial)
		return string(b), err
	})

	return render.OK(w, render.NodeFunc(func(out io.Writer) error {
		pageBytes, err := fs.ReadFile(templates, name)
		if err != nil {
			return err
		}

		body, err := plush.Render(string(pageBytes), ctx)
		if err != nil {
			return err
		}

		layoutBytes, err := fs.ReadFile(templates, "system/layout.html")
		if err != nil {
			return err
		}

		layout := strings.Replace(string(layoutBytes), "<%= yield %>", body, 1)
		html, err := plush.Render(layout, ctx)
		if err != nil {
			return err
		}

		_, err = io.WriteString(out, html)
		return err
	}))
}
```

## 📦 Dependencies

`go.leapkit.dev/core` has **zero external dependencies** and relies solely on the Go standard library.

Sessions are implemented in-house with signed cookies (`server/session`),
rendering engines (such as Gomponents, Plush, `templ`, or `html/template`) are
chosen by the application, and database drivers (for example
`github.com/mattn/go-sqlite3` or `github.com/lib/pq`) are supplied by the
application rather than bundled here.

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.


![Alt](https://repobeats.axiom.co/api/embed/96fe663d186f3135ee411891075e366b731aaa16.svg "Repobeats analytics image")
