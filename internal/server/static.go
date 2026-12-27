package server

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// Go's built-in table has no .webmanifest entry and falls back to the host's
// mime.types, which the image may not have.
func init() {
	if err := mime.AddExtensionType(".webmanifest", "application/manifest+json"); err != nil {
		panic(err)
	}
}

// filesOnly serves files but reports directories as missing, so /static/
// and its subdirectories do not list their contents.
type filesOnly struct{ http.FileSystem }

func (f filesOnly) Open(name string) (http.File, error) {
	file, err := f.FileSystem.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		_ = file.Close()
		if err == nil {
			err = fs.ErrNotExist
		}
		return nil, err
	}
	return file, nil
}

// Cache successful versioned art only. During a rolling deploy an older
// replica can legitimately return a 404 for a new scene.
type roadResponse struct{ http.ResponseWriter }

func (w roadResponse) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	w.ResponseWriter.WriteHeader(code)
}

func staticFiles() http.Handler {
	files := http.FileServer(filesOnly{http.Dir("static")})
	return http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(path.Clean("/"+r.URL.Path), "/road/") {
			w = roadResponse{w}
		}
		files.ServeHTTP(w, r)
	}))
}
