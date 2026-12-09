// Package api implementiert den HTTP-Server der VBXD-Runtime.
//
// Der Server ist eine Runtime-Funktion und nicht an den Dienstbetrieb
// gebunden. Endpunkte werden von VBX-Prozeduren bedient; die Zuordnung
// Methode/Pfad -> Prozedurname verwaltet die Runtime.
package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"vbxc/host"
)

// Config ist die Serverkonfiguration (aus vbxd.Config.API).
type Config struct {
	Bind           string
	APIKey         string
	AuthEnabled    bool
	TLSCert        string
	TLSKey         string
	AllowedMethods []string
	MaxBodyBytes   int
	// AccessCheck ist die optionale IP-Zugriffskontrolle. nil bedeutet:
	// keine zusätzliche Einschränkung. Die Funktion erhält die IP-Adresse
	// des Aufrufers ohne Port.
	AccessCheck func(ip string) bool
	// ReadAllowed steuert, ob GET- und HEAD-Anfragen ausgeführt werden
	// dürfen. nil bedeutet: ja (Standard). Die Berechtigung stammt aus der
	// Dienstkonfiguration und ist von der Authentifizierung unabhängig.
	ReadAllowed *bool
}

// Logger ist die minimale Protokollschnittstelle.
type Logger interface {
	Logf(level host.Level, format string, args ...any)
}

// HealthPath ist der eingebaute Status-Endpunkt der Runtime. Er steht
// unabhängig von Authentifizierung, Zugriffskontrolle und Berechtigungen zur
// Verfügung und wird von Docker-Healthchecks verwendet.
const HealthPath = "/healthz"

// Route verbindet eine HTTP-Methode und einen Pfad mit einer VBX-Prozedur.
type Route struct {
	Method      string
	Path        string
	Handler     string
	RequireAuth bool
}

// Server ist der HTTP-Server. Er kann Endpunkte auch vor dem Start aufnehmen.
type Server struct {
	cfg     Config
	log     Logger
	handler func(host.APIRequest, string) host.APIResponse

	mu      sync.RWMutex
	routes  []Route
	srv     *http.Server
	ln      net.Listener
	started bool
}

// New erstellt einen Server. handler wird für jede passende Anfrage mit dem
// Namen der zugeordneten VBX-Prozedur aufgerufen und muss eine Antwort liefern.
func New(cfg Config, log Logger, handler func(host.APIRequest, string) host.APIResponse) *Server {
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = 1 << 20
	}
	if len(cfg.AllowedMethods) == 0 {
		cfg.AllowedMethods = []string{"GET", "HEAD", "OPTIONS", "POST", "PUT", "PATCH", "DELETE"}
	}
	return &Server{cfg: cfg, log: log, handler: handler}
}

// Route registriert einen Endpunkt. Ein bereits vorhandener Eintrag für
// dieselbe Methode und denselben Pfad wird ersetzt. requireAuth erzwingt
// einen gültigen Token auch für lesende Methoden wie GET und HEAD.
func (s *Server) Route(method, path, handlerName string, requireAuth bool) error {
	method = strings.ToUpper(strings.TrimSpace(method))
	path = strings.TrimSpace(path)
	if method == "" || path == "" || handlerName == "" {
		return errors.New("Methode, Pfad und Handler müssen gesetzt sein")
	}
	if method != "*" {
		allowed := false
		for _, m := range s.cfg.AllowedMethods {
			if strings.EqualFold(m, method) {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("Methode %s ist nicht erlaubt", method)
		}
	}
	if !strings.HasPrefix(path, "/") {
		return errors.New("Pfad muss mit '/' beginnen")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.routes {
		if s.routes[i].Method == method && s.routes[i].Path == path {
			s.routes[i].Handler = handlerName
			s.routes[i].RequireAuth = requireAuth
			return nil
		}
	}
	s.routes = append(s.routes, Route{
		Method:      method,
		Path:        path,
		Handler:     handlerName,
		RequireAuth: requireAuth,
	})
	return nil
}

// Start öffnet die Bind-Adresse und bedient Anfragen in einer Goroutine.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return errors.New("HTTP-Server läuft bereits")
	}
	ln, err := net.Listen("tcp", s.cfg.Bind)
	if err != nil {
		return err
	}
	s.ln = ln
	s.srv = &http.Server{
		Handler:           http.HandlerFunc(s.serveHTTP),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          nil,
	}
	s.started = true
	scheme := "http"
	if s.cfg.TLSCert != "" {
		scheme = "https"
	}
	s.log.Logf(host.LevelInfo, "HTTP-API lauscht auf %s://%s", scheme, ln.Addr())
	if addr, ok := ln.Addr().(*net.TCPAddr); ok && !addr.IP.IsLoopback() && s.cfg.APIKey == "" {
		// Die Standardbindung ist localhost. Wer bewusst im Netzwerk
		// lauscht, soll wenigstens einen Hinweis im Protokoll finden.
		s.log.Logf(host.LevelWarning, "HTTP-API ist ohne API-Schlüssel im Netzwerk erreichbar (%s); api.api_key setzen oder Bind-Adresse auf localhost beschränken", addr)
	}
	go func(srv *http.Server) {
		var err error
		if s.cfg.TLSCert != "" {
			err = srv.ServeTLS(ln, s.cfg.TLSCert, s.cfg.TLSKey)
		} else {
			err = srv.Serve(ln)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.log.Logf(host.LevelError, "HTTP-API beendet: %v", err)
		}
	}(s.srv)
	return nil
}

// Stop fährt den Server kontrolliert herunter.
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	srv := s.srv
	started := s.started
	s.started = false
	s.srv = nil
	s.ln = nil
	s.mu.Unlock()
	if !started || srv == nil {
		return nil
	}
	err := srv.Shutdown(ctx)
	if err != nil {
		// Nach Ablauf des Timeouts offene Verbindungen hart schließen,
		// damit der Dienst nicht an laufenden Anfragen hängen bleibt.
		_ = srv.Close()
	}
	return err
}

// Started meldet, ob der Server läuft.
func (s *Server) Started() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.started
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			s.log.Logf(host.LevelError, "API-Panic bei %s %s: %v", r.Method, r.URL.Path, rec)
			http.Error(w, "interner Fehler", http.StatusInternalServerError)
		}
	}()
	// Der Health-Endpunkt ist bewusst vor Authentifizierung und
	// Zugriffskontrolle eingeordnet: Ein Container-Healthcheck soll die
	// Funktionsfähigkeit des HTTP-Dienstes prüfen, ohne einen API-Schlüssel
	// zu benötigen. Er liefert keine fachlichen Daten.
	if r.URL.Path == HealthPath {
		s.serveHealth(w, r)
		return
	}
	if s.cfg.AccessCheck != nil {
		ip := clientIP(r.RemoteAddr)
		if !s.cfg.AccessCheck(ip) {
			s.log.Logf(host.LevelDebug, "API-Zugriff von %s durch OnAccess abgelehnt", ip)
			http.Error(w, "Zugriff nicht erlaubt", http.StatusForbidden)
			return
		}
	}
	if !s.methodAllowed(r.Method) {
		w.Header().Set("Allow", s.allowHeader())
		http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
		return
	}

	route, params, ok := s.lookup(r.Method, r.URL.Path)
	// HEAD verwendet dieselbe Route wie GET, wenn keine eigene HEAD-Route
	// registriert ist. Go unterdrückt den Antwortkörper automatisch.
	if r.Method == http.MethodHead && (!ok || route.Method == "*") {
		if getRoute, getParams, getOK := s.lookup(http.MethodGet, r.URL.Path); getOK {
			route, params, ok = getRoute, getParams, true
		}
	}
	// OPTIONS beantwortet die Frage nach den unterstützten Methoden, sofern
	// keine ausdrückliche OPTIONS-Route registriert ist.
	if r.Method == http.MethodOptions && (!ok || route.Method == "*") {
		w.Header().Set("Allow", s.allowHeader())
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !s.authorized(r, route) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="vbxd"`)
		http.Error(w, "nicht autorisiert", http.StatusUnauthorized)
		return
	}
	if isReadMethod(r.Method) && !s.readAllowed() {
		s.log.Logf(host.LevelDebug, "API-Zugriff verweigert: Leseberechtigung fehlt (api.permissions.read)")
		http.Error(w, "Leseberechtigung fehlt", http.StatusForbidden)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, int64(s.cfg.MaxBodyBytes)+1))
	if err != nil {
		http.Error(w, "Anfrage konnte nicht gelesen werden", http.StatusBadRequest)
		return
	}
	if len(body) > s.cfg.MaxBodyBytes {
		http.Error(w, "Anfrage zu groß", http.StatusRequestEntityTooLarge)
		return
	}
	headers := make(map[string]string, len(r.Header))
	for k, vals := range r.Header {
		headers[k] = strings.Join(vals, ", ")
	}
	req := host.APIRequest{
		Method:     r.Method,
		Path:       r.URL.Path,
		Query:      r.URL.RawQuery,
		RemoteAddr: r.RemoteAddr,
		Headers:    headers,
		Body:       string(body),
		Params:     params,
	}
	resp := s.handler(req, route.Handler)
	if resp.Status == 0 {
		resp.Status = http.StatusOK
	}
	for k, v := range resp.Headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(resp.Status)
	_, _ = io.WriteString(w, resp.Body)
	s.log.Logf(host.LevelDebug, "API %s %s -> %d (%s)", r.Method, r.URL.Path, resp.Status, route.Handler)
}

// serveHealth beantwortet den eingebauten Status-Endpunkt. Ein laufender
// HTTP-Server ist der Nachweis, dass die API gestartet wurde und Anfragen
// annimmt.
func (s *Server) serveHealth(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
	default:
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, "ok\n")
	}
}

func (s *Server) methodAllowed(method string) bool {
	for _, m := range s.cfg.AllowedMethods {
		if strings.EqualFold(m, method) {
			return true
		}
	}
	return false
}

// allowHeader liefert die Liste der erlaubten Methoden für 405- und
// OPTIONS-Antworten.
func (s *Server) allowHeader() string {
	return strings.Join(s.cfg.AllowedMethods, ", ")
}

// authorized prüft die Authentifizierung nach Methode und Route.
//
// Ist die globale Authentifizierung aktiviert, verlangen schreibende Methoden
// immer einen gültigen Token. GET, HEAD und OPTIONS sind standardmäßig anonym,
// können aber pro Route über requireAuth geschützt werden. Ist die
// Authentifizierung deaktiviert, bleiben die Routen anonym; ein trotzdem
// mitgesendeter Token muss in jedem Fall gültig sein und wird niemals als
// anonyme Anfrage behandelt.
func (s *Server) authorized(r *http.Request, route Route) bool {
	token := requestToken(r)
	if !s.cfg.AuthEnabled {
		if token == "" {
			return true
		}
		return s.cfg.APIKey != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.cfg.APIKey)) == 1
	}
	if s.cfg.APIKey == "" {
		// Authentifizierung ist aktiviert, aber kein Schlüssel verfügbar:
		// Zugriffe werden abgelehnt, statt ungeschützt durchzulaufen.
		return false
	}
	if token != "" {
		return subtle.ConstantTimeCompare([]byte(token), []byte(s.cfg.APIKey)) == 1
	}
	if route.RequireAuth {
		return false
	}
	switch strings.ToUpper(r.Method) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

// readAllowed liefert die Leseberechtigung; ohne ausdrückliche Angabe ist
// Lesen erlaubt.
func (s *Server) readAllowed() bool {
	return s.cfg.ReadAllowed == nil || *s.cfg.ReadAllowed
}

// isReadMethod meldet, ob eine Methode ausschließlich lesend ist.
func isReadMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead:
		return true
	default:
		return false
	}
}

// requestToken liest den Bearer-Token oder den älteren X-API-Key-Header.
func requestToken(r *http.Request) string {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		if token := strings.TrimSpace(auth[len("Bearer "):]); token != "" {
			return token
		}
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

// clientIP entfernt den Port aus RemoteAddr und normalisiert die Adresse.
// IPv4-in-IPv6-Adressen werden auf ihre IPv4-Form abgebildet.
func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host = strings.Trim(host, "[]")
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().String()
	}
	return host
}

// lookup sucht die passende Route. Bei mehreren Treffern gewinnt die
// spezifischste Route: feste Segmente vor {param} vor "*". Dadurch kann ein
// allgemeiner Zweig wie /api/* einen exakten Pfad /api/status nicht
// überschreiben, unabhängig von der Registrierungsreihenfolge.
func (s *Server) lookup(method, path string) (Route, map[string]string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var best Route
	var bestParams map[string]string
	bestScore := -1
	for _, rt := range s.routes {
		if rt.Method != "*" && !strings.EqualFold(rt.Method, method) {
			continue
		}
		params, ok := matchPath(rt.Path, path)
		if !ok {
			continue
		}
		score := routeScore(rt.Path)
		if rt.Method != "*" {
			// Eine Route für die konkrete Methode geht der Platzhalter-
			// methode vor.
			score += 1000
		}
		if score > bestScore {
			best, bestParams, bestScore = rt, params, score
		}
	}
	if bestScore < 0 {
		return Route{}, nil, false
	}
	return best, bestParams, true
}

// routeScore bewertet die Spezifität eines Pfads.
func routeScore(pattern string) int {
	score := 0
	for _, seg := range splitPath(pattern) {
		switch {
		case seg == "*":
			// zählt nicht
		case strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}"):
			score += 1
		default:
			score += 2
		}
	}
	return score
}

// matchPath vergleicht ein Muster mit einem Pfad. Segmente der Form {name}
// werden als Parameter übernommen; ein letztes Segment "*" passt auf den Rest.
func matchPath(pattern, path string) (map[string]string, bool) {
	pp := splitPath(pattern)
	sp := splitPath(path)
	params := make(map[string]string)
	for i := 0; i < len(pp); i++ {
		if pp[i] == "*" && i == len(pp)-1 {
			if len(sp) > i {
				params["*"] = strings.Join(sp[i:], "/")
			}
			return params, true
		}
		if i >= len(sp) {
			return nil, false
		}
		if strings.HasPrefix(pp[i], "{") && strings.HasSuffix(pp[i], "}") {
			name := strings.TrimSuffix(strings.TrimPrefix(pp[i], "{"), "}")
			if name == "" {
				return nil, false
			}
			params[name] = sp[i]
			continue
		}
		if pp[i] != sp[i] {
			return nil, false
		}
	}
	return params, len(pp) == len(sp)
}

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}
