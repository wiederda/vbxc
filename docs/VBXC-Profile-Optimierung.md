# Prüfbericht – VBXC: Optimierung der eingebetteten Standalone-Runtime-Profile

**Art:** Prüfbericht, keine Produktivänderung
**Projekt:** VBX / VBXC
**Stand:** 2026-12-16
**Grundlage:** `Aufträge/VBXC/Prüfauftrag VBXC – Optimierung der eingebetteten Standalone-Runtime-Profile.md`
**Messumgebung:** Windows, Go 1.27.1, 7-Zip 26.06, `github.com/klauspost/compress v1.20.5`, `github.com/ulikunitz/xz v0.5.15`

## 0. Kurzfassung

Die eingebetteten Profile lassen sich ohne Funktionsverlust deutlich verkleinern. Der größte
Effekt entsteht nicht durch ein besseres Einzelverfahren, sondern durch **Solid-Kompression
aller acht Profile in einem Archiv**: Die Profile enthalten große, adressverschobene
Teilstücke derselben Runtime und Standardbibliothek. Ein Verfahren mit großem Suchfenster
findet diese Übereinstimmungen; gzip mit 32-KiB-Fenster findet sie nicht.

**Empfehlung:** Umstellung von acht einzelnen gzip-Dateien auf **ein solid-komprimiertes
zstd-Archiv mit Manifest** (ein kombiniertes Archiv für Windows und Linux).

| Kennzahl | Ist | Empfohlene Lösung | Änderung |
|---|---:|---:|---:|
| Eingebettete Profildaten | 52.447.033 B (50,02 MiB) | 23.448.457 B (22,36 MiB) | −29.000.000 B (−27,66 MiB) |
| VBXC-Binary, `-s -w`, gemessen | 83.820.544 B (79,94 MiB) | 54.820.864 B (52,28 MiB) | −28.999.680 B (−27,66 MiB, −34,6 %) |

- Alle acht Profile werden **byte-identisch** aus dem Archiv rekonstruiert (SHA-256 geprüft).
- Die Extraktion ist reines Go, ohne externe Werkzeuge, und dauert im schlechtesten Fall
  **122 ms** bei ca. **26 MiB** Heap-Bedarf (gemessen bis `linux/full`).
- `github.com/klauspost/compress/zstd` ist in VBXC bereits enthalten (über die
  7z-Unterstützung). Es entsteht **keine neue Abhängigkeit und kein zusätzlicher
  Decoder-Größenaufschlag** in der Binary.
- Das Ergebnis ist reproduzierbar (zweimal komprimiert, gleiche SHA-256).

Die externe xz-Variante (7-Zip) käme auf ca. 46,8–47,2 MiB, benötigt aber ein externes
Werkzeug beim Profilbau und deutlich mehr Dekompressionszeit/-speicher. Sie wird nicht als
Standard empfohlen.

---

## 1. Bestandsanalyse

### 1.1 Aufbau

Die Profile werden von `cmd/vbxprofiles` mit Go gebaut und als einzelne gzip-Dateien unter
`cmd/vbxc/profiles/<ziel>_amd64/<profil>.gz` abgelegt. `cmd/vbxc/profiles.go` bettet den
gesamten Ordner per `//go:embed all:profiles` ein. `internal/standalone` liest beim
Standalone-Build die Größen der Profile, wählt das kleinste passende Profil, entpackt es mit
`compress/gzip` und hängt den erzeugten Maschinencode an.

Die Profilgruppe ist unverändert:

| Profil | Namensräume | Zweck |
|---|---|---|
| `core` | `convert`, `crypt`, `debug`, `env`, `json`, `map`, `string`, `template` | Text, Daten, Konfiguration |
| `net` | `core` + `acme`, `cert`, `geo`, `keystore`, `kuma`, `net`, `password`, `smtp`, `websocket` | Netzwerk, HTTP, Zertifikate |
| `db` | `core` + `db` | SQLite, MSSQL, PostgreSQL |
| `full` | alle optionalen Namensräume außer `api` und `timer` | vollständige Runtime |

Die Definitionen sind kumulativ: `core` ist in `net`, `db` und `full` enthalten; `full`
enthält alle Namensräume. Das bedeutet aber **nicht**, dass die kompilierten Binärdateien
byte-identische Obermengen sind. Jedes Profil wird mit anderen Build-Tags separat gelinkt;
Symboladressen, Aufrufoffsets und Layout verschieben sich.

### 1.2 Größen der acht Profile

Gemessen an den aktuell erzeugten Dateien:

| Profil | Windows roh | Windows gzip | Linux roh | Linux gzip |
|---|---:|---:|---:|---:|
| `core` | 6.415.872 B | 2.584.006 B | 6.201.504 B | 2.492.269 B |
| `net` | 11.847.168 B | 4.730.723 B | 11.514.016 B | 4.604.533 B |
| `db` | 15.233.536 B | 6.217.752 B | 14.864.544 B | 6.082.910 B |
| `full` | 30.922.752 B | 12.901.763 B | 30.683.399 B | 12.833.077 B |
| **Summe** | **64.419.328 B** | **26.434.244 B** | **63.263.463 B** | **26.012.789 B** |

Gesamt: **127.682.791 B roh (121,78 MiB)**, **52.447.033 B gzip (50,02 MiB)**.

Die Windows-Binaries sind je nach Profil 0,6–3,4 % größer als die Linux-Binaries. Die
Profilstruktur und die Namensraumgruppen sind auf beiden Plattformen identisch.

Die aktuelle VBXC-Binary (Arbeitsbaum, `go build -trimpath -ldflags "-s -w"`) misst
**84.003.840 B (80,11 MiB)**; der HEAD-Stand ohne die uncommitteten Änderungen misst
**83.820.544 B (79,94 MiB)**. Das deckt sich mit den rund 80,1 MiB aus dem Auftrag.

### 1.3 Gemeinsame und unterschiedliche Datenblöcke

Für die Bestandsaufnahme wurden die rohen Profile mit Content-Defined Chunking (CDC)
verglichen: durchschnittlich 8 KiB große, inhaltsbestimmte Blöcke, minimale Größe 4 KiB,
maximale Größe 64 KiB. Ein Block gilt als gemeinsam, wenn seine SHA-256-Summe in beiden
Profilen vorkommt.

| Vergleich | Gesamtbytes | davon eindeutig | Redundanz durch exakt gleiche Blöcke |
|---|---:|---:|---:|
| Windows, alle vier Profile | 64.419.328 | 62.299.275 | 3,29 % |
| Linux, alle vier Profile | 63.263.463 | 61.158.356 | 3,33 % |
| Windows + Linux, alle acht Profile | 127.682.791 | 119.996.524 | 6,02 % |

Wichtige Einzelwerte (Bytes eines Profils, die als exakt gleiche CDC-Blöcke im jeweiligen
Vergleichsprofil vorkommen):

| Von \ In | `core` | `net` | `db` | `full` |
|---|---:|---:|---:|---:|
| `core` (Windows) | 6.415.872 | 148.211 | 197.366 | 109.080 |
| `net` (Windows) | 148.211 | 11.847.168 | 491.587 | 436.160 |
| `db` (Windows) | 197.366 | 491.587 | 15.233.536 | 1.220.136 |
| `full` (Windows) | 109.080 | 436.160 | 1.240.000 | 30.922.752 |

Die exakte Blockredundanz ist also **gering**. Die Profile sind keine einfachen
Dateikopien voneinander. Der große Kompressionseffekt entsteht erst durch Verfahren, die
**Teilstücke innerhalb eines Blocks** und **adressverschobene, nahezu identische Bereiche**
finden können. Genau das erklärt, warum gzip (32-KiB-Fenster, blocknah) kaum profitiert,
während zstd mit 64-MiB-Fenster und LZMA deutlich profitieren.

Zwischen Windows und Linux gibt es ebenfalls keine identischen Dateien, aber viele gleiche
Zeichenketten, Tabellen und Logikbereiche. Ein gemeinsames Archiv kann diese
plattformübergreifend referenzieren.

### 1.4 Bewertung der Bestandsstruktur

- Die Aufteilung in vier Profile ist fachlich sinnvoll und soll erhalten bleiben. Sie
  bestimmt die Größe der erzeugten Standalone-Programme.
- Die Profile werden separat gelinkt; dadurch ist die Byte-Redundanz gering, aber die
  inhaltliche Redundanz hoch.
- Die Einzeldateien mit gzip sind einfach und robust, verschenken aber rund 29 MB
  Einsparpotenzial.
- Die Profil-Assets sind Build-Ausgaben und nicht versioniert. Ein frischer Checkout baut
  VBXC ohne Profile; der Standalone-Build meldet das klar. Dieses Verhalten soll erhalten
  bleiben.

---

## 2. Untersuchte Optimierungsansätze

### 2.1 Beibehaltung der aktuellen Lösung

Acht einzelne gzip-Dateien, Auswahl und Entpacken wie bisher.

- **Größe:** 52.447.033 B eingebettet, VBXC ca. 80 MiB.
- **Vorteile:** keine Änderung, maximal einfach, einzelne Profile direkt inspizierbar.
- **Nachteile:** rund 29 MB verschenktes Potenzial.
- **Bewertung:** zulässig, aber bei dem gemessenen Potenzial nicht optimal.

### 2.2 Solid-Kompression mit gzip

Alle acht Profile in einem gzip-Stream zusammenfassen.

- **Größe:** 51.326.514 B (48,95 MiB) für Windows + Linux.
- **Einsparung:** nur 1,12 MB gegenüber dem Ist.
- **Ursache:** gzip hat ein 32-KiB-Fenster. Die Profilunterschiede liegen weit außerhalb
  dieses Fensters; die große inhaltliche Ähnlichkeit wird nicht gefunden.
- **Bewertung:** technisch möglich, aber wirkungslos. Nicht empfehlenswert.

### 2.3 xz/LZMA2

xz beziehungsweise LZMA2 mit großem Wörterbuch (64–128 MiB) kann weit entfernte,
adressverschobene Übereinstimmungen finden.

Gemessen wurden drei Varianten:

| Variante | Windows + Linux | Einsparung |
|---|---:|---:|
| xz, acht Einzeldateien | 39.810.320 B (37,97 MiB) | −12,64 MB |
| xz, solid je Plattform (2 Archive) | 24.658.695 B (23,52 MiB) | −27,79 MB |
| xz, solid kombiniert (1 Archiv, 128-MiB-Wörterbuch) | 17.750.420 B (16,93 MiB) | −34,70 MB |

**Wichtige Einschränkung:** Der xz-Encoder der Go-Bibliothek `ulikunitz/xz` erreicht diese
Werte nicht. Für Windows lieferte er 17.447.124 B (16,64 MiB) statt 12.430.279 B
(11,85 MiB) mit 7-Zip. Die guten xz-Werte stammen aus dem externen 7-Zip-Encoder. Ein
reiner Go-Build mit `ulikunitz/xz` wäre also schlechter als die zstd-Variante.

- **Vorteile:** kleinste gemessene Archivgröße.
- **Nachteile:** externer Encoder (7-Zip oder xz) beim Profilbau; Dekompression mit
  128-MiB-Wörterbuch dauerte **2,29 s** und benötigte ca. **248 MiB** Heap; das ist
  Build-Zeit, aber deutlich schwerer als zstd.
- **Bewertung:** als optionale „Maximalkompression“ denkbar, nicht als Standard.

### 2.4 zstd mit großem Fenster

zstd mit 64-MiB-Fenster, Kompressionsstufe `SpeedBestCompression`, einkernig.

| Variante | Windows + Linux | Einsparung |
|---|---:|---:|
| zstd, acht Einzeldateien | 48.309.891 B (46,07 MiB) | −4,14 MB |
| zstd, solid je Plattform (2 Archive) | 31.087.506 B (29,65 MiB) | −21,36 MB |
| zstd, solid kombiniert, interleaved (1 Archiv) | 23.448.457 B (22,36 MiB) | −29,00 MB |

Die kombinierte Variante legt die Profile paarweise ab:

```text
windows/core, linux/core, windows/net, linux/net,
windows/db,   linux/db,   windows/full, linux/full
```

Dadurch kann das Linux-Profil auf das unmittelbar zuvor liegende Windows-Profil zugreifen.
Das spart gegenüber zwei getrennten Plattform-Archiven weitere **7,64 MB**.

- **Vorteile:** reines Go, sehr schnelle Dekompression, gute Größe, deterministisch,
  `klauspost/compress/zstd` ist in VBXC bereits enthalten.
- **Nachteile:** sequenzielle Dekompression bis zum gewählten Eintrag; ein monolithisches
  Archiv statt einzelner Dateien.
- **Bewertung:** bester Kompromiss aus Größe, Einfachheit und Laufzeit. **Empfohlen.**

### 2.5 Reduzierung der Profilanzahl

Denkbar wäre, nur `core` und `full` zu behalten und `net`/`db` entfallen zu lassen.

- **Größe:** `core` + `full` wären gzip-komprimiert ca. 31 MB (beide Plattformen).
- **Nachteil:** Programme mit `net` oder `db` erhielten `full` und damit ein deutlich
  größeres Standalone-Programm (ca. 31 MB roh statt 11,5–15,2 MB). Das verletzt die
  Anforderung, die vorhandene Profilfunktionalität zu erhalten.
- **Bewertung:** nicht empfehlenswert.

### 2.6 Bedarfsgerechtes Nachladen der Profile

Profile erst beim Standalone-Build herunterladen oder aus externen Dateien lesen.

- **Nachteil:** verletzt die Anforderung, dass für die Erzeugung von Standalone-Programmen
  keine externen Runtime-Dateien benötigt werden. VBXC wäre nicht mehr standalone.
- **Bewertung:** ausgeschlossen.

### 2.7 Ein Full-Profil mit Laufzeit-Gating

Nur ein `full`-Profil einbetten und Namensräume zur Laufzeit sperren.

- **Größe:** deutlich kleineres VBXC, aber jedes erzeugte Programm wäre so groß wie `full`.
- **Nachteil:** die profilabhängige Programmgröße ginge verloren; das widerspricht dem
  Zweck der Profile.
- **Bewertung:** nicht empfehlenswert.

### 2.8 Externe Kompressoren beim Profilbau

`vbxprofiles` ruft 7-Zip oder `xz` auf.

- **Vorteil:** mit 17,75 MB die kleinste gemessene Archivgröße.
- **Nachteil:** zusätzliche, plattformspezifische Entwicklerabhängigkeit; ein frischer
  Checkout müsste 7-Zip/xz installiert haben. Der bisherige Ablauf
  `go run ./cmd/vbxprofiles` wäre nicht mehr ausreichend.
- **Bewertung:** nur als optionale Zusatzvariante, nicht als Standard.

---

## 3. Messergebnisse

### 3.1 Kompressionsvergleich (gesamte Profildaten, beide Plattformen)

| Verfahren | Bytes | MiB | Einsparung gegenüber gzip-Einzeldateien |
|---|---:|---:|---:|
| gzip, 8 Einzeldateien (Ist) | 52.447.033 | 50,02 | — |
| gzip, solid kombiniert | 51.326.514 | 48,95 | 1,12 MB |
| xz, 8 Einzeldateien (7-Zip) | 39.810.320 | 37,97 | 12,64 MB |
| xz, solid je Plattform (7-Zip) | 24.658.695 | 23,52 | 27,79 MB |
| xz, solid kombiniert (7-Zip, 128 MiB) | 17.750.420 | 16,93 | 34,70 MB |
| zstd, 8 Einzeldateien | 48.309.891 | 46,07 | 4,14 MB |
| zstd, solid je Plattform | 31.087.506 | 29,65 | 21,36 MB |
| **zstd, solid kombiniert (Empfehlung)** | **23.448.457** | **22,36** | **29,00 MB** |
| xz solid, Go-Encoder (nur Windows) | 17.447.124 | 16,64 | nicht vergleichbar |

Der Go-xz-Encoder ist deutlich schwächer als 7-Zip und kommt für die empfohlene
reine Go-Lösung nicht in Frage. zstd liefert mit dem vorhandenen Go-Encoder das beste
Verhältnis aus Größe und Einfachheit.

### 3.2 Dekompression

Gemessen mit `klauspost/compress/zstd` (Streaming, einkernig), Extraktion bis zum jeweils
letzten Eintrag:

| Ziel | Zeit | Heap nach GC | Kumulierte Allokation |
|---|---:|---:|---:|
| `windows/core` | 16 ms | 26 MiB | 79 MiB |
| `linux/core` | 20 ms | 26 MiB | 78 MiB |
| `windows/net` | 31 ms | 26 MiB | 88 MiB |
| `linux/net` | 42 ms | 26 MiB | 88 MiB |
| `windows/db` | 62 ms | 26 MiB | 97 MiB |
| `linux/db` | 71 ms | 26 MiB | 97 MiB |
| `windows/full` | 100 ms | 26 MiB | 135 MiB |
| `linux/full` | 122 ms | 26 MiB | 135 MiB |

Die Extraktion ist damit auch im schlechtesten Fall für einen Build praktisch
vernachlässigbar. Ein vollständiges `DecodeAll` aller 127,7 MB dauerte 110 ms.

Zum Vergleich xz solid kombiniert mit 128-MiB-Wörterbuch: **2,29 s**, ca. **248 MiB**
Heap, 499 MiB kumulierte Allokation.

### 3.3 Binary-Größe

Für die Messung wurde ein temporärer Git-Worktree auf dem HEAD-Stand verwendet. Dort wurden
die acht gzip-Dateien durch das kombinierte zstd-Archiv ersetzt und der gzip-Leser in
`internal/standalone` durch den zstd-Leser ausgetauscht. Gebaut wurde mit
`go build -trimpath -buildvcs=false -ldflags "-s -w"`. Der Worktree wurde anschließend
entfernt; der produktive Arbeitsbaum blieb unverändert.

| Variante | Binary | MiB |
|---|---:|---:|
| HEAD mit gzip-Profilen | 83.820.544 B | 79,94 |
| HEAD mit zstd-Solid-Archiv | 54.820.864 B | 52,28 |
| **Einsparung** | **28.999.680 B** | **27,66 (34,6 %)** |

Der Größenunterschied entspricht fast genau der Differenz der eingebetteten Daten
(28.997.875 B). Der zstd-Decoder verursacht **keinen zusätzlichen Aufschlag**, weil
`github.com/klauspost/compress/zstd` in VBXC bereits über die 7z-Unterstützung
(`github.com/bodgit/sevenzip`) enthalten ist. `go list -deps ./cmd/vbxc` bestätigt das.

Projektion für die externe xz-Variante (ohne zusätzlichen Decoder-Aufschlag, da große Teile
der xz/LZMA-Dekodierung ebenfalls bereits enthalten sind):
ca. **49.123.931 B (46,85 MiB)**, mit vollem xz-Framing-Code höchstens ca. 47,2 MiB.

### 3.4 Build-Zeit und Determinismus

- zstd-Kompression des kombinierten Archivs (127,7 MB) mit `SpeedBestCompression`,
  einkernig: **5,4 s**. Das ist zusätzliche Zeit im Entwicklerwerkzeug `vbxprofiles`,
  nicht im späteren Standalone-Build.
- Zweimalige Kompression derselben Daten ergab dieselbe SHA-256-Summe
  (`f46ab639a89ba88e…` für die gruppierte Variante). Das Verfahren ist mit
  `WithEncoderConcurrency(1)` deterministisch.
- `build/profiles.sh`, `build/build.sh`, `build/test_build.sh` und `neu.sh` müssen nicht
  geändert werden; sie rufen weiterhin `vbxprofiles` auf.

### 3.5 Byte-Identität der rekonstruierten Profile

Alle acht Profile wurden aus dem kombinierten Archiv extrahiert und mit den
gzip-Originalen verglichen. Alle waren byte-identisch; die SHA-256-Summen stimmten überein:

```text
windows/core  0f4939f05b7aea30
linux/core    38a8cbd12857647a
windows/net   802af6eead3d49df
linux/net     c5d20830bac482f4
windows/db    4e4d0f0d036aa158
linux/db      31cc04fb6522e9bd
windows/full  e16fd3613284dc34
linux/full    3b390e4cfcd21f68
```

Damit ist nachgewiesen, dass die Solid-Kompression die Profilfunktionalität nicht verändert.

---

## 4. Bewertung

### 4.1 Vergleich der Ansätze

| Ansatz | Archivgröße | VBXC-Größe | Build-Zeit | Laufzeit | Abhängigkeiten | Risiko |
|---|---:|---:|---|---|---|---|
| Ist (gzip einzeln) | 50,02 MiB | ca. 80 MiB | Referenz | gzip | keine | keins |
| gzip solid | 48,95 MiB | ca. 79 MiB | +wenig | gzip | keine | gering, aber wirkungslos |
| xz solid, 7-Zip | 16,93 MiB | ca. 46,9 MiB | +externer Schritt | 2,3 s / 248 MiB | 7-Zip/xz | externes Werkzeug |
| **zstd solid, Go** | **22,36 MiB** | **52,28 MiB** | **+5,4 s** | **≤122 ms / 26 MiB** | **keine neue** | **gering** |
| nur `core` + `full` | ca. 30 MiB | ca. 59 MiB | weniger Profile | gzip | keine | Funktionsverlust |
| Full-Profil + Gating | ca. 10 MiB | ca. 39 MiB | weniger Profile | — | keine | Programmgröße leidet |
| Nachladen | 0 MiB | ca. 30 MiB | — | — | Netz/Dateien | verletzt Standalone |

### 4.2 Risiken und Nebenwirkungen der empfohlenen Lösung

| Risiko | Bewertung | Gegenmaßnahme |
|---|---|---|
| Monolithisches Archiv statt Einzeldateien | gering | Manifest mit Offset, Größe und SHA-256 je Eintrag; klare Fehlermeldung bei Beschädigung |
| Sequenzielle Dekompression | gering | ≤122 ms und 26 MiB im schlechtesten Fall; nur beim Standalone-Build |
| 64-MiB-zstd-Fenster | gering | Decoder ist bereits enthalten; Speicherbedarf gemessen |
| Reproduzierbarkeit | gering | einkerniger Encoder, keine Zeitstempel; verifiziert |
| Neue Abhängigkeit | keine | `klauspost/compress/zstd` ist bereits im Modul und in der Binary |
| Verlust der einfachen Einzeldatei-Inspektion | gering | optionales Debug-Flag in `vbxprofiles`, das rohe Profile zusätzlich ablegt |
| Fehlerhaftes Manifest/Archiv | gering | Längen- und SHA-256-Prüfung vor dem Einbetten; Abbruch mit klarer Meldung |
| Frischer Checkout ohne Profile | unverändert | bisherige Meldung „keine Runtime-Profile eingebettet“ beibehalten |

### 4.3 Wartbarkeit und Komplexität

Die Änderung ist überschaubar:

- `cmd/vbxprofiles` schreibt statt acht `.gz`-Dateien zwei Dateien
  (`runtime.zst`, `manifest.json`).
- `internal/standalone` ersetzt `ProfileBinaryPath`/`ProfileSize` durch
  manifestbasierte Funktionen und liest das Profil aus dem Archiv.
- `Select` und die Profildefinitionen bleiben unverändert.
- Die Build-Skripte bleiben unverändert.
- Die Profil-Assets bleiben gitignoriert.

Die zusätzliche Logik ist geringer als bei einer Delta- oder Patch-Lösung und nutzt eine
bereits vorhandene Bibliothek.

---

## 5. Empfehlung

### 5.1 Empfohlene Lösung

**Ja, die eingebetteten Profile sollten auf ein solid-komprimiertes zstd-Archiv mit
Manifest umgestellt werden.** Die Lösung erfüllt alle verbindlichen Anforderungen:

- VBXC bleibt standalone ausführbar.
- Windows und Linux bleiben verfügbar; Cross-Builds bleiben möglich.
- Für die Erzeugung von Standalone-Programmen werden keine externen Runtime-Dateien
  benötigt.
- Die Profil- und Compilerfunktionalität bleibt vollständig erhalten; alle acht Profile
  werden byte-identisch rekonstruiert.
- Keine neue Abhängigkeit, kein zusätzlicher Decoder-Größenaufschlag.
- Gemessene Einsparung: **27,66 MiB (34,6 %)**, VBXC von ca. 80 MiB auf **52,28 MiB**.

Die Umsetzung sollte in einem separaten Auftrag erfolgen.

### 5.2 Umsetzungsentwurf

**Archiv**

- Eine Datei `cmd/vbxc/profiles/runtime.zst` enthält alle Profile als einen
  zstd-Stream mit 64-MiB-Fenster, `SpeedBestCompression`, einkernig.
- Reihenfolge (interleaved):
  `windows/core`, `linux/core`, `windows/net`, `linux/net`, `windows/db`, `linux/db`,
  `windows/full`, `linux/full`.
- Eine Datei `cmd/vbxc/profiles/manifest.json` beschreibt das Archiv:

```json
{
  "format": 1,
  "compression": "zstd",
  "window": 67108864,
  "entries": [
    {"target": "windows", "profile": "core", "offset": 0, "size": 6415872, "sha256": "..."},
    {"target": "linux",   "profile": "core", "offset": 6415872, "size": 6201504, "sha256": "..."}
  ]
}
```

**Extraktion**

1. Manifest lesen und Eintrag für Ziel und Profil suchen.
2. Archiv öffnen, bis `offset` streamen und verwerfen.
3. Genau `size` Bytes lesen.
4. Länge und SHA-256 prüfen; bei Abweichung mit klarer Meldung abbrechen.
5. Die Bytes wie bisher an `vbxapp.Append` übergeben.

**Betroffene Dateien**

| Datei | Änderung |
|---|---|
| `cmd/vbxprofiles/main.go` | Profile roh bauen, in Manifest-Reihenfolge zusammenführen, zstd-komprimieren, Manifest schreiben; keine `.gz`-Dateien mehr |
| `internal/standalone/profiles.go` | `ProfileBinaryPath`/`ProfileSize` durch manifestbasierte Größen- und Lesefunktionen ersetzen |
| `internal/standalone/build.go` | Profil über die neue Archivfunktion lesen statt `fs.ReadFile` + `gunzip` |
| `internal/standalone/build_test.go` | Fixture-Prüfung auf das Archiv umstellen |
| `cmd/vbxc/profiles/README.md` | neuen Aufbau dokumentieren |
| `docs/VBXC.md` | „gzip-komprimiert“ durch „solid-komprimiertes zstd-Archiv“ ersetzen, sobald umgesetzt |

`cmd/vbxc/profiles.go`, `build/profiles.sh`, `build/build.sh`, `build/test_build.sh` und
`neu.sh` bleiben unverändert.

### 5.3 Abnahmekriterien für die spätere Umsetzung

1. Alle acht Profile werden byte-identisch zu den bisherigen gzip-Profilen rekonstruiert
   (SHA-256-Vergleich).
2. `Select` wählt weiterhin das kleinste passende Profil.
3. Standalone-Builds für `core`, `net`, `db` und `full` funktionieren auf Windows und Linux
   und bestehen die vorhandenen Laufzeittests.
4. Ein frischer Checkout ohne Archiv baut VBXC weiterhin und meldet beim Standalone-Build
   klar, dass Profile fehlen.
5. Ein beschädigtes Archiv oder ein Manifest mit falscher Größe/Prüfsumme führt zu einer
   klaren Fehlermeldung, nicht zu einem stillen Fehlbuild.
6. Die Archiv-Erzeugung ist deterministisch (zweimaliger Lauf, gleiche SHA-256).
7. Die VBXC-Binary liegt mit `-s -w` bei ca. 52 MiB; die eingebetteten Daten bei ca.
   22,4 MiB.
8. `go build ./...`, `go test ./...` und die Cross-Builds für Windows und Linux bleiben
   erfolgreich.

### 5.4 Nicht empfohlene Varianten

- **gzip solid:** wirkungslos (32-KiB-Fenster).
- **xz mit externem 7-Zip/xz:** kleinste Größe, aber externe Entwicklerabhängigkeit und
  deutlich höherer Dekompressionsaufwand. Nur als optionale Zusatzvariante sinnvoll.
- **Reduzierung der Profilanzahl:** verletzt die Profilfunktionalität.
- **Full-Profil mit Laufzeit-Gating:** verschlechtert die Größe der erzeugten Programme.
- **Nachladen der Profile:** verletzt die Standalone-Anforderung.

---

## 6. Prüfnachweis

Die Untersuchung wurde ohne Änderung am produktiven Compiler, an der Runtime oder am
bestehenden Build-Prozess durchgeführt. Verwendete Messmethoden:

- **Bestandsgrößen:** direkte Dateigrößen der vorhandenen `.gz`-Profile und der
  gzip-dekomprimierten Rohdaten.
- **CDC-Vergleich:** Gear-Hash-basiertes Content-Defined Chunking, 4 KiB Minimum,
  64 KiB Maximum, ca. 8 KiB Durchschnitt, SHA-256 je Block.
- **gzip/lzma-Vergleiche:** Python `gzip`/`lzma` (Preset 9) für Einzeldateien und
  kombinierte Ströme.
- **xz/LZMA2-Vergleiche:** 7-Zip 26.06, `-mx=9`, 64/128 MiB Wörterbuch.
- **zstd-Vergleiche:** `github.com/klauspost/compress/zstd v1.20.5`,
  `SpeedBestCompression`, 64-MiB-Fenster, `WithEncoderConcurrency(1)`.
- **Dekompression:** dieselbe Bibliothek, Streaming-Extraktion bis zum jeweils letzten
  Eintrag, Messung mit `time.Since` und `runtime.MemStats`.
- **Binary-Größe:** temporärer Git-Worktree auf HEAD, gzip-Dateien durch das Archiv ersetzt,
  gzip-Leser durch zstd ersetzt, Build mit `-trimpath -buildvcs=false -ldflags "-s -w"`.
  Der Worktree und alle temporären Testdateien wurden anschließend entfernt.
- **Byte-Identität:** SHA-256-Vergleich aller acht extrahierten Profile mit den
  gzip-Originalen.
- **Determinismus:** zweimalige Kompression derselben Daten, Vergleich der SHA-256-Summe.

Die temporären Analyse- und Testdateien lagen außerhalb des Repositories beziehungsweise
wurden nach der Messung entfernt. Im Arbeitsbaum sind keine Änderungen aus dieser
Untersuchung verblieben.

---

## 7. Abgrenzung

Dieser Bericht ist ein Prüfbericht. Es wurden keine Änderungen an `cmd/vbxprofiles`,
`cmd/vbxc`, `internal/standalone`, den Build-Skripten oder den Runtime-Profilen
vorgenommen. Eine Umsetzung der empfohlenen Lösung benötigt einen separaten Auftrag und
eine ausdrückliche Entscheidung.

Ebenfalls nicht Teil dieser Untersuchung:

- Änderungen an der Profilzusammensetzung oder den Namensraumgruppen.
- Änderungen am Maschinencode- oder Containerformat (`VBXAPP01`).
- Eine Bewertung von UPX oder anderen Executable-Packern.
- Eine Änderung der Standalone-Laufzeit `cmd/vbxapp`.
