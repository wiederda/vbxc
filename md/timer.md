# ⏱️ timer.* – Timer und Ereignisse

Timer-Funktionen für VBX-Programme im Dienstbetrieb. Sie gehören zum
optionalen Modul `timer` und werden von der Runtime **VBXD** bereitgestellt.

```vbx
#use timer
```

Unter VBXR ohne Dienst-Host liefern die Funktionen einen Fehlerwert; das
übrige Programm bleibt unverändert.

---

## Namenskonvention für Rückrufe

Ein Timer mit dem Namen `pruefen` ruft nach jedem Ablauf bevorzugt die
Prozedur `OnTimer_pruefen` auf. Ist sie nicht vorhanden, wird `OnTimer` mit
dem Timernamen als Argument aufgerufen.

```vbx
Sub OnTimer_pruefen()
    Println "Prüfung"
End Sub

Sub OnTimer(name)
    Println "Timer: " & name
End Sub
```

Fehlt beides, protokolliert VBXD eine Warnung und lässt den Timer weiterlaufen.

---

## timer.Start(name, intervalMs, [oneShot])

- **Konkret:**
  Startet einen Timer. Ein bereits vorhandener Timer mit demselben Namen wird
  nicht doppelt angelegt; sein Intervall wird aktualisiert und er wird wieder
  aktiviert. Läuft noch ein Rückruf dieses Namens, wird er nicht unterbrochen;
  der neue Rückruf beginnt erst nach dessen Ende. Ein Timer läuft damit im
  selben Dienst nie zweimal gleichzeitig unter demselben Namen.
  **Beim Bauen** darf `timer.Start` für denselben Namen nur einmal im
  Dienstprogramm vorkommen; ein zweiter Aufruf ist ein Compilerfehler. Zum
  späteren Ändern des Intervalls dienen `timer.SetInterval` und
  `timer.Restart`.
- **Parameter:**
  - `name`: Eindeutiger Name des Timers.
  - `intervalMs`: Intervall in Millisekunden, muss größer als 0 sein.
  - `oneShot`: Optional. `true` = nur einmal auslösen, danach automatisch
    stoppen. Die Definition bleibt für ein späteres `timer.Restart` erhalten.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Stop(name)

- **Konkret:**
  Stoppt den Timer. Definition und Intervall bleiben erhalten, damit
  `timer.Restart` ihn später wieder aufnehmen kann. Ein unbekannter Name ist
  ein Fehler.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.StopAll()

- **Konkret:**
  Stoppt alle Timer. Die einzelnen Definitionen und Intervalle bleiben
  erhalten.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Restart(name)

- **Konkret:**
  Startet einen Timer mit seinem zuletzt gespeicherten Intervall neu. Ein
  unbekannter Name ist ein Fehler. Ein noch laufender Rückruf wird nicht
  unterbrochen; der nächste beginnt erst nach seinem Ende.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Enabled(name)

- **Konkret:**
  Fragt ab, ob der Timer aktiv ist. Ein gestoppter oder bereits ausgelöster
  einmaliger Timer liefert `false`. Ein unbekannter Name ist ein Fehler.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal` oder Fehlerwert.

---

## timer.Interval(name)

- **Konkret:**
  Liefert das aktuelle Intervall des Timers in Millisekunden. Ein unbekannter
  Name ist ein Fehler.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `NumVal` (Millisekunden) oder Fehlerwert.

---

## timer.SetInterval(name, intervalMs)

- **Konkret:**
  Ändert das Intervall eines Timers. Ein laufender Timer beginnt die
  Zeitmessung neu und wartet das neue vollständige Intervall ab. Ein
  gestoppter Timer übernimmt nur den neuen Wert und bleibt gestoppt. Ein
  unbekannter Name ist ein Fehler.
- **Parameter:**
  - `name`: Name des Timers.
  - `intervalMs`: Neues Intervall in Millisekunden, muss größer als 0 sein.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Enable(name)

- **Konkret:**
  Aktiviert einen deaktivierten Timer wieder. Der Timer läuft weiter, seine
  Auslösungen wurden während der Deaktivierung übersprungen.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Disable(name)

- **Konkret:**
  Deaktiviert einen Timer, ohne ihn zu entfernen.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Exists(name)

- **Konkret:**
  Prüft, ob ein Timer registriert ist.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal`.

---

## timer.Delay(milliseconds)

- **Konkret:**
  Wartet einmalig die angegebene Zeit. Blockiert nur den aufrufenden Timer;
  andere Timer desselben Dienstes laufen währenddessen weiter.
- **Parameter:**
  - `milliseconds`: Dauer in Millisekunden, nicht negativ.
- **Rückgabe:**
  `NumVal(0)` oder Fehlerwert.

---

## Prüfung beim Kompilieren

`vbxc build` prüft Timer-Definitionen im Service-Modus bereits vor dem
Erzeugen der `.vbb`-Datei. Ein Verstoß beendet den Build mit Fehlercode und
nennt Quelldatei sowie Zeile; es wird keine VBB-Datei angelegt.

Geprüft werden:

- Timer-Namen müssen innerhalb eines Dienstes eindeutig sein. Der Vergleich
  ignoriert Groß- und Kleinschreibung. Auch ein zweiter identischer
  `timer.Start`-Aufruf ist ein Fehler.
- Jeder in `OnStart` gestartete Timer muss in `OnStop` über `timer.Stop`
  gestoppt werden.
- `OnStop` darf keinen Timer stoppen, der nicht in `OnStart` gestartet wurde.
- `timer.StopAll()` in `OnStop` gilt als vollständige Bereinigung aller in
  `OnStart` gestarteten Timer; einzelne `timer.Stop`-Aufrufe sind dann nicht
  erforderlich.
- Der Timer-Name in `timer.Start` und `timer.Stop` muss ein
  Zeichenketten-Literal sein. Dynamische Namen lassen sich nicht statisch auf
  Eindeutigkeit und Start/Stop-Zuordnung prüfen und werden abgelehnt.

Die Laufzeit vergleicht Timer-Namen ebenfalls ohne Beachtung der
Groß-/Kleinschreibung.

## Verhalten im Dienst

- Jeder VBXD-Dienst besitzt seine eigene Timerverwaltung. Timer mit gleichen
  Namen in unterschiedlichen Diensten sind völlig unabhängig voneinander und
  können sich nicht gegenseitig verzögern.
- Auch innerhalb eines Dienstes blockieren sich die Timer nicht gegenseitig.
  Jeder Rückruf läuft auf einer eigenen Caller-VM; der gemeinsame
  Interpreterzustand wird durch einen Mutex geschützt, der an blockierenden
  Builtins (Datei, Netzwerk, Datenbank, `timer.Delay`) und periodisch
  freigegeben wird. Rückrufe desselben Timers laufen nie gleichzeitig.
- Ein Timername ist innerhalb eines Dienstes eindeutig. Auch ein erneuter
  Start oder `timer.Restart` erzeugt keinen zweiten parallelen Rückruf: Ein
  noch laufender Rückruf wird nicht unterbrochen, der nächste beginnt erst
  nach seinem Ende.
- Ein gestoppter Timer behält seine Definition und sein Intervall. Ein
  einmaliger Timer wird nach seiner Auslösung automatisch gestoppt, bleibt
  aber ebenfalls definiert.
- Während `OnPause` werden keine Timer ausgelöst; laufende Rückrufe werden
  nicht unterbrochen.
- Beim Beenden werden keine neuen Auslösungen mehr angenommen. Laufende
  Rückrufe werden bis zum `shutdown_timeout` abgewartet.
- Ein Fehler in einem Timer-Rückruf wird protokolliert und beendet den Dienst
  nicht.
