package web

import (
	"bytes"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCSRFTokenAndCheck(t *testing.T) {
	req := NewRequest()
	resp := NewResponse()
	ctx := NewContext(req, resp)

	token := ctx.CSRFToken()
	if token == "" {
		t.Fatal("CSRFToken ist leer")
	}
	if got := ctx.CSRFToken(); got != token {
		t.Errorf("CSRFToken ist nicht stabil: %q / %q", got, token)
	}
	if len(resp.Cookies()) == 0 {
		t.Error("CSRFToken hat kein Session-Cookie gesetzt")
	}

	req.Method = "POST"
	req.Form = url.Values{CSRFFieldName: {token}}
	if !ctx.CSRFCheck() {
		t.Error("gültiger Token wurde abgelehnt")
	}
	if !ctx.CSRFValid() {
		t.Error("CSRFValid = false bei gültigem Token")
	}

	req.Form[CSRFFieldName] = []string{"falsch"}
	if ctx.CSRFValid() {
		t.Error("falscher Token wurde akzeptiert")
	}
	if ctx.CSRFCheck() {
		t.Error("CSRFCheck akzeptierte einen falschen Token")
	}

	req.Method = "GET"
	if !ctx.CSRFCheck() {
		t.Error("GET ohne Token wurde abgelehnt")
	}

	// Ohne Session-Cookie ist ein Token nicht gültig.
	req.Cookies = map[string]string{}
	if ctx.CSRFValid() {
		t.Error("Token ohne Session wurde akzeptiert")
	}
}

func TestCSRFHeader(t *testing.T) {
	req := NewRequest()
	ctx := NewContext(req, NewResponse())
	token := ctx.CSRFToken()
	req.Method = "POST"
	req.Headers[CSRFHeaderName] = []string{token}
	if !ctx.CSRFValid() {
		t.Error("CSRF-Token aus Header wurde nicht erkannt")
	}
}

func TestCSRFQueryTokenIsRejected(t *testing.T) {
	req := NewRequest()
	ctx := NewContext(req, NewResponse())
	token := ctx.CSRFToken()

	req.Method = "POST"
	req.Query = url.Values{CSRFFieldName: {token}}
	req.Form = url.Values{}
	if ctx.CSRFValid() {
		t.Error("CSRF-Token aus dem Query-String wurde akzeptiert")
	}
	if ctx.CSRFCheck() {
		t.Error("CSRFCheck akzeptierte einen Token nur aus dem Query-String")
	}
}

func TestCSRFMethods(t *testing.T) {
	req := NewRequest()
	ctx := NewContext(req, NewResponse())
	_ = ctx.CSRFToken()

	for _, method := range []string{"GET", "HEAD", "OPTIONS", "TRACE"} {
		req.Method = method
		if !ctx.CSRFCheck() {
			t.Errorf("%s ohne Token wurde abgelehnt", method)
		}
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		req.Method = method
		if ctx.CSRFCheck() {
			t.Errorf("%s ohne Token wurde akzeptiert", method)
		}
	}
}

func TestCSRFTokensAreSessionBound(t *testing.T) {
	firstReq := NewRequest()
	first := NewContext(firstReq, NewResponse()).CSRFToken()

	secondReq := NewRequest()
	second := NewContext(secondReq, NewResponse()).CSRFToken()

	if first == "" || second == "" {
		t.Fatal("CSRFToken ist leer")
	}
	if first == second {
		t.Error("verschiedene Sessions besitzen dasselbe CSRF-Token")
	}
}

func TestRegenerateSessionKeepsValues(t *testing.T) {
	req := NewRequest()
	ctx := NewContext(req, NewResponse())
	oldID, err := ctx.EnsureSession()
	if err != nil {
		t.Fatal(err)
	}
	if !Sessions().SetValue(oldID, "k", "v") {
		t.Fatal("SetValue fehlgeschlagen")
	}

	newID, err := ctx.RegenerateSession()
	if err != nil {
		t.Fatal(err)
	}
	if newID == oldID || newID == "" {
		t.Fatalf("RegenerateSession lieferte %q (alt %q)", newID, oldID)
	}
	if Sessions().Exists(oldID) {
		t.Error("alte Session-ID ist weiterhin gültig")
	}
	if v, ok := Sessions().Value(newID, "k"); !ok || v != "v" {
		t.Errorf("Wert nach Regenerate = %q/%v", v, ok)
	}
	if ctx.SessionID() != newID {
		t.Errorf("Context-ID = %q, erwartet %q", ctx.SessionID(), newID)
	}
}

func TestLoginLogout(t *testing.T) {
	req := NewRequest()
	ctx := NewContext(req, NewResponse())
	before, err := ctx.EnsureSession()
	if err != nil {
		t.Fatal(err)
	}

	if err := ctx.Login("anna"); err != nil {
		t.Fatal(err)
	}
	if !ctx.IsLoggedIn() {
		t.Error("IsLoggedIn = false nach Login")
	}
	if got := ctx.User(); got != "anna" {
		t.Errorf("User = %q", got)
	}
	if ctx.SessionID() == before {
		t.Error("Login hat die Session-ID nicht erneuert")
	}

	ctx.Logout()
	if ctx.IsLoggedIn() {
		t.Error("IsLoggedIn = true nach Logout")
	}
	if ctx.SessionID() != "" {
		t.Errorf("SessionID nach Logout = %q", ctx.SessionID())
	}
}

func TestParseMultipartAndSaveUpload(t *testing.T) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("titel", "Hallo"); err != nil {
		t.Fatal(err)
	}
	part, err := w.CreateFormFile("datei", `C:\pfad\..\bericht.txt`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("Inhalt")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	req := NewRequest()
	req.Method = "POST"
	req.Headers["Content-Type"] = []string{w.FormDataContentType()}
	req.Body = body.Bytes()
	if err := req.ParseMultipart(1 << 20); err != nil {
		t.Fatal(err)
	}
	if got := req.FormValue("titel"); got != "Hallo" {
		t.Errorf("Formularwert = %q", got)
	}
	up := req.Upload("datei")
	if up == nil {
		t.Fatal("Upload fehlt")
	}
	if up.Filename != "bericht.txt" {
		t.Errorf("bereinigter Dateiname = %q", up.Filename)
	}
	if string(up.Data) != "Inhalt" {
		t.Errorf("Daten = %q", up.Data)
	}

	dir := t.TempDir()
	name, err := SaveUpload(up, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if name != "bericht.txt" {
		t.Errorf("gespeicherter Name = %q", name)
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "Inhalt" {
		t.Errorf("gespeicherter Inhalt = %q", data)
	}

	// Ein zweiter Upload darf die vorhandene Datei nicht überschreiben.
	name2, err := SaveUpload(up, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if name2 == name {
		t.Error("zweiter Upload überschreibt die vorhandene Datei")
	}
	if _, err := os.Stat(filepath.Join(dir, name2)); err != nil {
		t.Errorf("zweite Datei fehlt: %v", err)
	}
}

func TestCleanFilename(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd": "passwd",
		`C:\temp\..\x.txt`: "x.txt",
		"..":               "upload",
		".hidden":          "hidden",
		"a\x00b.txt":       "ab.txt",
		"":                 "upload",
	}
	for in, want := range cases {
		if got := CleanFilename(in); got != want {
			t.Errorf("CleanFilename(%q) = %q, erwartet %q", in, got, want)
		}
	}
	if strings.Contains(CleanFilename("../../x"), "/") {
		t.Error("CleanFilename behält Pfadanteile")
	}
}

func TestParseMultipartRejectsOversize(t *testing.T) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("datei", "gross.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte("x"), 64)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := NewRequest()
	req.Headers["Content-Type"] = []string{w.FormDataContentType()}
	req.Body = body.Bytes()
	if err := req.ParseMultipart(16); err == nil {
		t.Error("zu großer Upload wurde akzeptiert")
	}
}
