# VBX

VBX ist eine dynamisch typisierte Skriptsprache mit einer an Visual Basic angelehnten Syntax. Die Implementierung erfolgt in Go.

VBX ermöglicht die Entwicklung und Ausführung von Skripten sowie die Erstellung kompilierter Programme für Windows und Linux.

## Komponenten

VBX besteht aus drei eigenständigen Programmen:

| Komponente | Beschreibung |
|---|---|
| **VBXC** | Compiler und Entwicklungswerkzeug. Führt VBX-Quellcode aus, prüft Skripte und erzeugt kompilierte VBB-Dateien. |
| **VBXR** | Runtime zur Ausführung kompilierter VBB-Programme. |
| **VBXD** | Runtime zur Ausführung von VBB-Programmen als Windows-Dienst. |

Die Komponenten haben klar getrennte Aufgaben. Insbesondere werden normale VBB-Programme und Dienst-VBB-Programme von den jeweils dafür vorgesehenen Runtimes ausgeführt.

## Features

- An Visual Basic angelehnte Syntax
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

Weitere Informationen: [VBXD – Dienst-Runtime](docs/VBXD.md).

## Dokumentation

Die technische Dokumentation ist in separate Dokumente aufgeteilt:

- [VBXC – Compiler](docs/VBXC.md)
- [VBXR – Runtime](docs/VBXR.md)
- [VBXD – Windows-Dienst](docs/VBXD.md)

## Modul-System

VBX verfügt über integrierte und optionale Module. Eine Übersicht der verfügbaren Funktionen bietet:

```bash
vbxc -h
vbxc help <namespace>
```

## Lizenz

Siehe LICENSE im Repository.