// Package vbxd ist die Laufzeit für VBX-Programme im Dienstbetrieb.
//
// VBXD lädt eine .vbb-Maschinencode-Datei, führt sie in derselben VM wie VBXR
// aus und ergänzt Dienstfunktionen: Lebenszyklus (OnStart, OnStop, ...),
// Timer, Ereignisverarbeitung, Logging und HTTP-API. Die Betriebssystem-
// integration liegt in eigenen Dateien und ist von der Programmausführung
// getrennt.
package vbxd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"vbxc/bytecode"
	"vbxc/host"
	"vbxc/jit"
	"vbxc/value"
	"vbxc/vbxd/api"
	"vbxc/vbxd/logging"
	"vbxc/vm"
)

// Gründe für die Beendigung.
const (
	ReasonStop     = "stop"
	ReasonShutdown = "shutdown"
)

// ErrShutdownTimeout meldet eine Überschreitung des Beendigungs-Timeouts.
var ErrShutdownTimeout = errors.New("Beendigungs-Timeout überschritten")

// timerEntry beschreibt die Definition eines Timers. Die Definition bleibt
// auch nach einem Stop erhalten; erst ein neuer Start ersetzt sie.
type timerEntry struct {
	name     string
	interval time.Duration
	oneShot  bool
	enabled  atomic.Bool
	warned   atomic.Bool

	// stop und running werden ausschließlich unter Runtime.timersMu
	// verändert. Jeder Start erzeugt einen neuen Kanal, damit eine alte
	// Auslöse-Schleife nicht versehentlich eine neuere Generation stoppt.
	stop    chan struct{}
	running bool
}

// Runtime führt ein VBX-Programm im Dienstbetrieb aus.
type Runtime struct {
	cfg *Config
	log *logging.Logger

	vm    *vm.VM
	chunk *bytecode.Chunk

	// mu serialisiert jeden Zugriff auf die VM. Timer, API-Anfragen und
	// Lebenszyklus-Aufrufe laufen dadurch nacheinander; der Interpreterzustand
	// wird nie gleichzeitig verändert.
	mu sync.Mutex

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	timersMu sync.Mutex
	timers   map[string]*timerEntry

	apiMu      sync.Mutex
	api        *api.Server
	apiPending *host.APIResponse
	pendingMu  sync.Mutex

	paused   atomic.Bool
	stopping atomic.Bool
	started  atomic.Bool

	// apiFailed merkt, ob ein api.Start-Aufruf fehlgeschlagen ist. Der
	// Dienststart gilt dann als fehlgeschlagen, auch wenn das Programm den
	// Fehlerwert ignoriert.
	apiFailed atomic.Bool
}

// NewRuntime erstellt eine Runtime für die angegebene Konfiguration.
func NewRuntime(cfg *Config, log *logging.Logger) (*Runtime, error) {
	if cfg == nil {
		return nil, errors.New("keine Konfiguration")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if log == nil {
		return nil, errors.New("kein Logger")
	}
	if _, err := os.Stat(cfg.Program); err != nil {
		return nil, fmt.Errorf("Programm %s: %w", cfg.Program, err)
	}
	return &Runtime{
		cfg:    cfg,
		log:    log,
		timers: make(map[string]*timerEntry),
	}, nil
}

// Start lädt das Programm, führt den Hauptteil aus und ruft OnStart auf.
//
// Der Hauptteil eines Dienstprogramms soll nur Definitionen, Konfiguration
// und die Einrichtung von Timern/API enthalten und danach zurückkehren.
func (r *Runtime) Start(ctx context.Context) error {
	if r.started.Load() {
		return errors.New("Runtime läuft bereits")
	}
	if err := r.load(ctx); err != nil {
		return err
	}

	// Der Host muss vor dem Hauptteil gesetzt sein, damit api.* und timer.*
	// bereits während der Initialisierung funktionieren.
	host.Set(r)
	defer func() {
		if !r.started.Load() {
			host.Set(nil)
		}
	}()

	r.mu.Lock()
	err := r.vm.Run(r.chunk)
	r.mu.Unlock()
	if err != nil {
		return fmt.Errorf("Programmstart: %w", err)
	}

	// OnStart ist für Dienstprogramme verpflichtend; ein Fehler verhindert
	// einen erfolgreichen Start.
	if err := r.callLifecycle("OnStart", r.timeout()); err != nil {
		r.log.Errorf("%v", err)
		r.stopAllTimers()
		_ = r.stopAPI(2 * time.Second)
		return fmt.Errorf("Dienststart fehlgeschlagen: %w", err)
	}
	if r.apiFailed.Load() {
		r.stopAllTimers()
		_ = r.stopAPI(2 * time.Second)
		return errors.New("Dienststart fehlgeschlagen: HTTP-API konnte nicht gestartet werden")
	}

	r.started.Store(true)
	r.log.EventServiceStarted()
	return nil
}

func (r *Runtime) load(ctx context.Context) error {
	f, err := os.Open(r.cfg.Program)
	if err != nil {
		return err
	}
	defer f.Close()
	chunk, prog, err := jit.LoadRunFile(f)
	if err != nil {
		return err
	}
	if prog == nil {
		return errors.New("Datei enthält keinen vorab erzeugten Maschinencode; bitte mit 'vbxc build' erzeugen")
	}
	mode := chunk.RuntimeMode()
	if mode != bytecode.ModeService {
		return fmt.Errorf("Die Datei %s ist nicht für den Dienstbetrieb kompiliert (Modus %q); bitte mit 'vbxc build windows|linux ... -service' neu erzeugen", r.cfg.Program, mode)
	}
	for _, proc := range []string{"OnStart", "OnStop"} {
		if !chunk.HasProc(proc) {
			return fmt.Errorf("Dienstprogramm %s: verpflichtende Prozedur %s fehlt", r.cfg.Program, proc)
		}
	}
	r.ctx, r.cancel = context.WithCancel(ctx)
	r.chunk = chunk
	r.vm = vm.New()
	r.vm.Out = r.log.Writer()
	r.vm.SetJIT(prog)
	return nil
}

func (r *Runtime) timeout() time.Duration {
	return time.Duration(r.cfg.ShutdownTimeout) * time.Millisecond
}

// Logger liefert den Logger der Runtime (host.Host-Schnittstelle).
func (r *Runtime) Logger() host.Logger { return r.log }

// Started meldet, ob das Programm erfolgreich gestartet wurde.
func (r *Runtime) Started() bool { return r.started.Load() }

// Paused meldet, ob der Dienst pausiert ist.
func (r *Runtime) Paused() bool { return r.paused.Load() }

// Pause pausiert die Timer-Auslösung und ruft OnPause auf. Laufende Aufgaben
// werden nicht unterbrochen; die API bedient weiterhin Anfragen.
func (r *Runtime) Pause() error {
	if r.stopping.Load() {
		return errors.New("Dienst wird beendet")
	}
	r.paused.Store(true)
	r.log.Infof("Dienst pausiert")
	return r.callLifecycle("OnPause", r.timeout())
}

// Continue setzt den Dienst nach Pause fort und ruft OnContinue auf.
func (r *Runtime) Continue() error {
	if r.stopping.Load() {
		return errors.New("Dienst wird beendet")
	}
	r.paused.Store(false)
	r.log.Infof("Dienst fortgesetzt")
	return r.callLifecycle("OnContinue", r.timeout())
}

// Shutdown beendet den Dienst kontrolliert.
//
// Reihenfolge: API stoppen (keine neuen Anfragen mehr), keine neuen Timer,
// OnShutdown (beim Herunterfahren des Systems), OnStop, Ressourcen freigeben.
// Jeder VBX-Aufruf ist durch das Beendigungs-Timeout begrenzt; ein blockierter
// Aufruf verhindert die Freigabe nicht.
func (r *Runtime) Shutdown(ctx context.Context, reason string) error {
	if !r.stopping.CompareAndSwap(false, true) {
		return nil
	}
	timeout := r.timeout()
	if deadline, ok := ctx.Deadline(); ok {
		if d := time.Until(deadline); d < timeout {
			timeout = d
		}
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	deadline := time.Now().Add(timeout)
	r.log.Infof("Beendigung eingeleitet (%s, Timeout %s)", reason, timeout)

	// 1./2./3. API kontrolliert beenden; keine neuen HTTP-Anfragen mehr.
	if err := r.stopAPI(time.Until(deadline)); err != nil {
		r.log.Warnf("HTTP-API beim Beenden: %v", err)
	}

	// 4. Keine neuen Timer-Auslösungen mehr; laufende Rückrufe werden
	// anschließend abgewartet.
	r.stopAllTimers()

	var firstErr error
	// OnShutdown nur beim Herunterfahren des Betriebssystems.
	if reason == ReasonShutdown {
		if err := r.callLifecycle("OnShutdown", time.Until(deadline)); err != nil {
			r.log.Errorf("%v", err)
			firstErr = err
		}
	}

	// 4. OnStop; ein Fehler verhindert die Freigabe nicht.
	if err := r.callLifecycle("OnStop", time.Until(deadline)); err != nil {
		r.log.Errorf("%v", err)
		if firstErr == nil {
			firstErr = err
		}
		if errors.Is(err, context.DeadlineExceeded) || time.Until(deadline) <= 0 {
			firstErr = fmt.Errorf("%w: %v", ErrShutdownTimeout, err)
		}
	}

	// 5./6. Timerdefinitionen freigeben und laufende Rückrufe bis zum
	// verbleibenden Zeitfenster abwarten; das Log schließt der Aufrufer.
	r.clearTimers()
	r.waitTimers(time.Until(deadline))
	r.started.Store(false)
	host.Set(nil)
	if r.cancel != nil {
		r.cancel()
	}
	switch {
	case firstErr == nil:
		r.log.EventServiceStopped()
	case errors.Is(firstErr, ErrShutdownTimeout):
		r.log.EventRuntimeFatalError(firstErr)
	default:
		r.log.EventServiceWarning("Beendigung mit Fehlern: " + firstErr.Error())
	}
	return firstErr
}

// callLifecycle ruft eine Lebenszyklusprozedur mit Timeout auf. Fehlt eine
// optionale Prozedur, ist das kein Fehler; OnStart/OnStop werden bereits beim
// Laden erzwungen.
func (r *Runtime) callLifecycle(name string, timeout time.Duration) error {
	if r.vm == nil {
		return nil
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	done := make(chan error, 1)
	go func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.vm.HasProc(name) {
			done <- nil
			return
		}
		_, err := r.vm.CallProc(name, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("%s: %w (nach %s)", name, ErrShutdownTimeout, timeout)
	}
}

// ---------- Timer ----------

// TimerStart erstellt einen Timer oder aktualisiert einen vorhandenen. Ein
// erneuter Start erzeugt keinen zweiten Timer, sondern übernimmt das neue
// Intervall und aktiviert die Auslösung.
func (r *Runtime) TimerStart(name string, interval time.Duration, oneShot bool) error {
	if name == "" {
		return errors.New("Name darf nicht leer sein")
	}
	if interval <= 0 {
		return errors.New("Intervall muss größer als 0 sein")
	}
	if r.stopping.Load() {
		return errors.New("Dienst wird beendet")
	}

	r.timersMu.Lock()
	if r.stopping.Load() {
		r.timersMu.Unlock()
		return errors.New("Dienst wird beendet")
	}
	entry, ok := r.timers[name]
	if !ok {
		entry = &timerEntry{name: name}
		r.timers[name] = entry
	} else {
		r.stopTimerLocked(entry)
	}
	entry.interval = interval
	entry.oneShot = oneShot
	r.startTimerLocked(entry)
	r.timersMu.Unlock()

	r.log.Debugf("Timer '%s' gestartet (Intervall %s, oneShot=%v)", name, interval, oneShot)
	return nil
}

// TimerStop stoppt einen Timer. Definition und Intervall bleiben erhalten,
// damit Restart den Timer später wieder aufnehmen kann.
func (r *Runtime) TimerStop(name string) error {
	r.timersMu.Lock()
	entry, ok := r.timers[name]
	if !ok {
		r.timersMu.Unlock()
		return fmt.Errorf("Timer '%s' existiert nicht", name)
	}
	r.stopTimerLocked(entry)
	entry.enabled.Store(false)
	r.timersMu.Unlock()

	r.log.Debugf("Timer '%s' gestoppt", name)
	return nil
}

// TimerStopAll stoppt alle Timer, behält aber ihre Definitionen.
func (r *Runtime) TimerStopAll() error {
	r.timersMu.Lock()
	for _, entry := range r.timers {
		r.stopTimerLocked(entry)
		entry.enabled.Store(false)
	}
	r.timersMu.Unlock()
	return nil
}

// TimerRestart startet einen Timer mit seinem zuletzt gespeicherten Intervall
// neu.
func (r *Runtime) TimerRestart(name string) error {
	if r.stopping.Load() {
		return errors.New("Dienst wird beendet")
	}
	r.timersMu.Lock()
	if r.stopping.Load() {
		r.timersMu.Unlock()
		return errors.New("Dienst wird beendet")
	}
	entry, ok := r.timers[name]
	if !ok {
		r.timersMu.Unlock()
		return fmt.Errorf("Timer '%s' existiert nicht", name)
	}
	r.stopTimerLocked(entry)
	r.startTimerLocked(entry)
	r.timersMu.Unlock()
	return nil
}

// TimerSetInterval ändert das Intervall eines Timers. Ein laufender Timer
// beginnt die Zeitmessung neu; ein gestoppter Timer übernimmt nur den neuen
// Wert und bleibt gestoppt.
func (r *Runtime) TimerSetInterval(name string, interval time.Duration) error {
	if interval <= 0 {
		return errors.New("Intervall muss größer als 0 sein")
	}
	if r.stopping.Load() {
		return errors.New("Dienst wird beendet")
	}
	r.timersMu.Lock()
	if r.stopping.Load() {
		r.timersMu.Unlock()
		return errors.New("Dienst wird beendet")
	}
	entry, ok := r.timers[name]
	if !ok {
		r.timersMu.Unlock()
		return fmt.Errorf("Timer '%s' existiert nicht", name)
	}
	entry.interval = interval
	if entry.running {
		r.stopTimerLocked(entry)
		r.startTimerLocked(entry)
	}
	r.timersMu.Unlock()
	return nil
}

// TimerSetEnabled aktiviert oder deaktiviert einen Timer. Ein deaktivierter
// Timer behält Definition und Intervall.
func (r *Runtime) TimerSetEnabled(name string, enabled bool) error {
	if enabled && r.stopping.Load() {
		return errors.New("Dienst wird beendet")
	}
	r.timersMu.Lock()
	if enabled && r.stopping.Load() {
		r.timersMu.Unlock()
		return errors.New("Dienst wird beendet")
	}
	entry, ok := r.timers[name]
	if !ok {
		r.timersMu.Unlock()
		return fmt.Errorf("Timer '%s' existiert nicht", name)
	}
	if enabled {
		if !entry.running {
			r.startTimerLocked(entry)
		} else {
			entry.enabled.Store(true)
		}
	} else {
		r.stopTimerLocked(entry)
		entry.enabled.Store(false)
	}
	r.timersMu.Unlock()
	return nil
}

// TimerExists meldet, ob ein Timer registriert ist.
func (r *Runtime) TimerExists(name string) bool {
	r.timersMu.Lock()
	defer r.timersMu.Unlock()
	_, ok := r.timers[name]
	return ok
}

// TimerEnabled liefert den Aktivierungsstatus eines Timers.
func (r *Runtime) TimerEnabled(name string) (bool, error) {
	r.timersMu.Lock()
	defer r.timersMu.Unlock()
	entry, ok := r.timers[name]
	if !ok {
		return false, fmt.Errorf("Timer '%s' existiert nicht", name)
	}
	return entry.enabled.Load(), nil
}

// TimerInterval liefert das aktuelle Intervall eines Timers.
func (r *Runtime) TimerInterval(name string) (time.Duration, error) {
	r.timersMu.Lock()
	defer r.timersMu.Unlock()
	entry, ok := r.timers[name]
	if !ok {
		return 0, fmt.Errorf("Timer '%s' existiert nicht", name)
	}
	return entry.interval, nil
}

// startTimerLocked startet eine neue Auslöse-Schleife. Der Aufrufer hält
// timersMu.
func (r *Runtime) startTimerLocked(entry *timerEntry) {
	stop := make(chan struct{})
	entry.stop = stop
	entry.running = true
	entry.enabled.Store(true)
	entry.warned.Store(false)
	interval, oneShot := entry.interval, entry.oneShot
	r.wg.Add(1)
	go r.runTimer(entry, interval, oneShot, stop)
}

// stopTimerLocked beendet die aktuelle Auslöse-Schleife. Der Aufrufer hält
// timersMu.
func (r *Runtime) stopTimerLocked(entry *timerEntry) {
	if entry.running {
		close(entry.stop)
		entry.running = false
	}
}

// stopAllTimers beendet alle Timer, behält aber ihre Definitionen. Dadurch
// können OnStop und timer.StopAll weiterhin auf die Timer zugreifen, ohne dass
// ein bereits vom Herunterfahren gestoppter Timer als unbekannt gilt.
func (r *Runtime) stopAllTimers() {
	r.timersMu.Lock()
	for _, entry := range r.timers {
		r.stopTimerLocked(entry)
		entry.enabled.Store(false)
	}
	r.timersMu.Unlock()
}

// clearTimers entfernt nach dem Lebenszyklus alle Timerdefinitionen.
func (r *Runtime) clearTimers() {
	r.timersMu.Lock()
	for name, entry := range r.timers {
		r.stopTimerLocked(entry)
		entry.enabled.Store(false)
		delete(r.timers, name)
	}
	r.timersMu.Unlock()
}

// waitTimers wartet bis zum angegebenen Zeitfenster auf das Ende aller
// Timer-Rückrufe. Ein blockierter Rückruf darf das Herunterfahren nicht
// unbegrenzt aufhalten; in diesem Fall wird eine Warnung protokolliert.
func (r *Runtime) waitTimers(timeout time.Duration) {
	if timeout <= 0 {
		return
	}
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		r.log.Warnf("Beendigung: Timer-Rückrufe nach %s nicht abgeschlossen", timeout)
	}
}

func (r *Runtime) runTimer(entry *timerEntry, interval time.Duration, oneShot bool, stop <-chan struct{}) {
	defer r.wg.Done()
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-stop:
			return
		case <-tick.C:
			if !entry.enabled.Load() || r.paused.Load() || r.stopping.Load() {
				continue
			}
			r.fireTimer(entry)
			if oneShot {
				r.markTimerStopped(entry, stop)
				return
			}
		}
	}
}

// markTimerStopped beendet einen einmaligen Timer nach seiner Auslösung. Die
// Definition bleibt für ein späteres Restart erhalten. Eine inzwischen
// gestartete neue Generation wird nicht verändert.
func (r *Runtime) markTimerStopped(entry *timerEntry, stop <-chan struct{}) {
	r.timersMu.Lock()
	defer r.timersMu.Unlock()
	current, ok := r.timers[entry.name]
	if !ok || current != entry || entry.stop != stop {
		return
	}
	entry.enabled.Store(false)
	entry.running = false
}

// fireTimer ruft die Ereignisprozedur eines Timers auf. Fehler werden
// protokolliert, beenden aber nicht den Dienst.
func (r *Runtime) fireTimer(entry *timerEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping.Load() {
		return
	}
	proc := host.TimerProcName(entry.name)
	var args []value.Value
	if !r.vm.HasProc(proc) {
		if !r.vm.HasProc("OnTimer") {
			if !entry.warned.Swap(true) {
				r.log.Warnf("Timer '%s': weder %s noch OnTimer vorhanden", entry.name, proc)
			}
			return
		}
		proc = "OnTimer"
		args = []value.Value{value.StrVal(entry.name)}
	}
	if _, err := r.vm.CallProc(proc, args); err != nil {
		r.log.Errorf("Timer '%s' (%s): %v", entry.name, proc, err)
	}
}

// ---------- HTTP-API ----------

// APIStart startet den HTTP-Server.
func (r *Runtime) APIStart() error {
	if !r.cfg.API.Enabled {
		return errors.New("HTTP-API ist in der Konfiguration deaktiviert (api.enabled)")
	}
	if r.stopping.Load() {
		return errors.New("Dienst wird beendet")
	}
	r.apiMu.Lock()
	defer r.apiMu.Unlock()
	if r.api == nil {
		r.api = r.newAPIServer()
	}
	if r.api.Started() {
		return errors.New("HTTP-Server läuft bereits")
	}
	if err := r.api.Start(); err != nil {
		r.apiFailed.Store(true)
		r.log.EventAPIStartFailed(err)
		return err
	}
	return nil
}

// APIStop stoppt den HTTP-Server.
func (r *Runtime) APIStop() error {
	return r.stopAPI(5 * time.Second)
}

func (r *Runtime) stopAPI(timeout time.Duration) error {
	r.apiMu.Lock()
	srv := r.api
	r.apiMu.Unlock()
	if srv == nil || !srv.Started() {
		return nil
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return srv.Stop(ctx)
}

// APIRoute registriert einen Endpunkt.
func (r *Runtime) APIRoute(method, path, handler string, requireAuth bool) error {
	r.apiMu.Lock()
	defer r.apiMu.Unlock()
	if r.api == nil {
		r.api = r.newAPIServer()
	}
	return r.api.Route(method, path, handler, requireAuth)
}

func (r *Runtime) newAPIServer() *api.Server {
	// Ein direkt gesetzter Legacy-Schlüssel (api.api_key) aktiviert die
	// Prüfung ebenfalls, damit eine bestehende Konfiguration nicht
	// ungeschützt weiterläuft.
	authEnabled := r.cfg.API.Authentication.Enabled || r.cfg.EffectiveAPIKey() != ""
	return api.New(api.Config{
		Bind:           r.cfg.API.Bind,
		APIKey:         r.cfg.EffectiveAPIKey(),
		AuthEnabled:    authEnabled,
		TLSCert:        r.cfg.API.TLSCert,
		TLSKey:         r.cfg.API.TLSKey,
		AllowedMethods: r.cfg.API.AllowedMethods,
		MaxBodyBytes:   r.cfg.API.MaxBodyBytes,
		AccessCheck:    r.apiAccessAllowed,
	}, r.log, r.handleAPI)
}

// apiAccessAllowed ruft die optionale VBX-Funktion OnAccess(ip) auf. Fehlt
// die Funktion, ist jede IP zugelassen. Ein Fehler in OnAccess gilt als
// Ablehnung; die Anfrage wird dann mit 403 beantwortet.
func (r *Runtime) apiAccessAllowed(ip string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.vm == nil || !r.vm.HasProc("OnAccess") {
		return true
	}
	res, err := r.vm.CallProc("OnAccess", []value.Value{value.StrVal(ip)})
	if err != nil {
		r.log.Errorf("OnAccess(%s): %v", ip, err)
		return false
	}
	return value.ToBool(res)
}

// SetAPIResponse merkt eine Antwort für den laufenden API-Aufruf vor.
func (r *Runtime) SetAPIResponse(resp host.APIResponse) {
	r.pendingMu.Lock()
	r.apiPending = &resp
	r.pendingMu.Unlock()
}

// handleAPI führt die Handler-Prozedur aus und wandelt das Ergebnis in eine
// HTTP-Antwort um.
func (r *Runtime) handleAPI(req host.APIRequest, proc string) host.APIResponse {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping.Load() {
		return host.APIResponse{Status: 503, Body: "Dienst wird beendet"}
	}
	r.pendingMu.Lock()
	r.apiPending = nil
	r.pendingMu.Unlock()

	if !r.vm.HasProc(proc) {
		r.log.Errorf("API-Handler '%s' nicht gefunden", proc)
		return host.APIResponse{Status: 500, Body: "Handler nicht gefunden"}
	}
	res, err := r.vm.CallProc(proc, []value.Value{apiRequestValue(req)})
	if err != nil {
		r.log.Errorf("API-Handler '%s': %v", proc, err)
		return host.APIResponse{Status: 500, Body: "interner Fehler"}
	}

	r.pendingMu.Lock()
	pending := r.apiPending
	r.pendingMu.Unlock()
	if pending != nil {
		return *pending
	}
	return responseFromValue(res)
}

func apiRequestValue(req host.APIRequest) value.Value {
	headers := make(map[string]value.Value, len(req.Headers))
	for k, v := range req.Headers {
		headers[k] = value.StrVal(v)
	}
	params := make(map[string]value.Value, len(req.Params))
	for k, v := range req.Params {
		params[k] = value.StrVal(v)
	}
	m := map[string]value.Value{
		"method":  value.StrVal(req.Method),
		"path":    value.StrVal(req.Path),
		"query":   value.StrVal(req.Query),
		"remote":  value.StrVal(req.RemoteAddr),
		"body":    value.StrVal(req.Body),
		"headers": {Kind: value.KindMap, Map: headers},
		"params":  {Kind: value.KindMap, Map: params},
	}
	if req.Body != "" && isJSON(req.Headers) {
		var parsed any
		if err := json.Unmarshal([]byte(req.Body), &parsed); err == nil {
			m["json"] = jsonToValue(parsed)
		}
	}
	return value.Value{Kind: value.KindMap, Map: m}
}

func isJSON(headers map[string]string) bool {
	for k, v := range headers {
		if strings.EqualFold(k, "Content-Type") {
			return strings.Contains(strings.ToLower(v), "json")
		}
	}
	return false
}

func responseFromValue(v value.Value) host.APIResponse {
	switch v.Kind {
	case value.KindMap:
		resp := host.APIResponse{Status: 200, Headers: map[string]string{}}
		if s, ok := v.Map["status"]; ok {
			if n := int(value.ToFloatSafe([]value.Value{s}, 0)); n >= 100 && n <= 599 {
				resp.Status = n
			}
		}
		if hs, ok := v.Map["headers"]; ok && hs.Kind == value.KindMap {
			for k, hv := range hs.Map {
				resp.Headers[k] = value.ToString(hv)
			}
		}
		if ct, ok := v.Map["contentType"]; ok {
			resp.Headers["Content-Type"] = value.ToString(ct)
		}
		body, ok := v.Map["body"]
		if !ok {
			return resp
		}
		if body.Kind == value.KindMap || body.Kind == value.KindArr || body.Kind == value.KindArr2D {
			if data, err := json.Marshal(valueToAny(body)); err == nil {
				resp.Body = string(data)
				if resp.Headers["Content-Type"] == "" {
					resp.Headers["Content-Type"] = "application/json; charset=utf-8"
				}
				return resp
			}
		}
		resp.Body = value.ToString(body)
		if resp.Headers["Content-Type"] == "" {
			resp.Headers["Content-Type"] = "text/plain; charset=utf-8"
		}
		return resp

	case value.KindError:
		return host.APIResponse{Status: 500, Body: v.Str, Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"}}

	case value.KindNull, value.KindNil:
		return host.APIResponse{Status: 204, Headers: map[string]string{}}

	default:
		return host.APIResponse{
			Status:  200,
			Body:    value.ToString(v),
			Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"},
		}
	}
}

func jsonToValue(v any) value.Value {
	switch t := v.(type) {
	case nil:
		return value.NullVal()
	case bool:
		return value.BoolVal(t)
	case float64:
		return value.NumVal(t)
	case string:
		return value.StrVal(t)
	case []any:
		arr := make([]value.Value, len(t))
		for i, e := range t {
			arr[i] = jsonToValue(e)
		}
		return value.Value{Kind: value.KindArr, Arr: arr}
	case map[string]any:
		m := make(map[string]value.Value, len(t))
		for k, e := range t {
			m[k] = jsonToValue(e)
		}
		return value.Value{Kind: value.KindMap, Map: m}
	default:
		return value.StrVal(fmt.Sprint(t))
	}
}

func valueToAny(v value.Value) any {
	switch v.Kind {
	case value.KindNum:
		return v.Num
	case value.KindStr:
		return v.Str
	case value.KindBool:
		return v.Bool
	case value.KindNull, value.KindNil:
		return nil
	case value.KindArr:
		arr := make([]any, len(v.Arr))
		for i, e := range v.Arr {
			arr[i] = valueToAny(e)
		}
		return arr
	case value.KindArr2D:
		rows := make([]any, len(v.Arr2D))
		for i, row := range v.Arr2D {
			cols := make([]any, len(row))
			for j, e := range row {
				cols[j] = valueToAny(e)
			}
			rows[i] = cols
		}
		return rows
	case value.KindMap:
		m := make(map[string]any, len(v.Map))
		for k, e := range v.Map {
			m[k] = valueToAny(e)
		}
		return m
	default:
		return value.ToString(v)
	}
}
