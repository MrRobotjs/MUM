package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedWebAppManifest(t *testing.T) {
	assets, err := fs.Sub(frontendFiles, "dist")
	if err != nil {
		t.Fatal(err)
	}
	server := spaHandler(assets, func(*http.Request) bool { return true })
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "https://my-mum.example"+path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s returned %d", path, response.Code)
		}
		return response
	}

	html := get("/").Body.String()
	if !strings.Contains(html, `rel="manifest" href="/manifest.webmanifest"`) {
		t.Fatal("frontend shell does not link the manifest")
	}
	response := get("/manifest.webmanifest")
	if response.Header().Get("Content-Type") != "application/manifest+json" {
		t.Fatalf("manifest content type: %s", response.Header().Get("Content-Type"))
	}
	var manifest struct {
		ID       string `json:"id"`
		StartURL string `json:"start_url"`
		Scope    string `json:"scope"`
		Display  string `json:"display"`
		Icons    []struct {
			Src     string `json:"src"`
			Purpose string `json:"purpose"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ID != "/" || manifest.StartURL != "/" || manifest.Scope != "/" || manifest.Display != "standalone" {
		t.Fatalf("manifest launch settings: %+v", manifest)
	}
	sizes := make(map[int]bool)
	maskable := false
	for _, icon := range manifest.Icons {
		if !strings.HasPrefix(icon.Src, "/icons/") {
			t.Fatalf("icon is outside the app's icon path: %s", icon.Src)
		}
		response := get(icon.Src)
		image, err := png.DecodeConfig(bytes.NewReader(response.Body.Bytes()))
		if err != nil || image.Width != image.Height {
			t.Fatalf("invalid PNG icon at %s: %v", icon.Src, err)
		}
		if icon.Purpose == "maskable" {
			maskable = image.Width == 512
		} else {
			sizes[image.Width] = true
		}
	}
	if !sizes[192] || !sizes[512] || !maskable {
		t.Fatalf("install icons: sizes %v, 512px maskable %t", sizes, maskable)
	}
}

// `//go:embed dist/*` silently leaves out files whose names start with "_" or
// "." inside dist's folders, and the server then answers 404 for them. Every
// file the frontend build wrote must be in the binary.
func TestEmbeddedFrontendIncludesEveryBuiltFile(t *testing.T) {
	built := 0
	err := filepath.WalkDir("dist", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		built++
		name := filepath.ToSlash(path)
		if _, err := fs.Stat(frontendFiles, name); err != nil {
			t.Errorf("%s was built but is not embedded (names starting with _ or . are skipped by go:embed)", name)
		}
		return nil
	})
	if os.IsNotExist(err) {
		t.Skip("no frontend build in server/dist")
	}
	if err != nil {
		t.Fatal(err)
	}
	if built == 0 || !strings.Contains(strings.Join(mustEmbeddedNames(t), ","), "dist/index.html") {
		t.Fatal("frontend build is missing index.html")
	}
}

func mustEmbeddedNames(t *testing.T) []string {
	t.Helper()
	var names []string
	if err := fs.WalkDir(frontendFiles, "dist", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return names
}
