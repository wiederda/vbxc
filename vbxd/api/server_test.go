package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vbxc/host"
)

type nopLogger struct{}

func (nopLogger) Logf(host.Level, string, ...any) {}

func newTestServer(t *testing.T, cfg Config) *Server {
	t.Helper()
	return New(cfg, nopLogger{}, func(req host.APIRequest, proc string) host.APIResponse {
		return host.APIResponse{Status: 200, Body: proc + ":" + req.Params["id"]}
	})
}

func TestMatchPath(t *testing.T) {
	cases := []struct {
		pattern, path string
		ok            bool
		param         string
	}{
		{"/api/status", "/api/status", true, ""},
		{"/api/status", "/api/status/x", false, ""},
		{"/api/item/{id}", "/api/item/42", true, "42"},
		{"/api/item/{id}", "/api/item", false, ""},
		{"/api/*", "/api/a/b", true, ""},
		{"/api/*", "/api", true, ""},
		{"/", "/", true, ""},
	}
	for _, c := range cases {
		params, ok := matchPath(c.pattern, c.path)
		if ok != c.ok {
			t.Errorf("%s vs %s: ok=%v, erwartet %v", c.pattern, c.path, ok, c.ok)
			continue
		}
		if ok && c.param != "" && params["id"] != c.param {
			t.Errorf("%s vs %s: id=%q, erwartet %q", c.pattern, c.path, params["id"], c.param)
		}
	}
}

func TestLookupPrefersSpecificRoute(t *testing.T) {
	s := newTestServer(t, Config{})
	if err := s.Route("*", "/api/*", "Alle", false); err != nil {
		t.Fatal(err)
	}
	if err := s.Route("GET", "/api/item/{id}", "Item", false); err != nil {
		t.Fatal(err)
	}
	if err := s.Route("GET", "/api/status", "Status", false); err != nil {
		t.Fatal(err)
	}

	route, params, ok := s.lookup("GET", "/api/status")
	if !ok || route.Handler != "Status" {
		t.Fatalf("exakter Pfad: %+v ok=%v", route, ok)
	}
	route, params, ok = s.lookup("GET", "/api/item/7")
	if !ok || route.Handler != "Item" || params["id"] != "7" {
		t.Fatalf("Parameterpfad: %+v %v ok=%v", route, params, ok)
	}
	route, _, ok = s.lookup("GET", "/api/anderes")
	if !ok || route.Handler != "Alle" {
		t.Fatalf("Platzhalter: %+v ok=%v", route, ok)
	}
}

func TestReadPermission(t *testing.T) {
	deny := false
	allow := true

	s := newTestServer(t, Config{ReadAllowed: &deny})
	if err := s.Route("GET", "/x", "X", false); err != nil {
		t.Fatal(err)
	}
	if err := s.Route("POST", "/x", "X", false); err != nil {
		t.Fatal(err)
	}
	do := func(method string) int {
		rec := httptest.NewRecorder()
		s.serveHTTP(rec, httptest.NewRequest(method, "/x", nil))
		return rec.Code
	}
	if code := do("GET"); code != http.StatusForbidden {
		t.Fatalf("GET ohne Leseberechtigung: %d", code)
	}
	if code := do("HEAD"); code != http.StatusForbidden {
		t.Fatalf("HEAD ohne Leseberechtigung: %d", code)
	}
	if code := do("OPTIONS"); code != http.StatusNoContent {
		t.Fatalf("OPTIONS ist protokollbedingt erlaubt: %d", code)
	}
	if code := do("POST"); code != http.StatusOK {
		t.Fatalf("POST darf nicht an der Leseberechtigung scheitern: %d", code)
	}

	s = newTestServer(t, Config{ReadAllowed: &allow})
	if err := s.Route("GET", "/x", "X", false); err != nil {
		t.Fatal(err)
	}
	if code := do("GET"); code != http.StatusOK {
		t.Fatalf("GET mit Leseberechtigung: %d", code)
	}
}

// TestTokenNeverTreatedAnonym prüft, dass ein mitgesendeter Token auch bei
// deaktivierter globaler Authentifizierung geprüft wird.
func TestTokenNeverTreatedAnonym(t *testing.T) {
	s := newTestServer(t, Config{})
	if err := s.Route("GET", "/x", "X", false); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "/x", nil)
	req.Header.Set("Authorization", "Bearer falsch")
	rec := httptest.NewRecorder()
	s.serveHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("ungültiger Token wurde als anonym behandelt: %d", rec.Code)
	}

	req = httptest.NewRequest("GET", "/x", nil)
	rec = httptest.NewRecorder()
	s.serveHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Anfrage ohne Token: %d", rec.Code)
	}
}

func TestServerAuthMethodsAndBodyLimit(t *testing.T) {
	s := newTestServer(t, Config{
		APIKey:         "geheim",
		AuthEnabled:    true,
		AllowedMethods: []string{"GET", "HEAD", "OPTIONS", "POST"},
		MaxBodyBytes:   4,
	})
	if err := s.Route("GET", "/x", "X", false); err != nil {
		t.Fatal(err)
	}
	if err := s.Route("GET", "/privat", "Privat", true); err != nil {
		t.Fatal(err)
	}
	if err := s.Route("POST", "/x", "X", false); err != nil {
		t.Fatal(err)
	}

	do := func(req *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.serveHTTP(rec, req)
		return rec
	}

	// Lesende Methoden sind ohne Token erlaubt.
	req := httptest.NewRequest("GET", "/x", nil)
	if rec := do(req); rec.Code != http.StatusOK {
		t.Fatalf("anonymes GET: %d", rec.Code)
	}

	// Ein mitgesendeter ungültiger Token wird immer abgelehnt.
	req = httptest.NewRequest("GET", "/x", nil)
	req.Header.Set("Authorization", "Bearer falsch")
	if rec := do(req); rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET mit ungültigem Token: %d", rec.Code)
	}

	// Schreibende Methoden benötigen einen gültigen Token.
	req = httptest.NewRequest("POST", "/x", nil)
	if rec := do(req); rec.Code != http.StatusUnauthorized {
		t.Fatalf("POST ohne Token: %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/x", strings.NewReader("ok"))
	req.Header.Set("Authorization", "Bearer geheim")
	if rec := do(req); rec.Code != http.StatusOK {
		t.Fatalf("POST mit Bearer: %d %s", rec.Code, rec.Body.String())
	}

	// Einzelne GET-Routen können ausdrücklich geschützt werden.
	req = httptest.NewRequest("GET", "/privat", nil)
	if rec := do(req); rec.Code != http.StatusUnauthorized {
		t.Fatalf("geschütztes GET ohne Token: %d", rec.Code)
	}
	req = httptest.NewRequest("GET", "/privat", nil)
	req.Header.Set("X-API-Key", "geheim")
	if rec := do(req); rec.Code != http.StatusOK {
		t.Fatalf("geschütztes GET mit Token: %d", rec.Code)
	}

	// OPTIONS ist ohne Token erlaubt und nennt die erlaubten Methoden.
	req = httptest.NewRequest("OPTIONS", "/x", nil)
	rec := do(req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS: %d", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); !strings.Contains(allow, "GET") {
		t.Fatalf("OPTIONS Allow: %q", allow)
	}

	req = httptest.NewRequest("DELETE", "/x", nil)
	req.Header.Set("X-API-Key", "geheim")
	if rec := do(req); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("nicht erlaubte Methode: %d", rec.Code)
	}

	req = httptest.NewRequest("POST", "/x", strings.NewReader("zu lang"))
	req.Header.Set("X-API-Key", "geheim")
	if rec := do(req); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("zu großer Body: %d", rec.Code)
	}
}

func TestServerAuthDisabledIgnoresKey(t *testing.T) {
	s := newTestServer(t, Config{APIKey: "geheim"})
	if err := s.Route("POST", "/x", "X", false); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/x", strings.NewReader("ok"))
	rec := httptest.NewRecorder()
	s.serveHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Authentifizierung deaktiviert: %d", rec.Code)
	}
}

func TestServerHeadFallsBackToGet(t *testing.T) {
	s := newTestServer(t, Config{AllowedMethods: []string{"GET", "HEAD"}})
	if err := s.Route("GET", "/x", "X", false); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("HEAD", "/x", nil)
	rec := httptest.NewRecorder()
	s.serveHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD ohne eigene Route: %d", rec.Code)
	}
}

func TestClientIP(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:54321":          "127.0.0.1",
		"[::1]:8080":               "::1",
		"[::ffff:192.168.1.2]:443": "192.168.1.2",
		"203.0.113.9":              "203.0.113.9",
		"[2001:db8::1]:443":        "2001:db8::1",
	}
	for in, want := range cases {
		if got := clientIP(in); got != want {
			t.Errorf("clientIP(%q) = %q, erwartet %q", in, got, want)
		}
	}
}

func TestServerAccessCheck(t *testing.T) {
	calls := 0
	s := New(Config{
		AllowedMethods: []string{"GET"},
		AccessCheck: func(ip string) bool {
			return ip != "203.0.113.9"
		},
	}, nopLogger{}, func(req host.APIRequest, proc string) host.APIResponse {
		calls++
		return host.APIResponse{Status: 200, Body: "ok"}
	})
	if err := s.Route("GET", "/x", "X", false); err != nil {
		t.Fatal(err)
	}

	do := func(remote string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/x", nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		s.serveHTTP(rec, req)
		return rec
	}

	if rec := do("203.0.113.9:1234"); rec.Code != http.StatusForbidden {
		t.Fatalf("gesperrte IP: %d", rec.Code)
	}
	if calls != 0 {
		t.Fatalf("Handler wurde trotz Sperre aufgerufen")
	}
	if rec := do("127.0.0.1:1234"); rec.Code != http.StatusOK {
		t.Fatalf("erlaubte IP: %d", rec.Code)
	}
	if calls != 1 {
		t.Fatalf("Handler-Aufrufe: %d", calls)
	}
}

func TestServerWildcardMethodRequiresAuthForWrites(t *testing.T) {
	s := newTestServer(t, Config{
		APIKey:         "geheim",
		AuthEnabled:    true,
		AllowedMethods: []string{"GET", "POST"},
	})
	if err := s.Route("*", "/x", "X", false); err != nil {
		t.Fatal(err)
	}
	do := func(method, token string) int {
		req := httptest.NewRequest(method, "/x", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		s.serveHTTP(rec, req)
		return rec.Code
	}

	// Die Platzhaltermethode ändert nichts an der methodenbezogenen
	// Authentifizierung: GET bleibt anonym, POST benötigt einen Token.
	if code := do("GET", ""); code != http.StatusOK {
		t.Fatalf("anonymes GET über *-Route: %d", code)
	}
	if code := do("POST", ""); code != http.StatusUnauthorized {
		t.Fatalf("POST über *-Route ohne Token: %d", code)
	}
	if code := do("POST", "geheim"); code != http.StatusOK {
		t.Fatalf("POST über *-Route mit Token: %d", code)
	}
}

func TestHealthEndpoint(t *testing.T) {
	accessCalls := 0
	s := New(Config{
		APIKey:         "geheim",
		AuthEnabled:    true,
		AllowedMethods: []string{"GET", "HEAD"},
		AccessCheck: func(string) bool {
			accessCalls++
			return false
		},
	}, nopLogger{}, func(req host.APIRequest, proc string) host.APIResponse {
		t.Fatalf("Health-Endpunkt darf keinen VBX-Handler aufrufen: %s", proc)
		return host.APIResponse{}
	})

	// GET liefert ohne Token und trotz sperrender Zugriffskontrolle 200.
	req := httptest.NewRequest("GET", HealthPath, nil)
	rec := httptest.NewRecorder()
	s.serveHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d", HealthPath, rec.Code)
	}
	if got := rec.Body.String(); got != "ok\n" {
		t.Fatalf("Health-Body = %q", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}

	// HEAD ist erlaubt und liefert keinen Körper.
	req = httptest.NewRequest("HEAD", HealthPath, nil)
	rec = httptest.NewRecorder()
	s.serveHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD %s: %d", HealthPath, rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("HEAD-Body = %q", rec.Body.String())
	}

	// Schreibende Methoden werden abgelehnt.
	req = httptest.NewRequest("POST", HealthPath, nil)
	rec = httptest.NewRecorder()
	s.serveHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST %s: %d", HealthPath, rec.Code)
	}
	if accessCalls != 0 {
		t.Fatalf("Zugriffskontrolle wurde für Health aufgerufen: %d", accessCalls)
	}
}

func TestHealthEndpointOverHTTP(t *testing.T) {
	s := newTestServer(t, Config{Bind: "127.0.0.1:0"})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		_ = s.Stop(ctx)
	}()

	s.mu.RLock()
	addr := s.ln.Addr().String()
	s.mu.RUnlock()

	resp, err := http.Get("http://" + addr + HealthPath)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", HealthPath, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok\n" {
		t.Fatalf("Health-Body = %q", string(body))
	}
}

func TestServerUnknownRouteNotFound(t *testing.T) {
	s := newTestServer(t, Config{AllowedMethods: []string{"GET"}})
	if err := s.Route("GET", "/x", "X", false); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/gibt-es-nicht", nil)
	rec := httptest.NewRecorder()
	s.serveHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unbekannte Route: %d", rec.Code)
	}
}

func TestServerStartStop(t *testing.T) {
	s := newTestServer(t, Config{Bind: "127.0.0.1:0"})
	if err := s.Route("GET", "/x", "X", false); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	if !s.Started() {
		t.Fatal("Server meldet nicht gestartet")
	}
	if err := s.Start(); err == nil {
		t.Fatal("zweiter Start wurde akzeptiert")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := s.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if s.Started() {
		t.Fatal("Server meldet nach Stop noch gestartet")
	}
}
