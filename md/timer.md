# ⏱️ timer.* – Timer und Ereignisse

Timer-Funktionen für VBX-Programme im Dienstbetrieb. Sie gehören zum
optionalen Modul `timer` und werden von der Runtime **VBXD** bereitgestellt.

```vbx
#use timer
```

Unter VBXR ohne Dienst-Host liefern die Funktionen einen Fehlerwert; das
übrige Programm bleibt unverändert.

Timer gibt es in sechs Zeitplanarten: Intervall-Timer mit `timer.Start`,
einmalige Timer mit `timer.StartOnce`, tägliche Timer mit `timer.StartDaily`,
wöchentliche Timer mit `timer.StartWeekly`, monatliche Timer mit
`timer.StartMonthly` und monatliche Wochentags-Timer mit
`timer.StartMonthlyWeekday`. Alle teilen sich die Timerverwaltung und die
Rückrufkonvention; ein Name bezeichnet innerhalb eines Dienstes genau einen
Timer.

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
  **Beim Bauen** darf ein Timername im Dienstprogramm nur einmal gestartet
  werden; ein zweiter Aufruf einer der `timer.Start*`-Funktionen für denselben
  Namen ist ein Compilerfehler. Zum späteren Ändern des Intervalls dient
  `timer.SetInterval`; `timer.Restart` startet den Timer mit dem gespeicherten
  Zeitplan neu.
- **Parameter:**
  - `name`: Eindeutiger Name des Timers.
  - `intervalMs`: Intervall in Millisekunden, muss größer als 0 sein.
  - `oneShot`: Optional. `true` = nur einmal auslösen, danach automatisch
    stoppen. Die Definition bleibt für ein späteres `timer.Restart` erhalten.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

Ein `timer.Start` mit dem Namen eines vorhandenen kalendergesteuerten Timers
ersetzt dessen Typ und Zeitplan; umgekehrt ersetzt jede andere Startfunktion
einen vorhandenen Timer gleichen Namens.

---

## timer.StartOnce(name, delayMs)

- **Konkret:**
  Startet einen Timer, der genau einmal nach der angegebenen Verzögerung
  ausgelöst wird. Danach ist er deaktiviert, bleibt aber definiert und kann per
  `timer.Restart` erneut gestartet werden. Läuft noch ein Rückruf dieses
  Namens, beginnt der neue erst nach dessen Ende.
  **Beim Bauen** gelten dieselben Regeln wie für `timer.Start`: Der Name muss
  ein Zeichenketten-Literal sein und darf im Dienstprogramm nur einmal
  vorkommen.
- **Parameter:**
  - `name`: Eindeutiger Name des Timers.
  - `delayMs`: Verzögerung in Millisekunden, muss größer als 0 sein.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

`timer.StartOnce(name, delayMs)` entspricht
`timer.Start(name, delayMs, true)`.

---

## timer.StartDaily(name, time)

- **Konkret:**
  Startet einen Timer, der jeden Tag zur angegebenen lokalen Uhrzeit ausgelöst
  wird. Die Auslösung ist unabhängig vom Startzeitpunkt des Dienstes: Ein
  Start vor der Uhrzeit führt am selben Tag zum Lauf, ein Start danach erst am
  Folgetag. Ein bereits vorhandener Timer mit demselben Namen wird nicht
  doppelt angelegt; Uhrzeit und Typ werden aktualisiert und er wird wieder
  aktiviert. Läuft noch ein Rückruf dieses Namens, beginnt der nächste erst
  nach dessen Ende.
  **Beim Bauen** muss der Name ein Zeichenketten-Literal sein; die Uhrzeit
  muss ein Literal im Format `"HH:MM"` sein. Der Name darf im Dienstprogramm
  nicht bereits durch einen anderen `timer.Start*`-Aufruf belegt sein.
- **Parameter:**
  - `name`: Eindeutiger Name des Timers.
  - `time`: Uhrzeit im 24-Stunden-Format, `"06:00"` und `"6:00"` sind
    zulässig; Stunden 0-23, Minuten 0-59. Maßgeblich ist die lokale Systemzeit
    des Servers.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

Bei der Zeitumstellung bleibt die lokale Uhrzeit maßgeblich. Existiert sie
beim Vorstellen der Uhr nicht, wird der Timer einmal zum nächstmöglichen
Zeitpunkt danach ausgelöst. Beim Zurückstellen wird genau einer der beiden
Zeitpunkte verwendet; pro Kalendertag gibt es höchstens einen Lauf.

---

## timer.StartWeekly(name, weekday, time)

- **Konkret:**
  Startet einen Timer, der wöchentlich am angegebenen Wochentag zur lokalen
  Uhrzeit ausgelöst wird. Die Auslösung ist unabhängig vom Startzeitpunkt: Ein
  Start vor dem Termin führt am selben Tag zum Lauf, ein Start danach erst in
  der Folgewoche. Ein vorhandener Timer gleichen Namens wird ersetzt.
  **Beim Bauen** müssen Name und Uhrzeit Zeichenketten-Literale sein; der
  Wochentag muss ein Literal im gültigen Bereich sein.
- **Parameter:**
  - `name`: Eindeutiger Name des Timers.
  - `weekday`: Wochentag als Zahl 1 (Montag) bis 7 (Sonntag) oder als
    Wochentagsname. Deutsche und englische Namen sowie übliche Abkürzungen
    werden ohne Beachtung der Groß-/Kleinschreibung akzeptiert.
  - `time`: Uhrzeit im 24-Stunden-Format, `"08:00"` und `"8:00"` sind zulässig.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

Beispiel:

```vbx
timer.StartWeekly("wochenbericht", "Montag", "08:00")
timer.StartWeekly("pruefung", 5, "18:30")  ' 5 = Freitag
```

Bei der Zeitumstellung und der Entdopplung pro Kalendertag gelten dieselben
Regeln wie für tägliche Timer.

---

## timer.StartMonthly(name, day, time)

- **Konkret:**
  Startet einen Timer, der monatlich am angegebenen Monatstag zur lokalen
  Uhrzeit ausgelöst wird. Die Auslösung ist unabhängig vom Startzeitpunkt: Ein
  Start vor dem Termin führt im selben Monat zum Lauf, ein Start danach erst im
  Folgemonat. Ein vorhandener Timer gleichen Namens wird ersetzt.
  **Beim Bauen** müssen Name und Uhrzeit Zeichenketten-Literale sein; der
  Monatstag muss ein Zahlen-Literal von 1 bis 31 sein.
- **Parameter:**
  - `name`: Eindeutiger Name des Timers.
  - `day`: Monatstag als Zahl von 1 bis 31.
  - `time`: Uhrzeit im 24-Stunden-Format, `"06:00"` und `"6:00"` sind zulässig.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

Existiert der Tag in einem Monat nicht (z. B. der 31. im Februar), entfällt der
Lauf für diesen Monat. Der nächste Lauf findet in einem Monat mit diesem Tag
statt. Zeitumstellung und Entdopplung entsprechen den täglichen Timern.

---

## timer.StartMonthlyWeekday(name, nth, weekday, time)

- **Konkret:**
  Startet einen Timer, der monatlich am n-ten Wochentag zur lokalen Uhrzeit
  ausgelöst wird. Die Auslösung ist unabhängig vom Startzeitpunkt: Ein Start vor
  dem Termin führt im selben Monat zum Lauf, ein Start danach erst im
  Folgemonat. Ein vorhandener Timer gleichen Namens wird ersetzt.
  **Beim Bauen** müssen Name und Uhrzeit Zeichenketten-Literale sein; `nth` und
  `weekday` müssen Literale im gültigen Bereich sein.
- **Parameter:**
  - `name`: Eindeutiger Name des Timers.
  - `nth`: Nummer des Wochentags im Monat als ganze Zahl von 1 bis 5 (n-ter von
    vorn) oder von -1 bis -5 (n-ter von hinten; -1 = der letzte). `0` ist
    ungültig.
  - `weekday`: Wochentag als Zahl 1 (Montag) bis 7 (Sonntag) oder als
    Wochentagsname. Deutsche und englische Namen sowie übliche Abkürzungen
    werden ohne Beachtung der Groß-/Kleinschreibung akzeptiert.
  - `time`: Uhrzeit im 24-Stunden-Format, `"08:00"` und `"8:00"` sind zulässig.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

Beispiel:

```vbx
timer.StartMonthlyWeekday("invoice", 1, "Sunday", "08:00")     ' 1. Sonntag
timer.StartMonthlyWeekday("maintenance", 2, "Saturday", "02:00") ' 2. Samstag
timer.StartMonthlyWeekday("cleanup", -1, "Friday", "22:00")    ' letzter Freitag
```

Existiert der Termin in einem Monat nicht (z. B. der 5. Freitag), entfällt der
Lauf für diesen Monat. Der nächste Lauf findet in einem passenden Monat statt.
Zeitumstellung und Entdopplung entsprechen den täglichen Timern.

---

## timer.Daily(name)

- **Konkret:**
  Liefert die Uhrzeit eines täglichen Timers. Ein unbekannter Name oder ein
  Intervall-Timer ist ein Fehler.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  Zeichenkette im Format `"HH:MM"` oder Fehlerwert.

---

## timer.Stop(name)

- **Konkret:**
  Stoppt den Timer. Definition und Zeitplan (Intervall, einmalig, täglich,
  wöchentlich oder monatlich) bleiben erhalten, damit `timer.Restart` ihn
  später wieder aufnehmen kann. Ein unbekannter Name ist ein Fehler.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.StopAll()

- **Konkret:**
  Stoppt alle Timer. Die einzelnen Definitionen und Zeitpläne bleiben
  erhalten.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Restart(name)

- **Konkret:**
  Startet einen Timer mit seinem zuletzt gespeicherten Zeitplan neu: bei einem
  Intervall-Timer mit dem gespeicherten Intervall, bei einem einmaligen Timer
  mit der gespeicherten Verzögerung, bei kalendergesteuerten Timern mit der
  gespeicherten Uhrzeit und dem gespeicherten Tag. Ein unbekannter Name ist ein
  Fehler. Ein noch laufender Rückruf wird nicht unterbrochen; der nächste
  beginnt erst nach seinem Ende.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Enabled(name)

- **Konkret:**
  Fragt ab, ob der Timer aktiv ist. Ein gestoppter oder deaktivierter Timer
  liefert `false`. Ein einmaliger Timer meldet nach Abschluss seiner
  Auslösung ebenfalls `false`, bleibt aber definiert. Ein unbekannter Name ist
  ein Fehler.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal` oder Fehlerwert.

---

## timer.Interval(name)

- **Konkret:**
  Liefert das aktuelle Intervall des Timers in Millisekunden. Ein
  kalendergesteuerter oder einmaliger Timer hat kein Intervall; die Abfrage ist
  für ihn ein Fehler. Ein unbekannter Name ist ein Fehler.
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
  kalendergesteuerter oder einmaliger Timer hat kein Intervall; die Änderung
  ist für ihn ein Fehler. Ein unbekannter Name ist ein Fehler.
- **Parameter:**
  - `name`: Name des Timers.
  - `intervalMs`: Neues Intervall in Millisekunden, muss größer als 0 sein.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Enable(name)

- **Konkret:**
  Aktiviert einen deaktivierten oder gestoppten Timer wieder. Die
  Auslöseschleife wird neu gestartet: Ein Intervall-Timer wartet das volle
  Intervall ab, ein einmaliger Timer löst erneut einmal aus, und ein
  kalendergesteuerter Timer wird am nächsten Termin ausgelöst. Auslösungen
  während der Deaktivierung werden nicht nachgeholt.
- **Parameter:**
  - `name`: Name des Timers.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

---

## timer.Disable(name)

- **Konkret:**
  Deaktiviert einen Timer, ohne ihn zu entfernen. Definition und Zeitplan
  bleiben erhalten; `timer.Enable` startet die Auslöseschleife neu.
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
  `timer.Start*`-Aufruf ist ein Fehler, ebenso derselbe Name für Timer
  unterschiedlicher Zeitplanarten.
- Jeder in `OnStart` gestartete Timer muss in `OnStop` über `timer.Stop`
  gestoppt werden.
- `OnStop` darf keinen Timer stoppen, der nicht in `OnStart` gestartet wurde.
- `timer.StopAll()` in `OnStop` gilt als vollständige Bereinigung aller in
  `OnStart` gestarteten Timer; einzelne `timer.Stop`-Aufrufe sind dann nicht
  erforderlich.
- Der Timer-Name in `timer.Start`, `timer.StartOnce`, `timer.StartDaily`,
  `timer.StartWeekly`, `timer.StartMonthly`, `timer.StartMonthlyWeekday` und
  `timer.Stop` muss ein Zeichenketten-Literal sein. Dynamische Namen lassen
  sich nicht statisch auf Eindeutigkeit und Start/Stop-Zuordnung prüfen und
  werden abgelehnt.
- Die Uhrzeit in `timer.StartDaily`, `timer.StartWeekly`,
  `timer.StartMonthly` und `timer.StartMonthlyWeekday` muss ein
  Zeichenketten-Literal im Format `"HH:MM"` sein (Stunden 0-23, Minuten 0-59).
  Dynamische Uhrzeiten und ungültige Werte werden beim Bauen abgelehnt.
- Der Wochentag in `timer.StartWeekly` und `timer.StartMonthlyWeekday` muss ein
  Literal im gültigen Bereich sein: Zahl 1-7 oder bekannter Wochentagsname. Der
  Monatstag in `timer.StartMonthly` muss ein Zahlen-Literal von 1 bis 31 sein.
  Die Nummer des Wochentags im Monat in `timer.StartMonthlyWeekday` muss ein
  Zahlen-Literal von 1 bis 5 oder -1 bis -5 sein; `0` und dynamische Werte
  werden abgelehnt.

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
- Kalendergesteuerte Timer (täglich, wöchentlich, monatlich und monatlich am
  n-ten Wochentag) werden unabhängig
  vom Startzeitpunkt des Dienstes zur festgelegten lokalen Uhrzeit ausgelöst.
  Wird der Dienst nach diesem Zeitpunkt gestartet, entfällt der Lauf für den
  aktuellen Tag; bei monatlichen Timern entfällt er für den aktuellen Monat,
  wenn der Tag bereits vergangen ist oder im Monat nicht existiert. Bei der
  Zeitumstellung gilt die lokale Uhrzeit; ein nicht vorhandener Zeitpunkt wird
  auf den nächstmöglichen Zeitpunkt danach verschoben, und pro Kalendertag gibt
  es höchstens einen Lauf.
- Die Zahl gleichzeitig laufender Timer-Rückrufe ist durch
  `timers.max_concurrent` begrenzt (ohne Angabe 4). Ein Rückruf belegt einen
  Platz bis zu seiner Rückkehr, auch während eines blockierenden Builtins. Ist
  das Limit erreicht, wartet der nächste Timer, bis ein Platz frei wird.
- Ein gestoppter Timer behält seine Definition und seinen Zeitplan. Ein
  einmaliger Timer wird nach seiner Auslösung automatisch gestoppt, bleibt
  aber ebenfalls definiert.
- Während `OnPause` werden keine Timer ausgelöst; laufende Rückrufe werden
  nicht unterbrochen.
- Beim Beenden werden keine neuen Auslösungen mehr angenommen. Laufende
  Rückrufe werden bis zum `shutdown_timeout` abgewartet.
- Ein Fehler in einem Timer-Rückruf wird protokolliert und beendet den Dienst
  nicht.
