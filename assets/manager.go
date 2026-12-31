// Package assets provides asset management functionality including fingerprinting,
// import maps, and static file serving. It helps manage static assets like CSS,
// JavaScript, and images with support for caching and versioning.
package assets

import (
	"io/fs"
	"path"
	"strings"
	"sync"
)

// Manager serves static assets, computes fingerprinted paths, and renders import maps.
type Manager struct {
	embedded fs.FS

	servingPath string

	fmut       sync.RWMutex
	fileToHash map[string]string
	hashToFile map[string]string
}

// NewManager returns a new Manager that wraps the given fs.FS.
func NewManager(embedded fs.FS, servingPath string) *Manager {
	servingPath = path.Clean(servingPath)
	if servingPath == "." {
		servingPath = "/"
	}

	servingPath = strings.Trim(servingPath, "/")
	if servingPath == "" {
		servingPath = "/"
	} else {
		servingPath = "/" + servingPath + "/"
	}

	return &Manager{
		embedded:    embedded,
		servingPath: servingPath,
		fileToHash:  map[string]string{},
		hashToFile:  map[string]string{},
	}
}
