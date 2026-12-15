package assets

import (
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const defaultProductionCacheControl = "public, max-age=31536000, immutable"

var compressibleExtensions = map[string]bool{
	".cjs":  true,
	".css":  true,
	".eot":  true,
	".htm":  true,
	".html": true,
	".js":   true,
	".json": true,
	".map":  true,
	".mjs":  true,
	".otf":  true,
	".svg":  true,
	".ttf":  true,
	".txt":  true,
	".wasm": true,
	".xml":  true,
}

var gzipWriterPool = sync.Pool{
	New: func() any {
		return gzip.NewWriter(io.Discard)
	},
}

// HandlerOption configures the HTTP handler returned by Handler.
type HandlerOption func(*handlerConfig)

type handlerConfig struct {
	gzip         bool
	cacheControl string
	cacheSet     bool
}

// WithGzip enables or disables gzip compression for compressible text and web
// assets. Compression is enabled by default.
func WithGzip(enabled bool) HandlerOption {
	return func(c *handlerConfig) {
		c.gzip = enabled
	}
}

// WithCacheControl sets an explicit Cache-Control header value for successful
// asset responses. Passing an empty string disables the Cache-Control header
// even in production. By default, "public, max-age=31536000, immutable" is set
// when GO_ENV is "production".
func WithCacheControl(value string) HandlerOption {
	return func(c *handlerConfig) {
		c.cacheControl = value
		c.cacheSet = true
	}
}

func (m *manager) HandlerPattern() string {
	if m.servingPath == "/" {
		return ""
	}

	return m.servingPath
}

// Handler returns an http.Handler that serves the manager's assets (including
// fingerprinted paths) with optional gzip compression for text/web formats and
// immutable Cache-Control headers in production.
func (m *manager) Handler(opts ...HandlerOption) http.Handler {
	cfg := handlerConfig{
		gzip: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	var fileServer http.Handler = http.FileServerFS(m)
	if pattern := m.HandlerPattern(); pattern != "" {
		fileServer = http.StripPrefix(pattern, fileServer)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cacheControl := cfg.cacheControl
		if !cfg.cacheSet && os.Getenv("GO_ENV") == "production" {
			cacheControl = defaultProductionCacheControl
		}

		compressible := cfg.gzip && compressibleExtensions[strings.ToLower(path.Ext(r.URL.Path))]
		canGzip := compressible &&
			r.Method != http.MethodHead &&
			r.Header.Get("Range") == "" &&
			acceptsGzip(r)

		arw := &assetResponseWriter{
			w:            w,
			cacheControl: cacheControl,
			compressible: compressible,
			canGzip:      canGzip,
		}
		defer arw.close()

		fileServer.ServeHTTP(arw, r)
	})
}

type assetResponseWriter struct {
	w            http.ResponseWriter
	cacheControl string
	compressible bool
	canGzip      bool

	wroteHeader bool
	useGzip     bool
	gz          *gzip.Writer
}

func (a *assetResponseWriter) Header() http.Header {
	return a.w.Header()
}

func (a *assetResponseWriter) WriteHeader(statusCode int) {
	if a.wroteHeader {
		return
	}
	a.wroteHeader = true

	cacheableStatus := (statusCode >= http.StatusOK && statusCode < http.StatusMultipleChoices) || statusCode == http.StatusNotModified
	if a.cacheControl != "" && cacheableStatus {
		if a.w.Header().Get("Cache-Control") == "" {
			a.w.Header().Set("Cache-Control", a.cacheControl)
		}
	}

	if a.compressible && (statusCode == http.StatusOK || statusCode == http.StatusNotModified) {
		addVaryHeader(a.w.Header(), "Accept-Encoding")
	}

	if a.canGzip && statusCode == http.StatusOK && a.w.Header().Get("Content-Encoding") == "" {
		a.useGzip = true
		a.w.Header().Del("Content-Length")
		a.w.Header().Set("Content-Encoding", "gzip")
	}

	a.w.WriteHeader(statusCode)
}

func (a *assetResponseWriter) Write(b []byte) (int, error) {
	if !a.wroteHeader {
		if a.w.Header().Get("Content-Type") == "" {
			a.w.Header().Set("Content-Type", http.DetectContentType(b))
		}
		a.WriteHeader(http.StatusOK)
	}

	if !a.useGzip {
		return a.w.Write(b)
	}

	if a.gz == nil {
		gz := gzipWriterPool.Get().(*gzip.Writer)
		gz.Reset(a.w)
		a.gz = gz
	}

	return a.gz.Write(b)
}

func (a *assetResponseWriter) close() {
	if !a.useGzip {
		return
	}

	if a.gz == nil {
		gz := gzipWriterPool.Get().(*gzip.Writer)
		gz.Reset(a.w)
		a.gz = gz
	}

	_ = a.gz.Close()
	a.gz.Reset(io.Discard)
	gzipWriterPool.Put(a.gz)
	a.gz = nil
}

func (a *assetResponseWriter) Unwrap() http.ResponseWriter {
	return a.w
}

func acceptsGzip(r *http.Request) bool {
	for _, enc := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		enc = strings.TrimSpace(enc)
		if enc == "" {
			continue
		}

		name, params, hasParams := strings.Cut(enc, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}

		if hasParams && hasZeroQuality(params) {
			return false
		}

		return true
	}

	return false
}

func hasZeroQuality(params string) bool {
	for _, param := range strings.Split(params, ";") {
		k, v, ok := strings.Cut(param, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "q") {
			continue
		}

		q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err == nil && q == 0 {
			return true
		}
	}

	return false
}

func addVaryHeader(h http.Header, value string) {
	for _, existing := range h.Values("Vary") {
		for _, part := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(part), value) {
				return
			}
		}
	}
	h.Add("Vary", value)
}

// Open opens the named file. This method is part of the fs.FS interface implementation.
// It handles special cases for assets, such as preventing access to Go source files and
// resolving hashed filenames to their original forms.
//
// This function implements the fs.FS interface and allows using the manager as a filesystem
// compatible with standard library functions that expect an fs.FS.
func (m *manager) Open(name string) (fs.File, error) {
	ext := filepath.Ext(name)
	if ext == ".go" {
		return nil, os.ErrNotExist
	}

	name = strings.TrimPrefix(name, m.servingPath)

	// Converting hashed into original file name
	m.fmut.RLock()
	original, ok := m.hashToFile[name]
	m.fmut.RUnlock()
	if ok {
		name = original
	}

	return m.embedded.Open(name)
}

func (m *manager) ReadFile(name string) ([]byte, error) {
	x, err := m.Open(name)
	if err != nil {
		return nil, err
	}
	defer x.Close()

	return io.ReadAll(x)
}
