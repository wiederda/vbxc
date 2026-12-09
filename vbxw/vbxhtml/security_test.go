package vbxhtml

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func newSiteWithOptions(t *testing.T, opts Options, files map[string]string) *Site {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("Verzeichnis für %s: %v", name, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("Datei %s: %v", name, err)
		}
	}
	site, err := New(dir, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return site
}

func TestRequireCSRF(t *testing.T) {
	site := newSiteWithOptions(t, Options{RequireCSRF: true}, map[string]string{
		"index.html": `<form method="post"><vbx>web.Write(web.CSRFField())</vbx><button>Senden</button></form>`,
	})

	get := request(t, site, http.MethodGet, "/", nil)
	if get.Code != http.StatusOK {
		t.Fatalf("GET-Status = %d", get.Code)
	}
	match := regexp.MustCompile(`name="_csrf" value="([0-9a-f]+)"`).FindStringSubmatch(get.Body.String())
	if match == nil {
		t.Fatalf("kein CSRF-Feld in %q", get.Body.String())
	}
	token := match[1]

	cookies := get.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("GET hat kein Session-Cookie gesetzt")
	}

	form := url.Values{"_csrf": {token}}
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	site.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("POST mit Token = %d, erwartet 200; Body: %s", rec.Code, rec.Body.String())
	}

	without := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("a=1"))
	without.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		without.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	site.ServeHTTP(rec, without)
	if rec.Code != http.StatusForbidden {
		t.Errorf("POST ohne Token = %d, erwartet 403", rec.Code)
	}

	if rec := request(t, site, http.MethodGet, "/", nil); rec.Code != http.StatusOK {
		t.Errorf("GET ohne Token = %d", rec.Code)
	}
}

func TestUploadPage(t *testing.T) {
	site := newSite(t, map[string]string{
		"index.html": `<vbx>
#use map
Dim datei = web.Upload("datei")
If IsNothing(datei) Then
    web.Write("keine Datei")
Else
    web.Write(web.Html(map.Get(datei, "filename")) & ":" & map.Get(datei, "size"))
End If
</vbx>`,
	})

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("datei", "notiz.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, "Hallo"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	site.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Status = %d; Body: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); !strings.Contains(got, "notiz.txt:5") {
		t.Errorf("Upload-Ausgabe = %q", got)
	}

	if rec := request(t, site, http.MethodGet, "/", nil); !strings.Contains(rec.Body.String(), "keine Datei") {
		t.Errorf("GET ohne Upload = %q", rec.Body.String())
	}
}
