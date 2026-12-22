# VBX

VBX ist eine dynamisch typisierte Skriptsprache mit einer an vb.net angelehnten Syntax. Die Implementierung erfolgt in Go.

VBX ermöglicht die Entwicklung und Ausführung von Skripten sowie die Erstellung kompilierter Programme für Windows und Linux.

## Komponenten

VBX besteht aus vier eigenständigen Programmen:

| Komponente | Beschreibung |
|---|---|
| **VBXC** | Compiler und Entwicklungswerkzeug. Führt VBX-Quellcode aus, prüft Skripte und erzeugt kompilierte VBB-Dateien. |
| **VBXR** | Runtime zur Ausführung kompilierter VBB-Programme. |
| **VBXD** | Runtime zur Ausführung von VBB-Programmen als Windows-Dienst. |
| **VBXW** | Eigenständiger Webserver für HTML-Seiten mit eingebettetem VBX-Code (Modul `web`). |

Die Komponenten haben klar getrennte Aufgaben. Insbesondere werden normale VBB-Programme und Dienst-VBB-Programme von den jeweils dafür vorgesehenen Runtimes ausgeführt. VBXW ist von VBXD unabhängig und verwendet dessen API-Modul `api` nicht.

Der gemeinsame Go-Kern (Parser, Compiler, Bytecode, Laufzeit, Standardbibliothek, JIT und Signierung) liegt im eigenen Modul `vbx-core` und wird von VBXC, VBXR, VBXD und VBXW über `vbx-core/...`-Imports genutzt. Im Repository `vbxc` ist er über `replace vbx-core => ../vbx-core` eingebunden. VBXD und VBXW liegen in den eigenen Repositories `vbxd` und `vbxw` und binden `vbx-core` genauso ein.

## Features

- An vb.net angelehnte Syntax
- Dynamische Typisierung
- Funktionen und Subs
- Arrays und Maps
- Fehlerbehandlung mit Try/Catch/Finally
- Modulares System mit optionalen Modulen und Plugins
- Einbinden weiterer Quelldateien über Include
- Kompilierung in zielsystemspezifische VBB-Dateien
- Vorab erzeugter x86-64-Maschinencode mit VM-Rückfall
- Ausführung als eigenständiges Programm oder Windows-Dienst

## Plattformen

| Plattform | Architektur |
|---|---|
| Windows | x86-64 |
| Linux | x86-64 |

## Schnellstart

Ein VBX-Skript direkt ausführen:

```bash
vbxc script.vb
```

Direkt ausgeführt werden nur VBXR-kompatible Programme. Ein Programm mit
`OnStart`/`OnStop` oder `#use api` gehört zu VBXD und wird von VBXC abgelehnt.

Ein kompiliertes Programm erzeugen:

```bash
vbxc build windows script.vb
```

Das erzeugte Programm starten:

```bash
vbxr script.vbb
```

Die Ausführung als Windows-Dienst erfolgt über VBXD. Ein Programm mit den
Lebenszyklusprozeduren `OnStart` und `OnStop` wird beim Bauen automatisch als
Dienstprogramm erkannt:

```bash
vbxc build windows MeinDienst.vb
```

`-service` erzwingt den Dienstmodus, `-interactive` ein interaktives Programm.
VBXR stellt das Dienst-Modul `api` nicht bereit; interaktive Programme nutzen
für HTTP-Aufrufe die `net.*`-Funktionen.

Weitere Informationen zur Dienst-Runtime stehen im Repository `vbxd` unter `docs/VBXD.md`.

### Eigenständige Programme

Ein Programm lässt sich als einzelne ausführbare Datei bauen – ohne VBXR und
ohne Installation auf dem Zielsystem:

```bash
vbxc build windows script.vb --standalone -o script.exe
vbxc build linux   script.vb --standalone -o script
```

VBXC ermittelt die benötigten Namensräume und bettet das kleinste passende
Runtime-Profil ein (etwa 6 MB für Kernprogramme, 30 MB für alle Namensräume).
Für den Build ist keine Go-Toolchain nötig. Dienstprogramme (`OnStart`/`OnStop`),
`#use api`, `#use timer` und WASM-Plugins sind nicht enthalten; sie gehören zu
VBXD. Details: [VBXC – Standalone-Programme](docs/VBXC.md#44-standalone-programme).

### Webserver

VBXW ist der eigenständige Webserver für HTML-Seiten mit eingebettetem
VBX-Code. Er liegt im eigenen Repository `vbxw` und nutzt den gemeinsamen Kern
`vbx-core`. Konfiguration, Betrieb, FastCGI-Modus, Containerbetrieb
(`Dockerfile`, `compose.yaml`), Beispiele (`beispiele/vbxw-demo`) und
Dokumentation (`docs/VBXW.md`, `docs/VBXW-FastCGI.md`,
`docs/VBXW-Namespaces.md`, `md/web.md`) werden dort gepflegt.

## Dokumentation

Die technische Dokumentation ist in separate Dokumente aufgeteilt:

- [VBXC - Compiler](docs/VBXC.md)
- [VBXR - Runtime](docs/VBXR.md)
- VBXD - Windows-Dienst: Repository `vbxd`, `docs/VBXD.md`
- VBXW - Webserver: Repository `vbxw`, `docs/VBXW.md`
- VBXW - Freigegebene Namespaces und Secure Dim: Repository `vbxw`, `docs/VBXW-Namespaces.md`
- Web-Modul: Repository `vbxw`, `md/web.md`
- [Passwort-Modul](md/password.md)

## Modul-System

VBX verfügt über integrierte und optionale Module. Eine Übersicht der verfügbaren Funktionen bietet:

```bash
vbxc -h
vbxc help <namespace>
```

## Lizenz

Siehe LICENSE im Repository.