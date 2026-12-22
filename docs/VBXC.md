# VBXC – Compiler und Entwicklungswerkzeug

VBXC ist das Compiler- und Entwicklungswerkzeug von VBX. Es verarbeitet ausschließlich `.vb`-Quelldateien, kann Skripte direkt ausführen, erstellt zielsystemspezifische `.vbb`-Dateien und stellt verschiedene Analysewerkzeuge bereit.

VBXC ist keine Runtime für kompilierte Programme. Dafür ist VBXR vorgesehen. Windows-Dienstprogramme werden über VBXD ausgeführt. HTML- und HTM-Dateien mit eingebettetem VBX-Code verarbeitet VBXW unabhängig von VBXC.

## 1. Aufgaben von VBXC

VBXC übernimmt folgende Aufgaben:

- Direkte Ausführung von `.vb`-Quelldateien über den Evaluator (nur VBXR-kompatible Programme)
- Prüfung von Skripten ohne Ausführung
- Kompilierung von `.vb`-Dateien in `.vbb`-Dateien
- Erzeugung von zielsystemspezifischem x86-64-Maschinencode
- Auflösung und Einbettung von Include-Dateien
- Verarbeitung von Direktiven wie `#use` und `#requires`
- Analyse von Bytecode, Syntaxbaum und Tokens
- Bereitstellung von Hilfe zu Namespaces und Modulen

VBXC erzeugt keine eigenständigen ausführbaren `.exe`-Dateien.

## 2. Befehle

### 2.1 Übersicht

```bash
vbxc <quelle.vb>

vbxc build windows|linux <quelle.vb> [-o <ziel.vbb>] [-service|-interactive]
vbxc build windows|linux <quelle.vb> --standalone [-o <programm>]

- Dienstprogramme für VBXD werden automatisch mit ML-DSA-65 signiert; die Signatur liegt als `<datei.vbb>.sig` daneben. Die Signieridentität liegt fest im Signaturverzeichnis (`vbxc keygen`). Interaktive Programme für VBXR bleiben unsigniert. Einen optionalen `-sign`-Parameter gibt es nicht mehr.

vbxc keygen

- Erzeugt die ML-DSA-65-Signieridentität (`id_sig`, `id_sig.pub`) im Signaturverzeichnis: `VBX_SIGN_DIR` oder `~/.sign` (Windows: `%USERPROFILE%\.sign`). Das Verzeichnis wird bei Bedarf angelegt.

vbxc dis <quelle.vb | ziel.vbb>
vbxc ast <quelle.vb>
vbxc -dryrun <quelle.vb>
vbxc tokens <quelle.vb>

vbxc -h [namespace]
vbxc help <namespace>

vbxc -modules=<modul> -h
vbxc -const -h
vbxc -shell -h

vbxc -v
```

### 2.2 Befehle im Einzelnen

| Befehl | Beschreibung |
|---|---|
| `vbxc <quelle.vb>` | Führt ein VBX-Skript direkt aus |
| `vbxc build windows <quelle.vb>` | Erstellt eine `.vbb`-Datei für Windows/amd64 |
| `vbxc build linux <quelle.vb>` | Erstellt eine `.vbb`-Datei für Linux/amd64 |
| `--standalone` | Erstellt eine eigenständig ausführbare Datei mit eingebetteter Runtime |
| `-o <ziel.vbb>` | Legt den Namen und Pfad der Ausgabedatei fest |
| `-service` | Erzwingt ein Dienstprogramm (VBXD); verlangt `OnStart` und `OnStop` |
| `-interactive` | Erzwingt ein interaktives Programm (VBXR) |
| `dis` | Gibt den Bytecode lesbar aus (Disassembler) |
| `ast` | Zeigt den Syntaxbaum mit Zeilennummern |
| `-dryrun` | Prüft das Skript, ohne es auszuführen |
| `tokens` | Zeigt die Tokens mit Zeilennummern |
| `-h` | Zeigt die allgemeine Hilfe |
| `-h <namespace>` | Zeigt die Funktionen eines Namespaces |
| `help <namespace>` | Zeigt die Funktionen eines Namespaces |
| `-modules=<modul> -h` | Zeigt die Hilfe zu einem optionalen Modul |
| `-const -h` | Zeigt die verfügbaren Konstanten |
| `-shell -h` | Zeigt die Hilfe zur Shell |
| `-v` | Zeigt die Versionsinformationen |

`vbxc <quelle.vb>` führt das Skript direkt aus. Direkt ausgeführt werden nur Programme, die mit VBXR kompatibel sind. Enthält ein Skript `OnStart`/`OnStop` oder bindet es das VBXD-Modul `api` ein, lehnt VBXC die direkte Ausführung ab und verweist auf VBXD. Dienst- und API-Programme werden zum Testen mit VBXD gestartet.

Bei `build` sind ausschließlich `windows` und `linux` als Zielbetriebssystem vorgesehen. Ohne Angabe von `-o` erhält die Ausgabedatei den Namen der Quelldatei mit der Endung `.vbb`.

## 3. Ausführungsmodi

VBXC verarbeitet ausschließlich `.vb`-Quelldateien. Andere Endungen werden mit
einem Fehler abgelehnt; eine Ausnahme ist die gezielte Bytecode-Inspektion von
`.vbb`-Dateien mit `dis`. VBXC unterscheidet anhand der Dateiendung zwischen
Quelltext und kompilierten Dateien.

### 3.1 VB-Quelldateien

Eine `.vb`-Datei wird durch Lexer und Parser verarbeitet und anschließend direkt über den Evaluator ausgeführt.

Dabei gilt:

- Es wird keine `.vbb`-Datei erzeugt.
- Die Ausführung erfolgt unmittelbar im VBXC-Prozess.
- Die Ausführung erfolgt ohne vorherige Bytecode-Erzeugung.
- Es laufen nur VBXR-kompatible Programme. `OnStart`/`OnStop` kennzeichnen ein Dienstprogramm; das Modul `api` gehört zu VBXD. Beides wird abgelehnt (siehe Abschnitt 3.3).

Beispiel:

```bash
vbxc script.vb
```

### 3.2 VBB-Dateien

Eine `.vbb`-Datei wird von VBXC nicht ausgeführt.

VBXC kann `.vbb`-Dateien inspizieren und deren Bytecode anzeigen. Für die Ausführung ist die Runtime VBXR vorgesehen.

VBXR akzeptiert ausschließlich `.vbb`-Dateien mit vorab erzeugtem Maschinencode.

### 3.3 Direkte Ausführung und Programmtyp

`vbxc` führt nur Programme aus, die vollständig mit VBXR kompatibel sind. Vor
der Ausführung prüft VBXC den Quelltext:

- `OnStart` oder `OnStop` kennzeichnen ein Dienstprogramm. Es wird nicht direkt
  ausgeführt, sondern mit VBXD getestet und gestartet.
- Das Modul `api` gehört zur VBXD-API und wird ebenfalls abgelehnt.
- Includes werden mitgeprüft; die genannten Prozeduren und Module können auch
  aus einer eingebundenen Datei stammen.

Syntaxfehler meldet die Ausführung wie bisher. Die Prüfung ersetzt weder
`-dryrun` noch `build`; sie verhindert nur, dass Dienst- oder API-Programme
versehentlich über die falsche Runtime laufen.

## 4. Kompilierung und VBB-Dateien

### 4.1 Erstellen einer VBB-Datei

Die Kompilierung erfolgt mit `build`:

```bash
vbxc build windows server.vb
vbxc build linux server.vb
```

Mit `-o` kann ein eigener Ausgabepfad angegeben werden:

```bash
vbxc build windows server.vb -o output/server.vbb
```

Das Ergebnis ist eine `.vbb`-Datei. Sie enthält den kompilierten Programmcode und die für das gewählte Zielsystem erzeugten Maschinencode-Daten.

Den Laufzeitmodus erkennt `build` automatisch: Ein Programm, das `OnStart` und
`OnStop` definiert, wird als Dienstprogramm für VBXD gebaut, alle anderen als
interaktives Programm für VBXR. `-service` und `-interactive` erzwingen den
Modus ausdrücklich. Da VBXD beide Lebenszyklusprozeduren verlangt, wird ein
Programm mit nur einer der beiden Prozeduren mit einer Fehlermeldung
abgelehnt.

Ein interaktives Programm darf das Dienst-Modul `api` nicht einbinden; `build`
lehnt `#use api` für den interaktiven Modus ab. Dienstprogramme mit `#use api`
bleiben zulässig. Für HTTP-Aufrufe in interaktiven Programmen stehen die
`net.*`-Funktionen zur Verfügung.

#### 4.1.1 Timer-Prüfungen für Dienstprogramme

Im Service-Modus prüft `build` die Timer-Definitionen, bevor die Zieldatei
angelegt wird. Bei einem Verstoß endet der Build mit Fehlercode und einer
Meldung mit Quelldatei und Zeile; es entsteht keine VBB-Datei.

- Timer-Namen sind innerhalb eines Dienstes eindeutig; Groß- und
  Kleinschreibung wird nicht unterschieden. Ein doppelter `timer.Start*`-Aufruf
  ist ein Fehler, ebenso derselbe Name für Timer unterschiedlicher
  Zeitplanarten.
- Jeder in `OnStart` gestartete Timer muss in `OnStop` gestoppt werden.
- `OnStop` darf keinen Timer stoppen, der nicht in `OnStart` gestartet wurde.
- `timer.StopAll()` in `OnStop` gilt als vollständige Bereinigung.
- Timer-Namen in `timer.Start`, `timer.StartOnce`, `timer.StartDaily`,
  `timer.StartWeekly`, `timer.StartMonthly`, `timer.StartMonthlyWeekday` und
  `timer.Stop` müssen
  Zeichenketten-Literale sein; dynamische Namen werden abgelehnt.
- Die Uhrzeit in `timer.StartDaily`, `timer.StartWeekly`,
  `timer.StartMonthly` und `timer.StartMonthlyWeekday` muss ein Literal im
  Format `"HH:MM"` sein; ungültige
  Werte werden beim Bauen gemeldet.
- Der Wochentag in `timer.StartWeekly` und `timer.StartMonthlyWeekday` muss ein
  Literal im gültigen Bereich
  sein (Zahl 1-7 oder bekannter Wochentagsname). Der Monatstag in
  `timer.StartMonthly` muss ein Zahlen-Literal von 1 bis 31 sein. Die Nummer
  des Wochentags im Monat in `timer.StartMonthlyWeekday` muss ein
  Zahlen-Literal von 1 bis 5 oder -1 bis -5 sein.

### 4.2 Eigenschaften

Eine `.vbb`-Datei besitzt folgende Eigenschaften:

- Sie enthält den kompilierten Chunk und Maschinencode-Daten für unterstützte Bereiche.
- Nicht übersetzte Instruktionen bleiben als VM-Code erhalten.
- Die Inhalte werden gzip-komprimiert gespeichert.
- Die Datei enthält eine Formatkennung und eine Formatversion.
- Die Komprimierung stellt keine Verschlüsselung dar.
- Die Datei ist an das beim Build gewählte Betriebssystem und die Architektur `amd64` gebunden.
- Aufgelöste Include-Dateien werden in die `.vbb`-Datei übernommen.
- Die verwendeten `#use`-Angaben werden gespeichert.
- Benötigte WASM-Plugins müssen zusätzlich auf dem Zielsystem vorhanden sein.

Auf dem Zielsystem wird VBXR benötigt, nicht jedoch der Compiler.

Eine `.vbb`-Datei ist keine eigenständige ausführbare Datei.

### 4.3 Ausführungsschutz

VBXC prüft den Quelltext vollständig, bevor er kompiliert wird.

Dabei werden unter anderem Syntaxfehler erkannt und mit Dateiname und Zeile ausgegeben.

Beim Laden einer `.vbb`-Datei werden unter anderem folgende Prüfungen vorgenommen:

- Formatkennung und Formatversion müssen gültig sein.
- Beschädigte oder fremde Dateien werden abgelehnt.
- Instruktionen und Operanden werden geprüft.
- Sprungziele müssen innerhalb des gültigen Programmbereichs liegen.

Erst nach erfolgreicher Prüfung wird der Programmcode an die Runtime übergeben.

### 4.4 Standalone-Programme

Mit `--standalone` erzeugt VBXC eine einzelne ausführbare Datei, die Runtime und
Programm enthält. Auf dem Zielsystem sind weder VBXR noch eine Installation
nötig; für den Build ist keine Go-Toolchain erforderlich.

```bash
vbxc build windows app.vb --standalone -o app.exe
vbxc build linux   app.vb --standalone -o app
```

Ohne `-o` entsteht `app.exe` (Windows) bzw. `app` (Linux) neben der Quelldatei.

**Ablauf**

1. VBXC kompiliert die Quelldatei wie beim normalen Build.
2. Es ermittelt die benötigten Namensräume aus den `#use`-Angaben und aus allen
   `OpCall`-Zielen (Zuordnung über die Builtin-Registry).
3. Es wählt das kleinste eingebettete Runtime-Profil, das alle benötigten
   Namensräume enthält.
4. Es erzeugt den Maschinencode und schreibt ihn zusammen mit einem Manifest in
   das Profil. Das Ergebnis ist eine eigene ausführbare Datei, keine angehängte
   `.vbb` an eine unveränderte Runtime.

**Runtime-Profile**

| Profil | Inhalt | Größe (Windows/amd64, unkomprimiert) |
|---|---|---:|
| `core` | permanente Namensräume plus `string`, `crypt`, `map`, `convert`, `json`, `env`, `template`, `debug` | ca. 6,4 MB |
| `net` | Kern plus `net`, `websocket`, `kuma`, `smtp`, `geo`, `cert`, `acme`, `keystore`, `password` | ca. 11,8 MB |
| `db` | Kern plus `db` (SQLite, MSSQL, PostgreSQL) | ca. 15,2 MB |
| `full` | alle Namensräume außer `api` und `timer` | ca. 30,9 MB |

Die Profile werden bei der Erstellung von VBXC gebaut und als ein
solid-komprimiertes zstd-Archiv mit Manifest eingebettet
(`go run ./cmd/vbxprofiles`). Ein Profil enthält immer alle Namensräume seiner
Gruppe; eine Anwendung mit `json` erhält also das Profil `core` mit weiteren
Textfunktionen. Feiner wäre nur ein Linker-Schritt, der beim Standalone-Build
nicht zur Verfügung steht.

Das Archiv `cmd/vbxc/profiles/runtime.zst` enthält die Profile für Windows und
Linux/amd64 in fester, paarweiser Reihenfolge (`windows/core`, `linux/core`,
`windows/net`, `linux/net`, `windows/db`, `linux/db`, `windows/full`,
`linux/full`). `cmd/vbxc/profiles/manifest.json` nennt für jedes Profil Ziel,
Namen, Offset im unkomprimierten Datenstrom, Größe und SHA-256-Prüfsumme. Der
Standalone-Build liest das kleinste passende Profil sequenziell aus dem Archiv,
verwirft die vorhergehenden Daten und prüft Größe und Prüfsumme, bevor er es
einbettet. Ein beschädigtes Archiv oder Manifest führt zu einer Fehlermeldung
und nicht zu einem stillen Fehlbuild.

Zusammen sind das rund 22,4 MiB komprimierte Daten; die VBXC-Binary wächst
dadurch von etwa 30 MiB auf etwa 52–53 MiB. Das ist kein Debug-Symbol- oder
Abhängigkeitsproblem: `-s -w` entfernt nur Symbole, nicht die eingebetteten
Profildaten. `build/test_build.sh` erzeugt keine Profile, sondern bettet den
vorhandenen Stand aus `cmd/vbxc/profiles` ein; `build/build.sh` ruft vorher
`build/profiles.sh` auf. Ohne Archiv bleibt VBXC bei etwa 30 MiB, kann dann
aber keine Standalone-Programme erzeugen.

Der Namespace `web` gehört ausschließlich zu VBXW und ist in keinem Profil
enthalten. Ein Standalone-Programm mit `#use web` wird deshalb mit dem Hinweis
abgelehnt, dass kein Runtime-Profil alle benötigten Namensräume enthält.

**Grenzen**

- Nur interaktive Programme. `OnStart`/`OnStop`, `#use api`, `#use timer` und
  Dienstprogramme werden mit einer Meldung abgelehnt und gehören zu VBXD.
- WASM-Plugins (`#use <name>` ohne eingebauten Namensraum) werden nicht
  unterstützt; der Build nennt das betroffene Modul.
- Nur `amd64` (Windows und Linux). Der Maschinencode-Ansatz bleibt unverändert:
  die `.vbb`-Daten im Programm enthalten weiterhin den vorab erzeugten
  x86-64-Code, und die Runtime prüft Plattform, CPU-Features und Prüfsumme
  beim Start.
- Ein Programm mit mehreren Namensräumen aus verschiedenen Gruppen verwendet
  `full`. Eine Übersicht zeigt der Build in seiner Abschlusszeile (Profil und
  Namensräume).

## 5. Vorab erzeugter Maschinencode (x86-64)

VBXC erzeugt beim Build für unterstützte Bytecode-Bereiche bereits x86-64-Maschinencode. Dieser wird in der `.vbb`-Datei gespeichert.

VBXR lädt den Maschinencode und führt nicht unterstützte Bereiche weiterhin über die VM aus.

### 5.1 Ablauf

1. VBXC übersetzt unterstützte Bytecode-Bereiche während des Builds.
2. Der erzeugte Maschinencode wird in der `.vbb`-Datei gespeichert.
3. VBXR lädt den Maschinencode in ausführbaren Speicher.
4. Nicht unterstützte Instruktionen werden über die VM ausgeführt.

Die Übersetzung erfolgt nicht erst beim Start des Programms.

### 5.2 Sicherheitsmodell

Der Maschinencode schreibt nur Zeiger auf Speicher, der während der gesamten Programmlaufzeit stabil und über das Programm erreichbar ist.

Dazu gehören String-Konstanten und native `&`-Ergebnisse. Andere Werte werden nur als `Kind`, `Num` und `Bool` beziehungsweise Null (`Kind = 7`) geschrieben.

Dynamische Werte mit Zeigern, beispielsweise Strings aus Variablen oder Funktionen, Arrays, Objekte, Maps, Fehler und Nil, werden durch einen Deopt-Wächter abgesichert.

Erkennt der Code einen solchen Wert, kehrt er vor der Ausführung in die Interpretation zurück. Die weitere Verarbeitung erfolgt dann über die VM.

Auch folgende Fälle führen zur Deoptimierung:

- Vergleiche mit NaN
- Unbekannte Variablen
- Verletzungen von Konstanten
- Nicht übersetzbare Operationen

An Rückwärtssprüngen befinden sich Budget-Safepoints. Da Maschinencode nicht unmittelbar durch Go unterbrochen werden kann, geben diese Safepoints die Kontrolle an die VM zurück.

### 5.3 Unterstützte Bereiche

Übersetzt werden zusammenhängende Bytecode-Bereiche mit:

- Numerischen Operationen
- String-Konstanten
- `&` für String + String
- `math.Abs`
- `math.Sign`
- `math.Sqrt`
- `math.Min`
- `math.Max`
- `math.Mod`
- `math.Floor`
- `math.Ceil`
- `math.Trunc`
- `math.Int`

Die genannten Math-Funktionen werden bei numerischen Argumenten unterstützt.

`For Each`-Schleifen können nativ ausgeführt werden, wenn das iterierbare Objekt ein eindimensionales Array ist und die Schleifenvariablen bereits existieren.

Elemente der Typen Num, Bool und Null werden direkt geschrieben. Strings, zweidimensionale Arrays und Maps führen zur Deoptimierung in die VM.

Allgemeine Funktionsaufrufe, übrige Array- und Map-Operationen sowie nicht unterstützte Laufzeitwerte werden weiterhin über die VM ausgeführt.

Auf Nicht-x86-64-Plattformen (`GOARCH` ungleich `amd64`) wird kein Maschinencode erzeugt.

### 5.4 Statistik

Die in der `.vbb`-Datei eingebettete Statistik kann mit VBXR angezeigt werden:

```bash
vbxr --jit-stats server.vbb
```

Die tatsächliche Beschleunigung hängt vom jeweiligen Programm ab. Nicht unterstützte Bereiche laufen weiterhin über die VM.

## 6. Include

Mit `include` können weitere VBX-Dateien eingebunden werden.

```vbx
include "tools.vb"
include "lib/helpers.vb"
```

VBXC löst Includes während der Kompilierung auf und übernimmt deren Inhalte in den Bytecode.

Dabei gelten folgende Regeln:

- Relative Pfade werden unterstützt.
- Eine Datei wird nur einmal geladen.
- Rekursive Includes werden erkannt.
- Include-Schleifen führen zu einem Fehler.
- Eine erzeugte `.vbb`-Datei benötigt zur Laufzeit keine Include-Dateien mehr.

## 7. Direktiven

Direktiven müssen am Anfang des Skripts stehen.

### 7.1 #use

`#use` aktiviert optionale Module und Plugins.

Beispiel:

```vbx
#use json,net,hash
```

Die angegebenen Namen werden in der `.vbb`-Datei gespeichert.

Permanente Namespaces sind unabhängig von `#use` immer verfügbar.

### 7.2 #requires

`#requires` definiert eine Mindestversion für die Ausführung.

Beispiel:

```vbx
#requires 1.0.23
```

Ist die installierte VBX-Version älter als die angegebene Mindestversion, wird die Ausführung abgebrochen.

## 8. Namespaces, Module und Plugins

VBX organisiert Funktionen in Namespaces. Dabei wird zwischen permanent verfügbaren Namespaces und optionalen Modulen unterschieden.

### 8.1 Permanente Namespaces

Diese Namespaces sind immer verfügbar und benötigen kein `#use`.

| Namespace | Beschreibung |
|---|---|
| `app.*` | Anwendungsfunktionen |
| `array.*` | Array-Funktionen |
| `date.*` | Datums- und Zeitfunktionen |
| `file.*` | Dateifunktionen |
| `folder.*` | Verzeichnisfunktionen |
| `global.*` | Globale Funktionen |
| `math.*` | Mathematische Funktionen |

### 8.2 Optionale Module

Optionale Module müssen mit `#use` aktiviert werden.

| Namespace | Namespace | Namespace |
|---|---|---|
| `ad.*` | `cert.*` | `computer.*` |
| `convert.*` | `db.*` | `debug.*` |
| `env.*` | `export.*` | `geo.*` |
| `git.*` | `hash.*` | `json.*` |
| `makemkv.*` | `map.*` | `net.*` |
| `picture.*` | `proc.*` | `reg.*` |
| `service.*` | `sftp.*` | `smtp.*` |
| `ssh.*` | `string.*` | `template.*` |
| `kuma.*` | `websocket.*` | `password.*` |

Beispiel:

```vbx
#use json,net,hash
```

### 8.3 WASM-Plugins

Zusätzlich zu den eingebauten Modulen unterstützt VBX WASM-Plugins.

Plugins werden anhand ihres Namespace gesucht. Standardmäßig liegt das Plugin-Verzeichnis `plugins/` neben der ausführbaren Datei.

Ein Plugin mit dem Namespace `json` wird beispielsweise unter folgendem Pfad gesucht:

```text
plugins/json.wasm
```

Das Plugin-Verzeichnis kann über die Umgebungsvariable `VBX_PLUGIN_PATH` festgelegt werden.

### 8.4 Plugin-Verzeichnisse und Cache

| Variable | Beschreibung |
|---|---|
| `VBX_PLUGIN_PATH` | Legt das Verzeichnis fest, in dem VBX nach WASM-Plugins sucht. |
| `VBX_PLUGIN_CACHE` | Legt das Verzeichnis für den Plugin-Cache fest. Der Cache ermöglicht einen schnelleren erneuten Zugriff auf Plugins. |

Ohne `VBX_PLUGIN_PATH` werden Plugins im Verzeichnis `plugins/` neben der ausführbaren Datei gesucht.

### 8.5 Bereitstellung auf dem Zielsystem

Die `#use`-Angaben werden in der `.vbb`-Datei gespeichert.

Eingebaute optionale Module werden dadurch für das Skript freigeschaltet. Externe WASM-Plugins müssen zusätzlich auf dem Zielsystem vorhanden sein.

Eine `.vbb`-Datei enthält die Plugin-Dateien nicht automatisch.

### 8.6 Hilfe zu Namespaces und Modulen

Die allgemeine Übersicht kann mit folgendem Befehl angezeigt werden:

```bash
vbxc -h
```

Die Funktionen eines bestimmten Namespaces lassen sich gezielt anzeigen:

```bash
vbxc help json
```

Für optionale Module steht außerdem die Modul-Hilfe zur Verfügung:

```bash
vbxc -modules=json -h
```

## 9. Analyse- und Entwicklungswerkzeuge

VBXC stellt Werkzeuge bereit, mit denen Skripte und deren interne Verarbeitung untersucht werden können.

| Werkzeug | Zweck |
|---|---|
| `-dryrun` | Prüft ein Skript ohne Ausführung |
| `ast` | Gibt den Syntaxbaum aus |
| `tokens` | Gibt die erkannten Tokens aus |
| `dis` | Stellt Bytecode lesbar dar |
| `help` | Zeigt Funktionen und Namespaces |
| `-const -h` | Zeigt die verfügbaren Konstanten |
| `-shell -h` | Zeigt die Shell-Hilfe |
| `-v` | Zeigt die Versionsinformationen |

Beispiele:

```bash
vbxc -dryrun script.vb
vbxc ast script.vb
vbxc tokens script.vb
vbxc dis script.vb
vbxc help json
```

Diese Werkzeuge dienen der Entwicklung, Fehlersuche und Untersuchung von VBX-Programmen.

## 10. Abgrenzung zu VBXR, VBXD und VBXW

VBX besteht aus getrennten Komponenten mit unterschiedlichen Aufgaben.

| Komponente | Aufgabe |
|---|---|
| **VBXC** | Verarbeitet `.vb`-Quelltext, führt ihn direkt aus und erstellt `.vbb`-Dateien |
| **VBXR** | Führt kompilierte `.vbb`-Programme aus |
| **VBXD** | Führt speziell für den Windows-Dienstbetrieb vorgesehene `.vbb`-Programme aus |
| **VBXW** | Verarbeitet HTML-/HTM-Dateien mit eingebetteten `<vbx>`-Blöcken |

Eine mit VBXC erzeugte normale `.vbb`-Datei ist für VBXR vorgesehen.

Dienstprogramme für VBXD verwenden ein eigenes Format beziehungsweise eine eigene Zieldefinition und können nicht mit VBXR gestartet werden.

VBXW benötigt VBXC nicht: Es liest HTML-/HTM-Dateien, führt die eingebetteten VBX-Bereiche in seiner eigenen Runtime aus und liefert fertiges HTML. VBXC kennt weder die HTML-Verarbeitung noch die internen Funktionen des Webservers.

Die jeweiligen Aufgaben und Schnittstellen sind in den separaten Dokumenten beschrieben:

- [VBXR.md](VBXR.md)
- VBXD: Repository `vbxd`, `docs/VBXD.md`
- VBXW: Repository `vbxw`, `docs/VBXW.md`
