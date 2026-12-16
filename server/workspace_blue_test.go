package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func workspaceRequest(t *testing.T, handler http.HandlerFunc, method, url, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(method, url, strings.NewReader(body)))
	return rec
}

func TestBlueWorkspaceSeparateFromRed(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &Server{m: &Manager{dir: data}}
	blueWrite := workspaceRequest(t, s.wsWrite, http.MethodPost, "/api/blue/workspace/write", `{"path":"note.txt","content":"blue"}`)
	if blueWrite.Code != http.StatusOK {
		t.Fatalf("blue write: %d %s", blueWrite.Code, blueWrite.Body.String())
	}
	redWrite := workspaceRequest(t, s.wsWrite, http.MethodPost, "/api/workspace/write", `{"path":"note.txt","content":"red"}`)
	if redWrite.Code != http.StatusOK {
		t.Fatalf("red write: %d %s", redWrite.Code, redWrite.Body.String())
	}
	for _, tc := range []struct{ url, want string }{
		{"/api/blue/workspace/read?path=note.txt", "blue"},
		{"/api/workspace/read?path=note.txt", "red"},
	} {
		rec := workspaceRequest(t, s.wsRead, http.MethodGet, tc.url, "")
		var file struct {
			Content string `json:"content"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &file) != nil || file.Content != tc.want {
			t.Fatalf("read %s: %d %s", tc.url, rec.Code, rec.Body.String())
		}
	}
	if rec := workspaceRequest(t, s.wsDelete, http.MethodDelete, "/api/blue/workspace/delete?path=note.txt", ""); rec.Code != http.StatusOK {
		t.Fatalf("blue delete: %d %s", rec.Code, rec.Body.String())
	}
	if got, err := os.ReadFile(filepath.Join(data, "note.txt")); err != nil || string(got) != "red" {
		t.Fatalf("red file changed: %q, %v", got, err)
	}
	if rec := workspaceRequest(t, s.wsDelete, http.MethodDelete, "/api/blue/workspace/delete", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("blue root deletion: %d", rec.Code)
	}
}

func TestWorkspaceRejectsSymlinkEscape(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	blue := data + "-blue-workspace"
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(blue, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "red.txt"), []byte("red"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(data, filepath.Join(blue, "red-link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	s := &Server{m: &Manager{dir: data}}
	for _, tc := range []struct {
		handler           http.HandlerFunc
		method, url, body string
	}{
		{s.wsList, http.MethodGet, "/api/blue/workspace/list?path=red-link", ""},
		{s.wsRead, http.MethodGet, "/api/blue/workspace/read?path=red-link/red.txt", ""},
		{s.wsDownload, http.MethodGet, "/api/blue/workspace/download?path=red-link/red.txt", ""},
		{s.wsWrite, http.MethodPost, "/api/blue/workspace/write", `{"path":"red-link/new.txt","content":"oops"}`},
		{s.wsMkdir, http.MethodPost, "/api/blue/workspace/mkdir", `{"path":"red-link/new-folder"}`},
		{s.wsDelete, http.MethodDelete, "/api/blue/workspace/delete?path=red-link/red.txt", ""},
	} {
		rec := workspaceRequest(t, tc.handler, tc.method, tc.url, tc.body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s: got %d, want 400", tc.method, tc.url, rec.Code)
		}
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	f, err := w.CreateFormFile("file", "upload.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("oops")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/blue/workspace/upload?path=red-link", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	s.wsUpload(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("upload through link: got %d, want 400", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(data, "new.txt")); !os.IsNotExist(err) {
		t.Errorf("write escaped blue workspace: %v", err)
	}
}
