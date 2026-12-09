package httpapi

import (
	"io"
	"net/http"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/images"
	"strconv"
)

func (s *Server) imageList(w http.ResponseWriter, r *http.Request) {
	v, e := s.Images.List(r.Context(), r.URL.Query().Get("folderName"))
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, mapList(v, imageView))
}
func (s *Server) folderList(w http.ResponseWriter, r *http.Request) {
	v, e := s.Images.Folders(r.Context())
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, mapList(v, folderView))
}
func (s *Server) folderCreate(w http.ResponseWriter, r *http.Request) {
	v, e := decode[contracts.CreateFolderRequest](r)
	if e == nil {
		e = s.Images.CreateFolder(r.Context(), v.FolderName)
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
func (s *Server) imageDelete(w http.ResponseWriter, r *http.Request) {
	v, e := decode[[]string](r)
	if e == nil {
		e = s.Images.Delete(r.Context(), v)
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
func (s *Server) imageMove(w http.ResponseWriter, r *http.Request) {
	v, e := decode[contracts.MoveImagesRequest](r)
	if e == nil {
		e = s.Images.Move(r.Context(), images.Move{ImageURLs: v.ImageURLs, FolderName: v.FolderName})
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
func (s *Server) imageUpload(w http.ResponseWriter, r *http.Request) {
	if e := r.ParseMultipartForm(8 << 20); e != nil {
		s.fail(w, domain.Fail(domain.Invalid, "Invalid or oversized multipart upload"))
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, h, e := r.FormFile("file")
	if e != nil {
		s.fail(w, domain.Fail(domain.Invalid, "Image file is required"))
		return
	}
	defer f.Close()
	if h.Size > s.Config.MaxUploadBytes {
		s.fail(w, domain.Fail(domain.Invalid, "Image is too large"))
		return
	}
	prefix := make([]byte, 512)
	n, _ := io.ReadFull(f, prefix)
	if _, e = f.Seek(0, 0); e != nil {
		s.fail(w, e)
		return
	}
	mime := http.DetectContentType(prefix[:n])
	v, e := s.Images.Upload(r.Context(), r.FormValue("folderName"), f, h.Size, mime)
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, v)
}
func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	f, e := s.Images.Open(r.Context(), r.PathValue("filename"))
	if e != nil {
		s.fail(w, e)
		return
	}
	defer f.Body.Close()
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "public,max-age=3600")
	_, _ = io.Copy(w, f.Body)
}
