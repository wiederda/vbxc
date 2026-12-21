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

Weitere Informationen: [VBXD – Dienst-Runtime](docs/VBXD.md).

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

VBXW liefert HTML-Seiten aus und führt darin eingebettete VBX-Codeblöcke aus.
Die Einstellungen stehen in einer `config.json`:

```json
{
  "server": { "root": "./www", "address": "127.0.0.1", "port": 8080 },
  "logging": { "level": "info" }
}
```

```bash
vbxw
```

```html
<h1>Hallo <vbx>web.Write(web.Html(web.Query("name", "Welt")))</vbx></h1>
```

Das HTML außerhalb der Blöcke bleibt unverändert; jeder `<vbx>`-Block wird
serverseitig ausgeführt und seine Ausgabe ersetzt den Block. Eine kompilierte
`.vbb` wird nicht benötigt. Mit `vbxw install` kann VBXW als Windows-Dienst,
systemd-Unit oder launchd-Daemon eingerichtet werden.

Für den Betrieb hinter Apache oder nginx steht zusätzlich ein FastCGI-Modus
bereit (`vbxw -mode fastcgi` bzw. `vbxw-fcgi`). Er nutzt denselben Core und
bindet den FastCGI-Endpunkt standardmäßig nur an einen Unix-Socket (Linux/macOS)
oder Loopback-TCP (Windows). Sichere Apache-/nginx-Beispiele sowie die
HTTPS-Vertrauensregel stehen in
[VBXW - FastCGI](docs/VBXW-FastCGI.md).

Weitere Informationen: [VBXW - Webserver](docs/VBXW.md),
[VBXW - FastCGI](docs/VBXW-FastCGI.md),
[Freigegebene Namespaces](docs/VBXW-Namespaces.md) und
[Web-Modul](md/web.md).

Ein vollständiges, lauffähiges Beispiel mit Startseite, Session-Zähler,
Fragment/AJAX und Kontaktformular liegt unter
[`beispiele/vbxw-demo`](beispiele/vbxw-demo/). Start aus dem
Repository-Stamm:

```bash
go run ./cmd/vbxw -config beispiele/vbxw-demo/config.json
```

Danach ist die Demo unter `http://127.0.0.1:9080/` erreichbar.

Für den Containerbetrieb liegen `Dockerfile` und `compose.yaml` bereit. Das
Image setzt `VBXW_CONTAINER=1`; die Konfiguration erfolgt über
`VBXW_*`-Umgebungsvariablen in Compose statt über eine `config.json`.

VBXD wird getrennt davon mit `Dockerfile.vbxd` und `compose.vbxd.yaml`
betrieben. Er verwendet weiterhin die vorhandene `vbxd.json`;
`VBXD_CONTAINER`, `VBXD_CONFIG` und `VBXD_HOME` legen Containerstart,
Konfigurations- und Datenpfad fest. Ein Beispiel steht unter `deploy/vbxd/`,
die technische Beschreibung in [VBXD - Dienst](docs/VBXD.md), Abschnitt 5.1.

## Dokumentation

Die technische Dokumentation ist in separate Dokumente aufgeteilt:

- [VBXC – Compiler](docs/VBXC.md)
- [VBXR – Runtime](docs/VBXR.md)
- [VBXD – Windows-Dienst](docs/VBXD.md)
- [VBXW – Webserver](docs/VBXW.md)
- [VBXW – Freigegebene Namespaces und Secure Dim](docs/VBXW-Namespaces.md)
- [Web-Modul](md/web.md)
- [Passwort-Modul](md/password.md)

## Modul-System

VBX verfügt über integrierte und optionale Module. Eine Übersicht der verfügbaren Funktionen bietet:

```bash
vbxc -h
vbxc help <namespace>
```

## Lizenz

Siehe LICENSE im Repository.