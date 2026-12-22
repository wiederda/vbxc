# VBXR – Runtime

VBXR ist die Runtime zur Ausführung kompilierter VBX-Programme. Sie lädt `.vbb`-Dateien, prüft deren Format und führt den enthaltenen Programmcode aus.

VBXR ist ein eigenständiges Programm und wird gemeinsam für mehrere VBX-Anwendungen verwendet. Eine separate Runtime-EXE für jedes einzelne Skript ist nicht vorgesehen.

Die Runtime enthält die virtuelle Maschine und die benötigten Laufzeitfunktionen, aber keinen Parser und keinen Compiler.

## 1. Aufgaben von VBXR

VBXR übernimmt folgende Aufgaben:

- Laden und Prüfen von `.vbb`-Dateien
- Ausführung des enthaltenen Programmcodes
- Ausführung von vorab erzeugtem x86-64-Maschinencode
- Ausführung nicht unterstützter Bereiche über die virtuelle Maschine
- Bereitstellung der Laufzeitumgebung und Standardbibliothek
- Laden benötigter WASM-Plugins
- Ausgabe von Laufzeit- und Versionsinformationen

VBXR verarbeitet keine `.vb`-Quelldateien. Die Erstellung von `.vbb`-Dateien erfolgt ausschließlich über VBXC.

## 2. Aufruf

### 2.1 Befehle

```bash
vbxr <programm.vbb>

vbxr --jit-stats <programm.vbb>

vbxr -h
vbxr -v
```

| Aufruf | Beschreibung |
|---|---|
| `vbxr <programm.vbb>` | Lädt und führt ein kompiliertes Programm aus |
| `vbxr --jit-stats <programm.vbb>` | Zeigt die in der Datei eingebettete Maschinencode-Statistik auf stderr |
| `vbxr -h` | Zeigt die Hilfe |
| `vbxr -v` | Zeigt die Versionsinformationen |

### 2.2 Unterstützte Dateien

VBXR akzeptiert ausschließlich `.vbb`-Dateien, die mit vorab erzeugtem Maschinencode erstellt wurden.

Folgende Dateien werden nicht akzeptiert:

- `.vb`-Quelldateien
- `.vbb`-Dateien, die ausschließlich Bytecode enthalten
- Beschädigte oder nicht unterstützte `.vbb`-Dateien

Beispiel:

```bash
vbxr server.vbb
```

## 3. VBB-Dateien laden

Eine `.vbb`-Datei ist kein eigenständig ausführbares Programm. Sie benötigt eine passende Runtime.

VBXC erzeugt die Datei beim Kompilieren. VBXR lädt sie und übernimmt anschließend die Ausführung.

### 3.1 Inhalt einer VBB-Datei

Eine `.vbb`-Datei enthält:

- Den kompilierten Programmcode
- Vorab erzeugten Maschinencode für unterstützte Bereiche
- Die Formatkennung und Formatversion
- Die aufgelösten Include-Inhalte
- Die verwendeten `#use`-Angaben

Die Inhalte werden gzip-komprimiert gespeichert. Diese Komprimierung ist keine Verschlüsselung.

Die Datei ist an das beim Build gewählte Betriebssystem und die Architektur `amd64` gebunden.

### 3.2 Prüfung beim Laden

Bevor ein Programm ausgeführt wird, prüft VBXR die `.vbb`-Datei.

Dabei werden unter anderem folgende Punkte kontrolliert:

- Die Formatkennung muss gültig sein.
- Die Formatversion muss unterstützt werden.
- Beschädigte Dateien werden erkannt.
- Instruktionen und Operanden müssen gültig sein.
- Sprungziele müssen innerhalb des gültigen Programmbereichs liegen.

Erst nach erfolgreicher Prüfung wird der Programmcode zur Ausführung freigegeben.

## 4. Programmausführung

VBXR verwendet eine virtuelle Maschine (VM) und kann zusätzlich vorab erzeugten Maschinencode ausführen.

Die Auswahl erfolgt automatisch anhand der in der `.vbb`-Datei enthaltenen Codebereiche.

### 4.1 Virtuelle Maschine

Die VM führt den kompilierten VBX-Bytecode aus.

Sie ist zugleich der Rückfallpfad für Bereiche, die nicht durch den vorab erzeugten Maschinencode unterstützt werden.

Dadurch können auch Programme ausgeführt werden, deren Code nur teilweise in Maschinencode übersetzt wurde.

### 4.2 Vorab erzeugter Maschinencode

Der Maschinencode wird bereits durch VBXC beim Build erzeugt und in der `.vbb`-Datei gespeichert.

VBXR übernimmt folgende Aufgaben:

1. Laden der `.vbb`-Datei
2. Prüfen der enthaltenen Daten
3. Laden des Maschinencodes in ausführbaren Speicher
4. Ausführen der unterstützten Codebereiche
5. Übergabe nicht unterstützter Bereiche an die VM

Eine zusätzliche Übersetzung beim Programmstart findet nicht statt.

### 4.3 Automatischer Wechsel zur VM

Nicht alle VBX-Operationen werden durch Maschinencode unterstützt.

In solchen Fällen erfolgt automatisch die Rückkehr zur VM.

Der Wechsel betrifft unter anderem:

- Dynamische Werte mit nicht unterstützten Zeigern
- Nicht unterstützte Array- und Map-Operationen
- Allgemeine Funktionsaufrufe
- Nicht übersetzbare Operationen
- Weitere nicht unterstützte Laufzeitwerte

Die VM bleibt damit jederzeit der Ausführungspfad für nicht unterstützte Bereiche.

## 5. Laufzeit- und Maschinencode-Statistik

VBXR kann die in einer `.vbb`-Datei eingebettete Statistik anzeigen.

```bash
vbxr --jit-stats programm.vbb
```

Die Ausgabe erfolgt auf stderr.

Die Statistik dient dazu, den Anteil und die Verarbeitung der vorab erzeugten Maschinencode-Bereiche nachvollziehen zu können.

Die tatsächliche Beschleunigung hängt vom jeweiligen Programm ab. Bereiche, die nicht unterstützt werden, laufen weiterhin über die VM.

### 5.1 Keine Laufzeitsteuerung des Maschinencodes

Die folgenden Optionen beziehungsweise Umgebungsvariablen werden nicht unterstützt:

- `--nojit`
- `VBX_JIT`

Der Maschinencode wird beim Build durch VBXC erzeugt. VBXR führt die in der `.vbb`-Datei enthaltenen Maschinencode-Bereiche aus.

## 6. Module und Plugins

VBXR stellt die Laufzeitumgebung für die in einem Programm verwendeten Namespaces und Module bereit.

### 6.1 Permanente Namespaces

Die permanent verfügbaren Namespaces gehören zur VBX-Standardumgebung und benötigen keine zusätzliche Aktivierung über `#use`.

### 6.2 Optionale Module

Optionale eingebaute Module werden im Quelltext über `#use` aktiviert.

Die verwendeten Modulnamen werden von VBXC in der `.vbb`-Datei gespeichert.

### 6.3 WASM-Plugins

WASM-Plugins müssen auch auf dem Zielsystem vorhanden sein.

Die Runtime sucht Plugins standardmäßig im Verzeichnis `plugins/` neben der ausführbaren Datei.

Das Plugin-Verzeichnis kann über `VBX_PLUGIN_PATH` festgelegt werden.

Für den Plugin-Cache steht die Umgebungsvariable `VBX_PLUGIN_CACHE` zur Verfügung. Sie dient dazu, den erneuten Zugriff auf Plugins zu beschleunigen.

Der Pfad zur FFmpeg-Binary lässt sich über `VBX_FFMPEG` festlegen. Ohne Angabe sucht die Runtime `ffmpeg` beziehungsweise `ffmpeg.exe` über `PATH`.

VBXD wertet dieselben Variablen aus und übernimmt sie bei `vbxd service install` in die Dienstdefinition (siehe Repository `vbxd`, `docs/VBXD.md`, Abschnitt 4.2).

Eine `.vbb`-Datei enthält die benötigten externen WASM-Plugin-Dateien nicht automatisch.

### 6.4 Keine Dienst-API

VBXR führt interaktive Programme aus und stellt das Dienst-Modul `api` nicht
bereit. Eine `.vbb`-Datei, die `#use api` verwendet, wird abgelehnt. Für
HTTP-Aufrufe in interaktiven Programmen stehen die `net.*`-Funktionen zur
Verfügung. Dienstprogramme mit API gehören zu VBXD.

## 7. Plattformen

VBXR ist für folgende Zielplattformen vorgesehen:

| Betriebssystem | Architektur |
|---|---|
| Windows | x86-64 (amd64) |
| Linux | x86-64 (amd64) |

Der in der `.vbb`-Datei enthaltene Maschinencode ist an das beim Build gewählte Betriebssystem gebunden.

Eine für Windows erzeugte Datei kann daher nicht als Linux-Datei verwendet werden und umgekehrt.

## 8. Abgrenzung zu VBXC und VBXD

Die drei Komponenten haben unterschiedliche Aufgaben.

| Komponente | Aufgabe |
|---|---|
| **VBXC** | Verarbeitet `.vb`-Quelldateien und erzeugt `.vbb`-Dateien |
| **VBXR** | Führt normale kompilierte VBX-Programme aus |
| **VBXD** | Führt speziell für den Windows-Dienstbetrieb vorgesehene VBX-Programme aus |

Eine normale, für VBXR erstellte `.vbb`-Datei ist nicht für VBXD vorgesehen.

Umgekehrt kann eine für VBXD erstellte `.vbb`-Datei nicht mit VBXR gestartet werden. Dienstprogramme besitzen eine eigene Dienst-Lebenszykluslogik mit `OnStart` und `OnStop`.

Die Runtime-Auswahl erfolgt damit bereits bei der Erstellung des Programms. `vbxc build` erkennt ein Programm mit `OnStart` und `OnStop` automatisch als Dienstprogramm; `-service` und `-interactive` erzwingen den Modus.

Weitere Informationen:

- [VBXC.md](VBXC.md)
- VBXD: Repository `vbxd`, `docs/VBXD.md`
