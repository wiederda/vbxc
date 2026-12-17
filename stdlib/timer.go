//go:build !vbx_trim || vbxns_timer

// Timer- und Ereignisfunktionen für Dienstprogramme.
//
// Die Funktionen gehören zum optionalen Modul "timer" (#use timer) und werden
// von der Runtime VBXD bereitgestellt. Unter VBXR ohne Dienst-Host liefern sie
// einen Fehlerwert; bestehende Programme bleiben unverändert.
package stdlib

import (
	"math"
	"time"

	"vbxc/host"
	valpkg "vbxc/value"
)

func timerHost() (host.Host, valpkg.Value) {
	h := host.Get()
	if h == nil {
		return nil, valpkg.ErrorVal("timer: Funktion nur in der Dienst-Runtime VBXD verfügbar")
	}
	return h, valpkg.Value{}
}

func initTimerFunctions() {
	ns := "timer"

	Register(ns+".Start", "timer", "name, intervalMs, [oneShot]", "Startet einen Timer. Nach jedem Ablauf wird OnTimer_<name> aufgerufen (sonst OnTimer(name)). Mit oneShot = true nur einmal.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 2 {
			return valpkg.ErrorVal("timer.Start: Name und Intervall (ms) benötigt")
		}
		name := valpkg.ToString(args[0])
		if name == "" {
			return valpkg.ErrorVal("timer.Start: Name darf nicht leer sein")
		}
		ms := valpkg.ToFloatSafe(args, 1)
		if math.IsNaN(ms) || math.IsInf(ms, 0) || ms <= 0 {
			return valpkg.ErrorVal("timer.Start: Intervall muss eine positive Zahl in Millisekunden sein")
		}
		oneShot := len(args) >= 3 && valpkg.ToBool(args[2])
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		if err := h.TimerStart(name, time.Duration(ms)*time.Millisecond, oneShot); err != nil {
			return valpkg.ErrorVal("timer.Start: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".StartDaily", "timer", "name, time", "Startet einen Timer, der täglich zur lokalen Uhrzeit (\"HH:MM\") ausgelöst wird. Nach jedem Ablauf wird OnTimer_<name> aufgerufen (sonst OnTimer(name)).", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 2 {
			return valpkg.ErrorVal("timer.StartDaily: Name und Uhrzeit (\"HH:MM\") benötigt")
		}
		name := valpkg.ToString(args[0])
		if name == "" {
			return valpkg.ErrorVal("timer.StartDaily: Name darf nicht leer sein")
		}
		hour, minute, err := host.ParseDailyTime(valpkg.ToString(args[1]))
		if err != nil {
			return valpkg.ErrorVal("timer.StartDaily: " + err.Error())
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		if err := h.TimerStartDaily(name, hour, minute); err != nil {
			return valpkg.ErrorVal("timer.StartDaily: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".Daily", "timer", "name", "Liefert die Uhrzeit eines täglichen Timers als \"HH:MM\".", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("timer.Daily: Name benötigt")
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		hour, minute, err := h.TimerDaily(valpkg.ToString(args[0]))
		if err != nil {
			return valpkg.ErrorVal("timer.Daily: " + err.Error())
		}
		return valpkg.StrVal(host.FormatDailyTime(hour, minute))
	})

	Register(ns+".Stop", "timer", "name", "Stoppt einen Timer. Definition und Zeitplan bleiben für Restart erhalten.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("timer.Stop: Name benötigt")
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		if err := h.TimerStop(valpkg.ToString(args[0])); err != nil {
			return valpkg.ErrorVal("timer.Stop: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".StopAll", "timer", "", "Stoppt alle Timer. Ihre Definitionen bleiben erhalten.", func(args []valpkg.Value) valpkg.Value {
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		if err := h.TimerStopAll(); err != nil {
			return valpkg.ErrorVal("timer.StopAll: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".Restart", "timer", "name", "Startet einen Timer mit seinem zuletzt gespeicherten Zeitplan neu (Intervall oder tägliche Uhrzeit).", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("timer.Restart: Name benötigt")
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		if err := h.TimerRestart(valpkg.ToString(args[0])); err != nil {
			return valpkg.ErrorVal("timer.Restart: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".Enabled", "timer", "name", "Liefert True, wenn der Timer aktiv ist.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("timer.Enabled: Name benötigt")
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		enabled, err := h.TimerEnabled(valpkg.ToString(args[0]))
		if err != nil {
			return valpkg.ErrorVal("timer.Enabled: " + err.Error())
		}
		return valpkg.BoolVal(enabled)
	})

	Register(ns+".Interval", "timer", "name", "Liefert das aktuelle Intervall in Millisekunden.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("timer.Interval: Name benötigt")
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		interval, err := h.TimerInterval(valpkg.ToString(args[0]))
		if err != nil {
			return valpkg.ErrorVal("timer.Interval: " + err.Error())
		}
		return valpkg.NumVal(float64(interval) / float64(time.Millisecond))
	})

	Register(ns+".SetInterval", "timer", "name, intervalMs", "Ändert das Intervall eines Timers; ein laufender Timer beginnt die Zeitmessung neu.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 2 {
			return valpkg.ErrorVal("timer.SetInterval: Name und Intervall (ms) benötigt")
		}
		name := valpkg.ToString(args[0])
		ms := valpkg.ToFloatSafe(args, 1)
		if math.IsNaN(ms) || math.IsInf(ms, 0) || ms <= 0 {
			return valpkg.ErrorVal("timer.SetInterval: Intervall muss eine positive Zahl in Millisekunden sein")
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		if err := h.TimerSetInterval(name, time.Duration(ms)*time.Millisecond); err != nil {
			return valpkg.ErrorVal("timer.SetInterval: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".Enable", "timer", "name", "Aktiviert einen deaktivierten Timer wieder.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("timer.Enable: Name benötigt")
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		if err := h.TimerSetEnabled(valpkg.ToString(args[0]), true); err != nil {
			return valpkg.ErrorVal("timer.Enable: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".Disable", "timer", "name", "Deaktiviert einen Timer, ohne ihn zu entfernen.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("timer.Disable: Name benötigt")
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		if err := h.TimerSetEnabled(valpkg.ToString(args[0]), false); err != nil {
			return valpkg.ErrorVal("timer.Disable: " + err.Error())
		}
		return valpkg.BoolVal(true)
	})

	Register(ns+".Exists", "timer", "name", "Prüft, ob ein Timer existiert.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.BoolVal(false)
		}
		h, errVal := timerHost()
		if h == nil {
			return errVal
		}
		return valpkg.BoolVal(h.TimerExists(valpkg.ToString(args[0])))
	})

	Register(ns+".Delay", "timer", "milliseconds", "Wartet einmalig die angegebene Zeit in Millisekunden.", func(args []valpkg.Value) valpkg.Value {
		if len(args) < 1 {
			return valpkg.ErrorVal("timer.Delay: Dauer (ms) benötigt")
		}
		ms := valpkg.ToFloatSafe(args, 0)
		if math.IsNaN(ms) || math.IsInf(ms, 0) || ms < 0 {
			return valpkg.ErrorVal("timer.Delay: Dauer muss eine nicht-negative Zahl in Millisekunden sein")
		}
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return valpkg.NumVal(0)
	})
}

func init() { initTimerFunctions() }
