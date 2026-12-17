# VBX – Architekturkonzept für VBXUI und die IDE

**Projekt:** VBX  
**Komponenten:** VBXUI / VBX IDE  
**Status:** Architekturentwurf  
**Stand:** 13.11.2026  
**Ziel:** Eine modulare Entwicklungsumgebung und ein gemeinsames GUI-Framework für VBX-Anwendungen

---

## 1. Zielsetzung

Die VBX IDE soll die zentrale Entwicklungsumgebung für die Programmiersprache VBX werden. Sie verbindet die Entwicklung von Konsolen- und GUI-Anwendungen mit zusätzlichen Werkzeugen zur Bearbeitung und Analyse unterschiedlicher Dateiformate.

Die IDE soll unter anderem bieten:

- VBX-Code-Editor
- Projekt- und Dokumentverwaltung
- Build-, Ausführungs- und Diagnosefunktionen
- visuellen Form Designer
- Eigenschaften- und Ereignisverwaltung
- integrierte Werkzeuge wie Parsix und Base64
- eine interne Erweiterungsarchitektur für zusätzliche Werkzeuge

Die IDE wird in Rust entwickelt. VBXUI wird ebenfalls in Rust entwickelt und stellt das gemeinsame GUI-Framework sowie den Start- und Host-Bereich für kompilierte VBX-Anwendungen bereit.

Die IDE ersetzt weder VBXC noch VBXR. Sie steuert deren Verwendung und stellt die Entwicklungsoberfläche bereit.

Die Portierung von VBXR und anschließend VBXC nach Rust ist Voraussetzung für die geplante IDE-Umsetzung. Die IDE soll auf den stabilisierten Rust-Versionen und deren dokumentierten Schnittstellen aufbauen.

## 2. Architekturgrundsätze

1. VBXC kompiliert VBX-Quellcode.
2. VBXR führt ausschließlich kompilierten Code aus und kennt keine GUI.
3. VBXUI ist für Programmstart, GUI-Darstellung und GUI-Ereignisse zuständig.
4. Die IDE ist eine Entwicklungsumgebung und nicht selbst Compiler oder Runtime.
5. Form Designer und Laufzeit verwenden dieselben Control-Definitionen und Eigenschaften.
6. Konsolenanwendungen laden keine GUI-Komponenten.
7. Der Anwender muss nicht zwischen VBXR und VBXUI als Startprogramm entscheiden.
8. Parsix und andere Werkzeuge bleiben unabhängig von VBXC.
9. Interne IDE-Module haben Vorrang vor einer frühzeitig festgelegten öffentlichen Plugin-API.
10. Die IDE wird erst nach der Portierung und Stabilisierung von VBXR und VBXC umgesetzt.

## 3. Gesamtarchitektur

```text
                         VBX IDE (Rust)
                               |
             +-----------------+-----------------+
             |                 |                 |
          IDE Core         VBXUI / Designer   Werkzeuge
             |                 |                 |
       +-----+------+          |           +-----+------+
       |            |          |           |            |
   Code-Editor  Projekte   Form Designer  Parsix      Base64
       |
       v
   VBXC (Rust)
       |
       v
   VBB-Datei
       |
       v
   VBXUI (Rust)  <---- einheitlicher Programmstart
       |
       +--------------------------+
       |                          |
       v                          v
  Konsolenpfad                GUI-Pfad
       |                          |
       +------------+-------------+
                    |
                    v
               VBXR (Rust)
                    |
                    v
          VBX Runtime / Programmcode
```

Die Darstellung ist logisch. Ob einzelne Komponenten als Bibliotheken im selben Prozess oder als eigenständige Programme laufen, wird anhand ihrer Lebenszyklen und Schnittstellen entschieden. Die IDE soll keine internen VM-Datenstrukturen direkt verwenden müssen.

## 4. Komponenten und Verantwortlichkeiten

| Komponente | Technologie | Aufgabe |
|---|---|---|
| VBX IDE | Rust | Entwicklungsumgebung |
| VBXUI | Rust | Programmstarter, GUI-Framework und GUI-Host |
| VBXC | Rust (nach Portierung) | Compiler und Build-Ausgaben |
| VBXR | Rust (nach Portierung) | Bytecode-/Maschinencode-Ausführung und Runtime |
| Parsix | vorhandene Implementierung / wiederverwendbare Bibliothek | JSON-, XML- und YAML-Werkzeuge |
| Base64 | vorhandene Implementierung / wiederverwendbare Komponente | Base64-Kodierung und -Dekodierung |

Die IDE und VBXUI sind getrennte Komponenten, auch wenn sie gemeinsame UI- und Control-Bibliotheken verwenden können.

### 4.1 VBX IDE

Die IDE ist zuständig für:

- Hauptfenster, Menüs und Werkzeugleisten
- Projektverwaltung
- Dokumentverwaltung und Tabs
- Code-Editor
- Form Designer
- Build- und Startsteuerung
- Darstellung von Compiler- und Laufzeitmeldungen
- integrierte Werkzeuge
- interne Modul- und Erweiterungsverwaltung

Die IDE kompiliert und führt Programme nicht selbst aus.

### 4.2 VBXUI

VBXUI ist die zentrale Start- und GUI-Komponente für kompilierte VBX-Anwendungen.

VBXUI übernimmt:

- Laden der VBB-Datei
- Erkennen des Anwendungstyps
- Auswahl und Initialisierung des passenden Ausführungswegs
- Laden von GUI-Metadaten und Ressourcen bei GUI-Anwendungen
- Erzeugen und Verwalten von Fenstern, Formularen und Controls
- Verwaltung von Control-Eigenschaften
- Verarbeitung von GUI-Ereignissen
- Weiterleitung von Ereignissen an VBXR
- Übernahme von Control-Änderungen aus VBXR
- Verwaltung des GUI-Lebenszyklus

VBXUI führt selbst keinen VBX-Programmcode aus.

### 4.3 VBXR

VBXR ist für die Ausführung des kompilierten Programmcodes zuständig.

VBXR:

- lädt und validiert den ausführbaren Teil von VBB
- führt Bytecode und nativen Maschinencode aus
- verwaltet Programmzustand, Variablen und Runtime-Objekte
- führt Funktionen, Prozeduren und Ereignis-Handler aus
- stellt Runtime-Funktionen bereit
- meldet Ergebnisse und Laufzeitfehler

VBXR kennt keine Formulare, Fenster, Controls oder nativen GUI-Objekte. Bei GUI-Anwendungen kommuniziert VBXR ausschließlich über eine definierte Host-Schnittstelle mit VBXUI.

### 4.4 VBXC

VBXC übersetzt VBX-Quellcode in die kompilierten Ausgabeformate.

Die IDE verwendet VBXC über eine stabile Schnittstelle. Compilerdiagnostik, Fehlerpositionen und Build-Ergebnisse müssen strukturiert auswertbar sein, damit sie im Editor dargestellt werden können.

Die IDE soll keine Compilerlogik duplizieren.

## 5. Anwendungstypen und einheitlicher Programmstart

VBX unterstützt zunächst zwei Anwendungstypen:

- Konsolenanwendungen
- GUI-Anwendungen

Der Anwendungstyp wird im Projekt festgelegt und in der kompilierten VBB-Datei eindeutig hinterlegt.

### 5.1 Einheitlicher Einstiegspunkt

Jede VBB-Anwendung wird über VBXUI gestartet. Der Anwender muss nicht selbst entscheiden, ob VBXR oder VBXUI aufzurufen ist.

VBXUI liest die VBB-Metadaten und entscheidet über den Ausführungsweg.

**Konsolenanwendung:**

1. VBXUI lädt die VBB-Datei.
2. VBXUI erkennt den Anwendungstyp.
3. VBXUI initialisiert keine GUI.
4. VBXUI startet beziehungsweise initialisiert VBXR.
5. VBXR führt das Programm aus.

**GUI-Anwendung:**

1. VBXUI lädt die VBB-Datei.
2. VBXUI erkennt den Anwendungstyp.
3. VBXUI lädt GUI-Metadaten und Ressourcen.
4. VBXUI erzeugt Formulare und Controls.
5. VBXUI startet beziehungsweise initialisiert VBXR.
6. VBXR führt den Programmeinstieg aus.
7. VBXUI verarbeitet GUI-Ereignisse und leitet sie an VBXR weiter.

VBXR bleibt in beiden Fällen GUI-unabhängig.

### 5.2 Abgrenzung zum Standalone-Modell

Das VBB-Modell verwendet VBXUI als einheitlichen Einstiegspunkt.

Das Standalone-Modell erzeugt eine native EXE- oder ELF-Datei, die Programmcode und benötigte Runtime-Komponenten enthält. Die genaue Einbindung von GUI-Anwendungen in das Standalone-Modell ist noch festzulegen. Es darf nicht vorausgesetzt werden, dass jede Standalone-Datei automatisch VBXUI benötigt oder dass GUI-Funktionalität in VBXR integriert wird.

## 6. VBB und Formdefinitionen

VBB ist das kompilierte Programmformat. Es enthält die Informationen, die für die Ausführung benötigt werden.

Für GUI-Anwendungen sind zusätzlich erforderlich:

- Anwendungstyp
- Formdefinitionen beziehungsweise GUI-Metadaten
- Ereigniszuordnungen
- Ressourcenverweise oder eingebettete Ressourcen
- gegebenenfalls Symbol- und Debug-Informationen

Die ausführbaren Codebereiche und GUI-Metadaten müssen logisch getrennt bleiben:

- VBXR verarbeitet ausführbaren Code.
- VBXUI verarbeitet GUI-Metadaten und Ressourcen.

VBXUI muss den Maschinencode nicht interpretieren. VBXR muss keine nativen GUI-Objekte kennen.

### 6.1 Formdatei

Der Form Designer speichert Formulare zunächst in einem eigenen versionierten Format, beispielsweise `.vbf`.

Eine Formdefinition enthält mindestens:

- Formularname und Titel
- Größe und weitere Formeigenschaften
- Controls mit Typ und eindeutigem Namen
- Position und Abmessungen
- Control-Eigenschaften
- Ereigniszuordnungen
- Layoutinformationen
- Ressourcenverweise

Beim Build werden die Formdefinitionen und benötigten Ressourcen in die VBB-Datei übernommen oder in einer eindeutig zugeordneten Paketstruktur bereitgestellt. Bevorzugt wird eine VBB-Datei, die alle zur Ausführung benötigten Forminformationen enthält.

Das genaue Format und die Serialisierung werden gesondert spezifiziert.

## 7. VBXUI und Form Designer

VBXUI stellt die gemeinsame Control- und Formularbasis bereit, die sowohl zur Designzeit als auch zur Laufzeit verwendet wird.

### 7.1 Design-Time

Der Form Designer verwendet VBXUI-Komponenten beziehungsweise gemeinsame Control-Metadaten für:

- Formulare erstellen, laden und speichern
- Controls aus einer Toolbox auswählen
- Controls platzieren, verschieben und skalieren
- Eigenschaften anzeigen und bearbeiten
- unterstützte Ereignisse eines Controls ermitteln
- Layouts bearbeiten
- Formularvorschau darstellen
- Formdefinitionen validieren

### 7.2 Runtime

Beim Start einer GUI-Anwendung übernimmt VBXUI:

- Formdefinitionen aus VBB laden
- Fenster und Controls erzeugen
- Eigenschaften setzen und auslesen
- GUI-Ereignisse entgegennehmen
- Ereignisse an VBXR übermitteln
- Änderungen aus VBXR auf sichtbare Controls übertragen
- GUI-Eventloop und Fensterlebenszyklus verwalten

Design-Time und Runtime sollen dieselben Control-Definitionen verwenden. Ein Button soll im Designer dieselben grundlegenden Eigenschaften und Ereignisse besitzen wie zur Laufzeit.

### 7.3 Controls und Ereignisse

Als erste Controls sind vorgesehen:

- Form
- Button
- Label
- TextBox

Weitere Controls können schrittweise ergänzt werden, beispielsweise Checkbox, ComboBox und ListView.

Ereignisse können unter anderem sein:

- Load
- Click
- DoubleClick
- Change
- KeyDown
- KeyUp
- MouseEnter
- MouseLeave

Die endgültigen Eigenschaften, Methoden und Ereignisse werden in einem eigenen Control-Vertrag festgelegt.

## 8. Kommunikation zwischen VBXUI und VBXR

VBXUI und VBXR haben getrennte Verantwortungsbereiche:

| VBXUI | VBXR |
|---|---|
| Fenster, Formulare und Controls | VBX-Programmzustand |
| GUI-Eigenschaften | Variablen und Runtime-Objekte |
| Benutzerereignisse erkennen | Ereignisprozeduren ausführen |
| Darstellung und Eventloop | Programmlogik |
| GUI-Lebenszyklus | Runtime-Lebenszyklus |

Ein GUI-Ereignis wird von VBXUI erkannt und als definierter Aufruf an VBXR übergeben. VBXR führt die zugeordnete kompilierte Prozedur aus. Änderungen an GUI-Eigenschaften werden über die Host-Schnittstelle an VBXUI zurückgegeben.

Die Schnittstelle muss mindestens definieren:

- Runtime-Instanz und Lebenszyklus
- Aufruf einer kompilierten Prozedur
- Übergabe von Argumenten und Rückgabewerten
- Control-Identifikation
- Lesen und Schreiben von Control-Eigenschaften
- Fehler- und Statusmeldungen
- Threading und GUI-Thread-Anforderungen
- Eigentum und Lebensdauer übergebener Daten

Da VBXR und VBXUI zukünftig beide in Rust implementiert sind, ist keine Go/Rust-FFI als dauerhafte Architekturvorgabe erforderlich. Ob die Kommunikation über eine Rust-Bibliotheksschnittstelle oder eine Prozessgrenze erfolgt, bleibt eine technische Entscheidung. Die Schnittstelle muss unabhängig von internen VM- und GUI-Datenstrukturen bleiben.

## 9. IDE Core

Der IDE Core stellt die gemeinsame Infrastruktur bereit:

- Hauptfenster
- Menüsystem und Toolbar beziehungsweise Ribbon
- Dokumentverwaltung und Tabs
- Projektverwaltung
- Datei- und Verzeichnisverwaltung
- Docking-Fenster und Werkzeugbereiche
- Einstellungen
- Befehls- und Tastenkürzelverwaltung
- gemeinsame Fehler- und Ausgabefenster
- interne Modulverwaltung

Der IDE Core soll möglichst wenig format- oder werkzeugspezifische Logik enthalten. Die einzelnen Werkzeuge verwenden gemeinsame IDE-Schnittstellen.

## 10. VBX Code Editor

Der VBX Code Editor ist für die Bearbeitung von VBX-Quellcode zuständig.

Vorgesehene Funktionen:

- Syntaxhervorhebung
- Einrückung und grundlegende Editorfunktionen
- Syntax- und semantische Diagnose
- Fehler- und Warnungsanzeige
- Codevervollständigung
- Navigation zu Funktionen, Subs und Variablen
- Suche und Ersetzen
- Build und Dry Run
- Starten und Beenden von Programmen
- Debugging-Unterstützung, soweit VBXR entsprechende Schnittstellen bereitstellt

Die IDE verwendet die Analyse- und Compilerfunktionen von VBXC. Sie soll keinen zweiten VBX-Parser oder eine parallele Semantikanalyse entwickeln, wenn diese Informationen vom Compiler bereitgestellt werden können.

Die konkrete Editorbibliothek und die Schnittstelle für Live-Analyse werden später festgelegt.

## 11. Projekt- und Dokumentverwaltung

Die IDE benötigt eine gemeinsame Dokumentverwaltung, die von allen integrierten Werkzeugen verwendet wird.

Sie verwaltet unter anderem:

- geöffnete Dokumente
- Dateipfade und Dokumenttypen
- Änderungsstatus
- Speichern und Speichern unter
- aktive Dokumente und Tabs
- Zuordnung eines Dokuments zum zuständigen Editor
- Wiederherstellung ungespeicherter Änderungen, sofern implementiert

Beispiele für Dokumenttypen:

- VBX-Quellcode
- Formdefinitionen (`.vbf`)
- JSON
- XML
- YAML
- allgemeine Textdateien
- später gegebenenfalls Binärdateien

Die jeweiligen Editoren bleiben für ihre spezifische Darstellung und Bearbeitung zuständig.

Die Projektverwaltung unterstützt mindestens Konsolen- und GUI-Projekte. Projektkonfigurationen sollen Anwendungstyp, Quelldateien, Formulare, Ressourcen und Build-Einstellungen beschreiben.

## 12. Integrierte Werkzeuge

Die IDE soll auch als erweiterbare Entwicklungswerkzeug-Umgebung dienen. Werkzeuge bleiben möglichst eigenständige Komponenten und werden über gemeinsame IDE-Schnittstellen eingebunden.

### 12.1 Parsix

Parsix wird zunächst eigenständig entwickelt. Die vorhandenen Parser-, Validierungs- und Formatierungskomponenten sollen später wiederverwendet und in die IDE integriert werden.

Unterstützte Formate:

- JSON
- YAML
- XML

Vorgesehene Funktionen:

- Syntaxhervorhebung
- Parsen und Validieren
- Formatierung
- Fehleranzeige mit Zeilen- und Spaltenangaben
- Suche und Ersetzen
- Undo und Redo
- Vergleich zweier Dokumente
- Diff und Merge
- synchronisierte Darstellung
- Übernahme ausgewählter Textbereiche zwischen Dokumenten

Parsix ist ein IDE-Werkzeug und keine Erweiterung von VBXC. VBXC muss für diese Funktionen nicht verwendet oder verändert werden.

Bei YAML müssen Kommentare, Leerzeilen und relevante Formatierungsinformationen bei Bearbeitungen möglichst erhalten bleiben.

### 12.2 Base64

Ein vorhandenes Base64-Werkzeug soll als integriertes Werkzeug wiederverwendet werden.

Vorgesehene Funktionen:

- Datei nach Base64 kodieren
- Base64 zurück in eine Datei dekodieren
- Text kodieren und dekodieren
- Binärdateien unterstützen
- Ergebnisse in die Zwischenablage kopieren
- Ergebnisse speichern
- optional Dateityp beziehungsweise MIME-Type erkennen

Eine Integration in den Projekt-Explorer, beispielsweise über Kontextmenüaktionen, ist möglich.

### 12.3 Weitere mögliche Werkzeuge

Mögliche spätere Werkzeuge:

| Werkzeug | Zweck |
|---|---|
| SQL-Editor | SQL-Abfragen bearbeiten |
| Datenbank-Browser | Datenbanken und Tabellen untersuchen |
| REST-Client | HTTP-Anfragen testen |
| Hex-Editor | Binärdateien untersuchen |
| Log-Viewer | Logdateien analysieren |
| Git-Integration | Versionsverwaltung |
| Hash-Tool | Prüfsummen berechnen |
| Konverter | Formate und Dateien umwandeln |

Diese Werkzeuge sind keine Voraussetzung für die erste IDE-Version.

## 13. Erweiterungsarchitektur

Es wird zwischen internen IDE-Modulen und externen Erweiterungen unterschieden.

### 13.1 Interne Module

Die zunächst vorgesehenen Werkzeuge werden als klar abgegrenzte Komponenten entwickelt und mit der IDE ausgeliefert.

Beispiele:

- VBX Code Editor
- Form Designer
- Parsix
- Base64

Sie können direkt auf die stabilen internen IDE-Schnittstellen zugreifen.

### 13.2 Externe Plugins

Eine öffentliche Plugin-API für Drittentwickler ist eine spätere Ausbaustufe.

Sie wird erst festgelegt, wenn die internen Modulgrenzen und Schnittstellen ausreichend erprobt und stabil sind. Es besteht kein Zwang, bereits in der ersten IDE-Version ein dynamisches Plugin-System bereitzustellen.

## 14. Mögliche Projekt- und Komponentenstruktur

Eine mögliche Trennung der Repositories:

```text
vbx/
    VBXC
    VBXR

vbx-ui/
    VBXUI

vbx-ide/
    IDE Core
    Code Editor
    Form Designer
    Parsix-Integration
    Base64-Integration
```

Parsix und Base64 können zunächst eigenständige Projekte bleiben. Die Integration soll wiederverwendbare Bibliotheken oder klar abgegrenzte Komponenten nutzen.

Eine mögliche interne Struktur der IDE:

```text
vbx-ide/
├── core/
│   ├── application
│   ├── commands
│   ├── documents
│   ├── projects
│   ├── settings
│   └── errors
├── ui/
│   ├── main_window
│   ├── menus
│   ├── docking
│   └── tabs
├── editor/
│   ├── code_editor
│   └── text_editor
├── designer/
│   ├── form_designer
│   ├── toolbox
│   └── properties
├── tools/
│   ├── parsix
│   └── base64
├── compiler/
│   └── vbx_compiler_bridge
└── runtime/
    └── vbxui_bridge
```

Die Struktur ist ein Vorschlag. Entscheidend ist die Trennung zwischen IDE Core, VBXUI, Editoren, Designer und Werkzeugen.

## 15. Entwicklungsreihenfolge

Die IDE wird nach der Portierung und Stabilisierung von VBXR und VBXC umgesetzt.

### Vorbereitende Voraussetzung

- Rust-Version von VBXR stabil
- Rust-Version von VBXC stabil
- VBB- und Runtime-Schnittstellen dokumentiert
- VBXUI-Grundarchitektur und Control-Vertrag abgestimmt

### Etappe 1 – IDE-Grundgerüst

- Hauptfenster
- Menü- und Werkzeugleisten
- Dokumentverwaltung
- Tabs und Docking
- Projektverwaltung
- Einstellungen und Befehlsverwaltung

### Etappe 2 – Compilerintegration und Code Editor

- VBXC anbinden
- Build-Ausgaben und Diagnosen darstellen
- Syntaxhervorhebung
- Navigation und grundlegende Codeanalyse
- Build, Dry Run und Start
- Live-Analyse und Autovervollständigung schrittweise ergänzen

### Etappe 3 – VBXUI und Form Designer

- gemeinsame Control-Definitionen verwenden
- Toolbox
- Controls platzieren, verschieben und skalieren
- Properties-Fenster
- Ereignisverwaltung
- Formdefinitionen laden und speichern
- Vorschau und Ausführung
- GUI-Projekte vollständig bauen und testen

### Etappe 4 – Zusätzliche Werkzeuge

- Parsix-Komponenten integrieren
- Base64-Werkzeug integrieren
- gemeinsame Dokumentfunktionen verwenden
- weitere Werkzeuge bei Bedarf ergänzen

### Etappe 5 – Erweiterbarkeit

- interne Modulgrenzen stabilisieren
- interne Erweiterungsschnittstellen dokumentieren
- erst danach eine öffentliche Plugin-API prüfen

## 16. Offene Architekturentscheidungen

Folgende Punkte sind noch nicht abschließend festgelegt:

1. GUI-Framework und native Backends für VBXUI und IDE
2. ob IDE und VBXUI gemeinsame UI-Bibliotheken oder getrennte Oberflächen verwenden
3. Prozess- oder Bibliotheksgrenze zwischen VBXUI und VBXR
4. konkreter Vertrag für Aufruf kompilierter Prozeduren und Control-Zugriffe
5. Threading-Modell zwischen GUI-Eventloop und Runtime
6. endgültige VBB-Struktur für GUI-Metadaten und Ressourcen
7. endgültiges `.vbf`-Format und dessen Versionierung
8. Control-Eigenschaften, Methoden und Ereignisse
9. Compiler-API beziehungsweise strukturierte CLI-Diagnostik
10. Editorbibliothek und Live-Analyse-Schnittstelle
11. Projektdateiformat und Build-Konfiguration
12. Einbindung von GUI-Anwendungen in das Standalone-Modell
13. interne Modul- und externe Plugin-Schnittstellen
14. Wiederverwendungsform der Parsix- und Base64-Komponenten

Diese Entscheidungen werden erst anhand der stabilisierten Compiler-, Runtime- und VBXUI-Schnittstellen getroffen.

## 17. Architekturgrundsatz

**VBXC kompiliert. VBXR führt den kompilierten Code aus. VBXUI startet VBB-Anwendungen und stellt bei GUI-Anwendungen die Oberfläche bereit. Die VBX IDE verbindet die Entwicklungswerkzeuge und steuert den Entwicklungsprozess.**

VBXR kennt keine GUI. VBXUI kennt die GUI, führt aber keinen VBX-Programmcode aus. Die IDE bleibt von der internen Implementierung der VM unabhängig.

Die IDE baut auf der Rust-Plattform auf, die zuvor durch die Portierung von VBXR und VBXC geschaffen wird.
