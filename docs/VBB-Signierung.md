# VBB – Signierung und Verifikation

## 1. Zweck

VBXC signiert erzeugte VBB-Dateien für die Ausführung durch VBXD.
VBXD prüft die Signatur vor der Ausführung und stellt sicher, dass die Datei
unverändert ist und von einem vertrauenswürdigen Herausgeber stammt.

Damit wird eine durchgängige Vertrauenskette zwischen Erstellung und Ausführung
geschaffen, die verhindert, dass manipulierte oder nicht autorisierte
Programmdateien ausgeführt werden.

**Abgrenzung zu VBXR:** Signiert werden ausschließlich Dienstprogramme für
VBXD. Interaktive Programme laufen unter VBXR, das weder Signatur noch
Signaturprüfung benötigt und unsigniert bleibt.

## 2. Signaturverzeichnis

Genau eine Signieridentität; beim Bauen an einem festen Ort, beim Prüfen an
einem von zwei klar festgelegten Orten.

| Datei | Inhalt | Rechte |
|---|---|---|
| `id_sig` | privater ML-DSA-65-Schlüssel (Base64) | nur Eigentümer |
| `id_sig.pub` | öffentlicher Schlüssel (Base64, 1952 Bytes) | lesbar |

**Build-Seite (VBXC):** `keygen` und das Signieren verwenden dieses
Verzeichnis:

1. Umgebungsvariable `VBX_SIGN_DIR`.
2. Sonst das Benutzerverzeichnis unter `.sign`
   (Windows: `%USERPROFILE%\.sign`, Linux/macOS: `~/.sign`). Das Verzeichnis
   wird bei `keygen` bei Bedarf angelegt. Eine Ablage unter
   `%APPDATA%\Roaming\vbx\sign` erfolgt nicht.

**Prüfseite (VBXD):** Für die Signaturprüfung gelten ausschließlich:

1. Umgebungsvariable `VBX_SIGN_DIR`.
2. Sonst das Verzeichnis der ausführbaren VBXD-Datei (`vbxd.exe` bzw. `vbxd`).

Es gibt **keinen** Rückfall auf ein Benutzerprofil (weder `~/.sign` noch
`%APPDATA%\vbx\sign`), keinen benutzerabhängigen Fallback und keinen weiteren
Suchpfad. Ist `VBX_SIGN_DIR` gesetzt, aber ohne gültigen Schlüssel, wird nicht
ersatzweise im EXE-Verzeichnis gesucht.

Der private Schlüssel wird **unverschlüsselt** gespeichert und ist über die
Dateirechte des Benutzerverzeichnisses geschützt. Es gibt keine Passphrase und
keine Passwortangabe auf der Kommandozeile.

### Identität erzeugen

```powershell
vbxc keygen
```

Erzeugt `id_sig` und `id_sig.pub` im Signaturverzeichnis und gibt den
Herausgeber-Fingerabdruck aus. Eine vorhandene Identität wird nicht
überschrieben; zum Neuanlegen muss `id_sig` vorher bewusst entfernt werden.

## 3. VBXC – Signierung

```powershell
vbxc build windows|linux programm.vb
```

- Jedes Dienstprogramm (OnStart/OnStop bzw. `-service`) wird **automatisch**
  mit ML-DSA-65 signiert. Einen optionalen `-sign`-Parameter gibt es nicht
  mehr; er wird mit einem Hinweis abgelehnt.
- Die Signatur liegt als abgetrennte Datei `<programm>.vbb.sig` daneben
  (Base64, Zeile am Ende).
- Der private Schlüssel wird aus dem Signaturverzeichnis der Build-Seite
  geladen.
- Fehlt die Identität oder schlägt das Signieren fehl, bricht der Build mit
  Fehler ab; die erzeugte `.vbb` und eine eventuell vorhandene `.sig` werden
  entfernt. Eine unsignierte Dienst-VBB kann nicht mehr versehentlich
  entstehen.
- Interaktive Programme für VBXR werden nicht signiert.
- Die früheren Optionen `-signkey` und `-signpass` werden mit einem
  Hinweis auf `vbxc keygen` abgelehnt.

**Signierungsinfrastruktur:**
- ML-DSA-65 nach FIPS 204 (circl `mldsa65`, identisch zum `pqc`-Plugin).
- Signaturformat: Base64(ML-DSA-65(SHA-256(Datei), nil)), 3309 Bytes.
- Private Key: 4032 Bytes (oder 32-Byte-Seed), Public Key: 1952 Bytes.
- Keine neue Kryptografie, keine neuen Schlüssel- oder Signaturformate.
  `vbbsign` bildet die Funktionen des `pqc`-Plugins formatgleich in Go ab,
  weil Plugin-Builtins aus VBXC nicht aufrufbar sind.

## 4. Bereitstellung für VBXD

Auf dem Server wird ausschließlich `id_sig.pub` benötigt:

- `id_sig.pub` aus dem Signaturverzeichnis der Build-Maschine auf den Server
  übertragen (z. B. per SCP oder verschlüsseltem Transport).
- Entweder neben die VBXD-Binary legen (Verzeichnis der ausführbaren Datei)
  oder ein Verzeichnis über `VBX_SIGN_DIR` festlegen. Bei einem Dienst unter
  `LocalSystem` wird `VBX_SIGN_DIR` bei der Installation aus der Umgebung in
  die Dienstkonfiguration übernommen, z. B. `C:\ProgramData\vbx\sign`.
- Die Datei gegen unbefugten Austausch schützen (nur Administratoren und
  `SYSTEM` schreibend; Lesen für das Dienstkonto).

Ein benutzerabhängiges Profil wird von VBXD **nicht** verwendet – weder
`~/.sign` noch `%APPDATA%\vbx\sign`. Damit funktioniert der Dienst unter
`LocalSystem`, ohne Schlüssel in ein Benutzerprofil zu kopieren.

Der private Schlüssel verlässt die Build-Maschine nicht.

## 5. VBXD – Verifikation

VBXD ermittelt die Vertrauensanker über `Config.TrustedKeySource()`:

- Ist `signing.trusted_keys` nicht gesetzt, gelten ausschließlich
  `VBX_SIGN_DIR` bzw. das EXE-Verzeichnis (`vbbsign.LocatePublicKey`).
- Ist das Feld ausdrücklich gesetzt, gelten ausschließlich die dort genannten
  Einträge (Ordner oder Dateipfad mit `id_sig.pub`).
- Eine ausdrücklich **leere** Liste ist ein Fehler: Die Prüfung lässt sich
  nicht über die Konfiguration abschalten.

Vor jeder Ausführung prüft `Runtime.load` die Signatur:

```go
publisher, err := r.verifyProgram(data)
if err != nil { return err }
r.log.Infof("Signatur geprüft: Herausgeber %s (Fingerabdruck %s)", publisher.Name, publisher.Fingerprint)

chunk, prog, err := jit.LoadRunFile(bytes.NewReader(data))
```

`verifyProgram`:
1. Ermittelt die Vertrauensanker (`TrustedKeySource`/`TrustedKeyEntries`).
2. Lädt die Herausgeber (`LoadTrustedPublishers`).
3. Ruft `VerifyBytes(program, data, publishers)` auf – geprüft werden genau
   die Bytes, die anschließend geladen werden.
4. Bei fehlendem/ungültigem Signaturschlüssel:
   - `ErrSignatureMissing` (keine Signaturdatei),
   - `ErrSignatureCorrupt` (beschädigte Signatur),
   - `ErrPublisherUntrusted` (Signatur passt nicht zu einem
     vertrauenswürdigen Herausgeber).

**Kein Umgehen:**
- Es gibt weder eine Konfigurationsoption noch einen alternativen Startweg,
  der die Prüfung überspringt.
- Ohne gültigen öffentlichen Schlüssel startet VBXD nicht (`id_sig.pub` muss
  1952 Bytes lang sein).
- Eine VBB kann die Prüfung nicht durch Anweisungen in ihrem Inhalt
  beeinflussen; es wird kein Programmcode vor der Prüfung ausgeführt.

## 6. Fehlerbehandlung

| Fall | Verhalten |
|---|---|
| keine Signieridentität | Build bricht ab, Hinweis auf `vbxc keygen` |
| privater Schlüssel nicht ladbar | Build bricht ab |
| Signierung schlägt fehl | Build bricht ab, `.vbb`/`.sig` werden entfernt |
| öffentlicher Schlüssel fehlt oder ist ungültig | VBXD startet nicht; frühe Meldung mit Quelle, Verzeichnis und erwarteter Datei |
| `VBX_SIGN_DIR` gesetzt, Schlüssel fehlt | VBXD startet nicht; kein EXE-Fallback |
| Signaturdatei fehlt | VBXD verweigert die Ausführung (`ErrSignatureMissing`) |
| Signatur ungültig | VBXD verweigert die Ausführung (`ErrPublisherUntrusted`/`ErrSignatureCorrupt`) |
| Herausgeber nicht vertrauenswürdig | VBXD verweigert die Ausführung (`ErrPublisherUntrusted`) |
| VBB nach Signierung verändert | VBXD verweigert die Ausführung (`ErrPublisherUntrusted`) |

## 7. Tests

- `vbbsign/vbbsign_test.go` – Identitätserzeugung (unverschlüsselt, ohne
  Passwortdatei, kein Überschreiben), Signieren/Prüfen, Manipulation,
  fremder Herausgeber, fehlende/beschädigte Signatur, Standardort `~/.sign`
  inklusive automatischer Anlage, `LocatePublicKey` mit `VBX_SIGN_DIR` und
  EXE-Verzeichnis.
- `vbxd/signing_test.go` – Pflichtprüfung, Schlüssel in `VBX_SIGN_DIR` und
  neben der EXE, kein Rückfall bei gesetztem `VBX_SIGN_DIR`, nicht lesbarer
  und ungültiger Schlüssel, Manipulationsfälle, VBXR bleibt unverändert.
- `vbxd/startup_test.go` – frühe Fehlerprotokollierung: fehlende/beschädigte
  Konfiguration, fehlender Signaturschlüssel mit Quelle, fehlerhafter
  Log-Level, nicht anlegbare Logdatei.
- `cmd/vbxc/main_test.go` – `vbxc keygen`, automatische Signierung von
  Dienstprogrammen, unsignierte interaktive Programme, Ablehnung von `-sign`,
  `-signkey` und `-signpass`.
