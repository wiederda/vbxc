# VBX – Architekturkonzept: Portierung nach Rust

**Projekt:** VBX  
**Komponenten:** VBXR / VBXC / gemeinsame Runtime  
**Status:** Architekturentwurf  
**Stand:** 13.11.2026  
**Ziel:** Schrittweise Ablösung der Go-Implementierungen durch Rust, ohne die VBX-Sprache und das bestehende Ausführungsmodell unnötig zu verändern

---

## 1. Zielsetzung

VBX soll langfristig eine einheitliche native Implementierungsbasis in Rust erhalten.

Die Portierung erfolgt schrittweise und in einer festgelegten Reihenfolge:

1. **VBXR nach Rust**
2. **VBXC nach Rust**
3. **VBX IDE nach Rust auf Basis der neuen Compiler- und Runtime-Schnittstellen**

VBXUI ist bereits als Rust-Komponente vorgesehen und gehört zur zukünftigen Rust-Plattform. Es ist jedoch weder Bestandteil des Go-zu-Rust-Portierungsauftrags von VBXR/VBXC noch soll GUI-Funktionalität in VBXR verlagert werden.

Die bisherigen Go-Versionen bleiben während der Portierung als Referenz, Vergleichsbasis und Rückfallmöglichkeit erhalten. Sie werden erst ersetzt, wenn die jeweilige Rust-Version funktional ausreichend vollständig und getestet ist.

Die Portierung ist kein Anlass, die VBX-Sprache, das VBB-Format oder bestehende Semantik ohne zwingenden Grund neu zu definieren.

## 2. Grundsätzliche Architekturentscheidungen

Folgende Leitlinien bilden die Grundlage:

1. VBXR wird vor VBXC nach Rust portiert.
2. VBXC wird erst nach einer stabilen Rust-Version von VBXR portiert.
3. Die IDE wird erst auf Basis stabiler Rust-Versionen von VBXC und VBXR umgesetzt.
4. Die bisherigen Go-Versionen bleiben während der Migration als Referenz erhalten.
5. VBXR bleibt eine eigenständige, GUI-unabhängige Laufzeitumgebung.
6. VBXR führt kompilierten Bytecode und nativen Maschinencode aus; es benötigt keinen VBX-Quellcode.
7. Das bestehende VBB-Format bleibt während der ersten Portierungsstufe kompatibel.
8. VBXR und Standalone-Anwendungen verwenden dieselbe Runtime-Implementierung.
9. Die Runtime wird so modular aufgebaut, dass einzelne Funktionen und Abhängigkeiten separat eingebunden werden können.
10. Optionale Module müssen nicht als dynamische Go-Plugins erhalten bleiben. Sie können in Rust neu implementiert und bei Bedarf fest in die jeweilige Anwendung eingebunden werden.
11. Die Standalone-Erzeugung bleibt ein zusätzlicher Ausgabemodus und ersetzt den VBB-Build nicht.
12. Korrektheit und Kompatibilität haben Vorrang vor theoretischen Performancegewinnen.

## 3. Zielplattformen

Die erste Portierungs- und Auslieferungsstufe konzentriert sich auf:

| Betriebssystem | Architektur | Relevante Formate |
|---|---|---|
| Windows | x86-64 | PE / EXE |
| Linux | x86-64 | ELF |

Andere Betriebssysteme und CPU-Architekturen sind zunächst nicht Teil des verbindlichen Umfangs. Die interne Architektur soll spätere Erweiterungen jedoch nicht unnötig erschweren.

## 4. Zielarchitektur

```text
                  VBX-Quellcode (.vb)
                           |
                           v
                    VBXC (Rust)
                  [nach Portierung]
                           |
             +-------------+-------------+
             |                           |
             v                           v
        VBB-Ausgabe                 Standalone-Build
             |                           |
             v                           v
        VBXR (Rust)              Native EXE / ELF
             |
             v
     Gemeinsame VBX Runtime
     - Core
     - Standardfunktionen
     - optionale Module
     - Runtime-Abhängigkeiten
```

Die Darstellung beschreibt die langfristige Zielarchitektur. VBXR und VBXC werden nicht gleichzeitig neu entwickelt, sondern nacheinander portiert.

### 4.1 VBXR

VBXR ist die eigenständige Ausführungsumgebung. Es lädt ein kompiliertes VBB-Programm, initialisiert die Runtime und führt den darin enthaltenen ausführbaren Code aus.

VBXR bleibt unabhängig von:

- VBX-Quellcode und Quellcode-Editor
- IDE und Projektverwaltung
- VBXUI und nativen GUI-Controls
- Form Designer und Design-Time-Funktionen

VBXR stellt lediglich die notwendigen Host- und Runtime-Schnittstellen bereit, über die andere Komponenten – beispielsweise VBXUI – mit einer laufenden VBX-Anwendung interagieren können.

### 4.2 VBXC

VBXC bleibt der Compiler. Er analysiert VBX-Quellcode, führt semantische Prüfungen durch und erzeugt die kompilierten Ausgaben.

Nach der Portierung unterstützt VBXC weiterhin mindestens:

- den bisherigen VBB-Build
- die vorhandene native Codegenerierung
- die Ausgabe von Bytecode, soweit für das VBB-Ausführungsmodell vorgesehen
- den zusätzlichen Standalone-Build

Die genaue Compiler-Pipeline wird aus der bestehenden Implementierung abgeleitet. Eine neue IR oder ein vollständiger Neuaufbau der Pipeline wird nur eingeführt, wenn die Bestandsanalyse dafür einen konkreten Bedarf zeigt.

## 5. VBXR-Portierung

### 5.1 Funktionsumfang

Die Rust-Version von VBXR muss die bestehenden Aufgaben der Go-Version abdecken:

- VBB-Dateien laden und validieren
- Programm- und Plattforminformationen prüfen
- Bytecode ausführen
- nativen Maschinencode ausführen
- VM-Zustand und Aufrufstack verwalten
- Variablen und Laufzeitobjekte verwalten
- Runtime-Funktionen bereitstellen
- Funktionen und Prozeduren aufrufen
- Rückgabewerte und Fehler behandeln
- Runtime initialisieren und kontrolliert beenden
- mehrere Programme nacheinander beziehungsweise mit gemeinsam genutzten Runtime-Komponenten ausführen, soweit dies dem bestehenden Verhalten entspricht

Die Rust-Version muss beide vorhandenen Ausführungswege unterstützen. Die Portierung darf nicht versehentlich auf eine reine Bytecode-VM oder eine reine Native-Code-Runtime reduziert werden.

### 5.2 JIT und Maschinencode

Die bestehende x86-64-JIT- und Maschinencode-Ausführung ist ein zentraler Bestandteil und soll nicht ohne Not ersetzt werden.

Vor der Implementierung ist zu untersuchen:

- Aufbau der bestehenden JIT-Programmdaten
- Speicherreservierung und Schutzrechte ausführbarer Speicherbereiche
- Übergang zwischen Bytecode-Ausführung und nativem Code
- Aufrufkonventionen und Registerverwendung
- Funktionsaufrufe zwischen VM und Maschinencode
- Fehler- und Ausnahmebehandlung
- plattformspezifische Unterschiede zwischen Windows und Linux

Es ist offen, ob die bestehende JIT-Logik direkt portiert, teilweise neu strukturiert oder durch eine geeignete Bibliothek unterstützt wird. Diese Entscheidung erfolgt erst nach einem technischen Vergleich. Eine vollständige Übernahme eines fremden Compilers ist nicht Ziel der Portierung.

### 5.3 Speicherverwaltung

Rust ermöglicht eine Speicherverwaltung ohne Garbage Collector. Daraus folgt jedoch nicht automatisch ein geringerer Speicherverbrauch oder eine höhere Geschwindigkeit.

Die Portierung muss eine klare Ownership- und Lebensdauerstrategie für folgende Bereiche definieren:

- VM-Werte und Laufzeitobjekte
- Arrays, Maps und Strings
- Aufrufstack und lokale Variablen
- globale Variablen und Runtime-Zustand
- Funktions- und Modulregistrierung
- JIT-Code und ausführbare Speicherbereiche
- gemeinsam genutzte Daten zwischen Runtime und Host

Zyklische oder dynamisch verknüpfte Objektstrukturen sind ausdrücklich zu berücksichtigen. Die konkrete Speicherstrategie soll anhand der vorhandenen Semantik und Tests festgelegt werden, nicht durch eine mechanische Übersetzung der Go-Datenstrukturen.

## 6. Runtime und optionale Module

### 6.1 Gemeinsame Runtime-Codebasis

VBXR und Standalone-Anwendungen dürfen keine getrennten Implementierungen derselben Runtime-Funktionen erhalten.

Es gilt:

```text
                 VBX Runtime (Rust)
                         |
               +---------+---------+
               |                   |
               v                   v
             VBXR             Standalone
               |                   |
             VBB              EXE / ELF
```

VBXR stellt die Runtime für VBB-Programme bereit. Der Standalone-Build übernimmt aus derselben Runtime-Codebasis nur die benötigten Bestandteile.

### 6.2 Module statt zwingender dynamischer Go-Plugins

Die bisherige Go-Plugin- beziehungsweise Registrierungsarchitektur ist nicht zwingend binärkompatibel zu erhalten.

Die vorhandenen Module sind zunächst zu inventarisieren und nach ihrer tatsächlichen Aufgabe zu klassifizieren:

- Compiler-/Build-Funktion
- Runtime-Funktion
- von Compiler und Runtime gemeinsam benötigte Funktion
- optionales externes Werkzeug
- plattformabhängige Funktion

Ein Modul, das VBXR benötigt, wird für die Rust-Runtime neu implementiert oder durch eine klar abgegrenzte Rust-Abhängigkeit bereitgestellt. Ein Modul, das nur VBXC benötigt, muss nicht automatisch Bestandteil von VBXR werden.

Optionale Module können statisch in VBXR oder eine Standalone-Anwendung eingebunden werden. „Optional“ bedeutet dabei, dass sie bei einem konkreten Build weggelassen werden können – nicht, dass zwingend ein dynamisches Plugin-System erforderlich ist.

### 6.3 Registrierung und Funktionsgranularität

Die bestehende Namespace- und Funktionsstruktur soll nach außen möglichst unverändert bleiben.

Intern soll die Rust-Architektur eine eindeutige Registrierung der verfügbaren Runtime-Funktionen ermöglichen. Die Registrierung kann zur Build-Zeit erfolgen.

Für die Standalone-Ausgabe ist eine möglichst feingranulare Einbindung anzustreben: Wenn ein Programm nur `File.Exists()` verwendet, sollen nicht automatisch alle Dateioperationen eingebunden werden.

Ob diese Granularität auf Ebene einzelner Funktionen, kleiner Funktionsgruppen oder Objektdateien erreicht wird, muss anhand der Codegenerierung und des Linkers geprüft werden.

## 7. Umgang mit bestehenden Go-Plugins

Die vorhandenen Go-Plugins werden nicht automatisch zu einer dauerhaften Fremdsprachenabhängigkeit der Rust-Runtime.

Für jedes bestehende Plugin ist zu entscheiden:

1. Wird es von VBXR zur Laufzeit benötigt?
2. Wird es nur von VBXC während des Builds benötigt?
3. Wird es von beiden benötigt?
4. Ist es optional oder Bestandteil des Kernumfangs?
5. Welche Betriebssystemfunktionen oder externen Bibliotheken benötigt es?

Die bevorzugte Zielrichtung ist eine native Rust-Implementierung für Funktionen, die in VBXR oder der gemeinsamen Rust-Runtime benötigt werden.

Eine dauerhafte Go-FFI- oder Prozessbrücke ist nicht der Standardweg. Sie kann für eine Übergangsphase geprüft werden, falls eine Funktion sonst die Portierung unverhältnismäßig blockieren würde. Eine solche Ausnahme muss klar abgegrenzt sein und darf die Runtime-Architektur nicht dominieren.

Die Module von VBXC und VBXR müssen nicht zwangsläufig dieselbe interne Implementierung verwenden. Entscheidend sind konsistente Funktionsverträge und einheitliches Verhalten gegenüber VBX-Programmen.

## 8. VBB-Kompatibilität und Schnittstellen

### 8.1 VBB-Format

Die erste Rust-Version von VBXR soll die vorhandenen VBB-Dateien der Go-Version ausführen können.

Dafür sind vor der Portierung zu dokumentieren:

- Header und Versionsinformationen
- Codebereiche und deren Kennzeichnung
- Bytecode-Instruktionen und Operandformate
- native Codebereiche und Plattforminformationen
- Konstanten, Symbole und Metadaten
- Runtime- und Modulreferenzen
- Fehlerfälle bei ungültigen oder inkompatiblen Dateien

Das Format wird nicht allein deshalb geändert, weil die Implementierungssprache wechselt.

Falls eine spätere Erweiterung des VBB-Formats erforderlich wird, muss sie versioniert und rückwärtsverträglich geplant werden.

### 8.2 Compiler-Runtime-Vertrag

VBXC und VBXR benötigen einen dokumentierten, sprachunabhängigen Vertrag. Dazu gehören insbesondere:

- VBB-Dateiformat
- Datentypen und Wertrepräsentation
- Aufrufkonventionen
- Funktions- und Modulnamen
- Fehlercodes und Fehlersemantik
- Runtime-Initialisierung
- Plattform- und Architekturkennzeichnung

Dieser Vertrag ist wichtiger als die interne Sprache der Komponenten. Er ermöglicht es, Compiler und Runtime unabhängig voneinander zu entwickeln und zu testen.

## 9. Standalone-Ausführungsmodell

### 9.1 Ziel

VBXC soll zusätzlich zum VBB-Build eigenständige native Anwendungen erzeugen können.

Eine Standalone-Anwendung soll aus einer ausführbaren Datei bestehen und keine separate VBXR-Installation benötigen. Sie enthält den kompilierten Programmcode und ausschließlich die dafür benötigten VBX-Runtime-Bestandteile sowie notwendige Systemabhängigkeiten.

Der VBB-Build bleibt unverändert als eigenständiger Ausgabemodus erhalten.

### 9.2 Build-Pipeline

```text
VBX Source (.vb)
       |
       v
      VBXC
       |
       v
  Compiler-Repräsentation
       |
       v
Semantic Analysis
       |
       v
Dependency Analysis
       |
       v
    Optimizer
       |
       v
Native Code Generation
       |
       v
Runtime Selection
       |
       v
    Native Linker
       |
       +----------------+
       |                |
       v                v
   Windows            Linux
    PE/EXE              ELF
```

Die genaue interne Pipeline wird an die bestehende VBXC-Codegenerierung angepasst. Die Darstellung ist ein Zielbild und keine Festlegung auf eine bestimmte IR.

### 9.3 Runtime Dependency Analysis

VBXC muss die benötigten Runtime-Funktionen und deren Abhängigkeiten ermitteln.

Zu berücksichtigen sind:

- direkte Funktionsaufrufe
- indirekte Runtime-Abhängigkeiten
- interne Modulabhängigkeiten
- globale Variablen und Initialisierer
- Event-Handler und Callbacks
- dynamische Funktions- oder Namespace-Auflösung
- registrierte Funktionen und Module
- plattformabhängige Runtime-Bestandteile

Bei dynamischer Auflösung muss die Analyse konservativ vorgehen. Im Zweifel muss ein größerer Funktionsumfang eingebunden werden, statt eine zur Laufzeit benötigte Funktion zu entfernen.

### 9.4 Linker und Ausgabeformate

Zu untersuchen sind:

- Erzeugung beziehungsweise Nutzung nativer Objektdateien
- statisches Linken der Runtime
- Dead Code Elimination auf Funktions- oder Objektdateiebene
- plattformabhängige Systembibliotheken
- Ressourcen und Metadaten
- Programmstart und Initialisierung
- Aufrufkonventionen und ABI
- PE-Ausgabe für Windows
- ELF-Ausgabe für Linux

LLVM/LLD kann als Linker-Infrastruktur untersucht werden. Eine vollständige Übernahme des LLVM-Compilers ist ausdrücklich nicht vorgesehen. Die Entscheidung muss zur vorhandenen nativen Codegenerierung passen.

### 9.5 Build-Modi

Der bisherige Build bleibt bestehen:

```bash
vbxc program.vb
```

Ergebnis:

```text
program.vbb
```

Zusätzlicher Standalone-Modus, beispielhaft:

```bash
vbxc program.vb -standalone
```

Ergebnis:

- Windows: `program.exe`
- Linux: `program`

Die endgültigen CLI-Optionen und Konfigurationsmöglichkeiten werden später festgelegt.

### 9.6 Build-Metadaten

Eine Standalone-Datei soll auslesbare Informationen über ihren Build enthalten:

- VBXC-Version
- Runtime-Version
- Zielbetriebssystem
- Zielarchitektur
- Build-Konfiguration
- eingebundene Runtime-Komponenten

## 10. Portierungsreihenfolge und Entwicklungsphasen

### Phase 0 – Bestandsaufnahme und Referenztests

- Go-Versionen von VBXC und VBXR als Referenz sichern.
- vorhandene Runtime- und Compiler-Tests erfassen
- VBB-Format dokumentieren
- Bytecode- und Maschinencodepfade getrennt erfassen
- JIT-Schnittstellen und Plattformabhängigkeiten untersuchen
- Plugin-/Modulliste nach Compiler- und Runtime-Aufgaben klassifizieren
- aktuelle Benchmarks reproduzierbar machen

### Phase 1 – VBXR nach Rust

- VBB-Lader und Validierung implementieren
- VM-Grundstrukturen portieren
- Bytecode-Ausführung portieren
- nativen Maschinencodepfad integrieren
- JIT portieren beziehungsweise geeignete technische Lösung festlegen
- Runtime-Core implementieren
- benötigte Runtime-Funktionen und Module ergänzen
- Host-Schnittstellen definieren
- Windows x86-64 und Linux x86-64 testen

Die Go-Version bleibt während dieser Phase ausführbar und dient als Vergleichsbasis.

### Phase 2 – VBXR-Kompatibilität und Stabilisierung

- vollständige bestehende Runtime-Tests gegen Rust ausführen
- identische VBB-Testfälle mit Go und Rust vergleichen
- Fehlerverhalten und Randfälle vergleichen
- Speicherverbrauch und Allokationen messen
- Bytecode- und Native-Code-Benchmarks vergleichen
- Regressionen beheben
- erst danach Go-VBXR als primäre Runtime ablösen

### Phase 3 – VBXC nach Rust

- Lexer und Parser portieren
- semantische Analyse portieren
- bestehende Compilerrepräsentation übernehmen oder begründet weiterentwickeln
- Bytecode- und Maschinencodegenerierung portieren
- VBB-Ausgabe kompatibel halten
- Modul- und Funktionsregistrierung portieren
- Compilerdiagnostik und Fehlerpositionen erhalten
- Rust-VBXC mit Rust-VBXR und der Go-Referenz testen

### Phase 4 – Standalone-Build auf Rust-Basis

- Runtime modularisieren
- Funktionsabhängigkeiten erfassen
- Dependency Analysis implementieren
- Linker-Infrastruktur auswählen
- Windows x86-64 PE/EXE erzeugen
- Linux x86-64 ELF ergänzen
- Dateigröße und Laufzeitverhalten messen
- dynamische Aufrufe konservativ behandeln
- Standalone-Programme ohne separate VBXR-Installation testen

### Phase 5 – Optimierung und Ablösung

Mögliche Optimierungen werden einzeln und messbar umgesetzt:

- Constant Folding
- Dead Code Elimination
- Control Flow Optimization
- Register Allocation
- Function Inlining
- Link-Time Optimization

Optimierungen dürfen erst nach korrekter Funktionsweise und mit reproduzierbaren Vergleichsmessungen übernommen werden.

## 11. Tests und Erfolgskriterien

Die Portierung gilt nicht allein dann als erfolgreich, wenn Beispielprogramme laufen.

Mindestens folgende Nachweise sind erforderlich:

| Bereich | Erfolgskriterium |
|---|---|
| VBB-Kompatibilität | Bestehende VBB-Testdateien werden korrekt geladen |
| Bytecode | Bestehende Bytecode-Tests liefern identische Ergebnisse |
| Maschinencode | Native-Code-Testfälle laufen korrekt |
| JIT | JIT-Testfälle und Aufrufübergänge funktionieren |
| Runtime | Bestehende Runtime-Tests bestehen |
| Module | benötigte Funktionen verhalten sich kompatibel |
| Fehler | Fehlercodes und relevante Diagnostik bleiben nachvollziehbar |
| Plattformen | Windows x86-64 und Linux x86-64 werden getestet |
| Standalone | erzeugte Dateien laufen ohne separate VBXR-Installation |
| Regression | Go- und Rust-Ergebnisse sind für dieselben Testfälle vergleichbar |

Die vorhandenen Benchmarks sollen als Ausgangspunkt dienen. Geschwindigkeit ist ein Messwert, kein Ersatz für Kompatibilität.

## 12. Abgrenzung zur IDE und zu VBXUI

Die Rust-Portierung von VBXR und VBXC ist eine eigenständige technische Arbeit.

- VBXR enthält keine GUI-Implementierung.
- VBXC enthält keine IDE- oder GUI-Logik.
- VBXUI bleibt die separate Rust-Komponente für Programmstart und GUI.
- Die IDE wird erst nach der Portierung und Stabilisierung von VBXR und VBXC umgesetzt.
- Die Schnittstellen zwischen VBXUI und VBXR müssen unabhängig von internen Rust-Datenstrukturen definiert sein.

Da die zukünftigen Komponenten Rust verwenden, entfällt die bisher vorgesehene dauerhafte Go/Rust-FFI als notwendige Architekturgrundlage. Ob Komponenten im selben Prozess über Rust-Bibliotheksschnittstellen oder als getrennte Prozesse kommunizieren, wird anhand von Lebenszyklus, Stabilität und Deployment entschieden.

## 13. Offene technische Entscheidungen

Folgende Punkte sind noch zu untersuchen und werden hier nicht vorweggenommen:

1. Welche bestehenden VM-Datenstrukturen lassen sich sinnvoll übernehmen?
2. Welche Ownership-Strategie passt zu Werten, Arrays, Maps und globalem Zustand?
3. Wie wird ausführbarer Speicher für JIT-Code auf Windows und Linux verwaltet?
4. Wird die vorhandene JIT-Implementierung direkt portiert oder teilweise neu aufgebaut?
5. Welche Rust-Bibliotheken sind für Linken, Objektdateien und Plattformdetails geeignet?
6. Welche Module werden von VBXR, VBXC oder beiden benötigt?
7. Welche Module müssen als Rust-Code neu implementiert werden?
8. Welche Funktionen müssen bei dynamischer Auflösung konservativ eingebunden werden?
9. Wie wird die gemeinsame Runtime zwischen VBXR und Standalone technisch paketiert?
10. Welche VBB-Informationen sind für GUI-Metadaten, Symbole und Runtime-Auflösung erforderlich?
11. Wie werden Debug-Informationen und Stacktraces in VBB und Standalone erhalten?
12. Welche Build- und Testautomatisierung wird für beide Zielplattformen verwendet?

## 14. Entwicklungsziel

Das langfristige Ziel ist eine native VBX-Plattform mit einer gemeinsamen Rust-Codebasis für Compiler und Runtime.

Sie unterstützt zwei Ausführungsmodelle:

**VBB-Modell**

VBXC erzeugt eine VBB-Datei. VBXR lädt und führt den enthaltenen Bytecode und/oder nativen Maschinencode aus. Die Runtime kann von mehreren VBB-Programmen gemeinsam verwendet werden.

**Standalone-Modell**

VBXC erzeugt eine native EXE- oder ELF-Datei. Diese enthält den Programmcode und die tatsächlich benötigten Runtime-Funktionen. Eine separate VBXR-Installation ist nicht erforderlich.

Beide Modelle verwenden dieselbe Runtime-Implementierung.

**Grundprinzip: Eine Sprache, ein Compiler, eine Runtime-Codebasis und zwei Ausführungsmodelle.**
