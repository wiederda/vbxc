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
  ersetzt.
- **Parameter:**
  - `name`: Eindeutiger Name des Timers.
  - `intervalMs`: Intervall in Millisekunden, muss größer als 0 sein.
  - `oneShot`: Optional. `true` = nur einmal auslösen, danach entfernt.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Stop(name)

- **Konkret:**
  Stoppt den Timer und entfernt ihn. Ein unbekannter Name ist ein Fehler.
- **Parameter:**
  - `name`: Name des Timers.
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
  Wartet einmalig die angegebene Zeit. Blockiert nur die aufrufende Aufgabe.
- **Parameter:**
  - `milliseconds`: Dauer in Millisekunden, nicht negativ.
- **Rückgabe:**
  `NumVal(0)` oder Fehlerwert.

---

## Verhalten im Dienst

- Timer laufen unabhängig voneinander; ein längerer Rückruf blockiert andere
  Timer nicht dauerhaft.
- Alle VBX-Aufrufe werden von VBXD serialisiert, damit der Interpreterzustand
  nie gleichzeitig verändert wird.
- Während `OnPause` werden keine Timer ausgelöst; laufende Rückrufe werden
  nicht unterbrochen.
- Beim Beenden werden keine neuen Auslösungen mehr angenommen.
- Ein Fehler in einem Timer-Rückruf wird protokolliert und beendet den Dienst
  nicht.
