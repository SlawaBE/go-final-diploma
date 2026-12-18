package handler

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed ui
var uiFiles embed.FS

type StaticPageHandler struct {
	files http.FileSystem
}

func NewStaticPageHandler() *StaticPageHandler {
	sub, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		panic(err)
	}
	return &StaticPageHandler{files: http.FS(sub)}
}

func (h *StaticPageHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	http.FileServer(h.files).ServeHTTP(w, r)
}
