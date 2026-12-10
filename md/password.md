# 🔐 password.* – Passwort-Hashing mit Argon2id

Das Modul `password` stellt die sichere Verarbeitung von Passwörtern bereit.
Es ist ein optionales Modul und wird mit `#use password` aktiviert.

Das Modul enthält **keine** Benutzerverwaltung und keine Login-Funktion. Es
liefert ausschließlich Bausteine für das Hashen, Prüfen und Aktualisieren von
Passwort-Hashes.

---

## Sicherheitsstandard

Für neue Anwendungen gilt:

- **Verfahren:** Argon2id (RFC 9106), PHC-kodiert.
- **Salt:** 16 zufällige Bytes pro Passwort aus `crypto/rand`.
- **Hash:** 32 Bytes.
- **Standardparameter:** 64 MiB Speicher, 3 Iterationen, Parallelität 4.
- **Verifikation:** zeitkonstanter Vergleich mit `crypto/subtle`.
- **Aktualisierung:** `password.NeedsRehash` erkennt schwächere gespeicherte
  Parameter; nach erfolgreicher Anmeldung kann ein neuer Hash erzeugt werden.
- **Keine eigene Kryptografie:** verwendet `golang.org/x/crypto/argon2`.
- **Keine reversible Verschlüsselung** als Ersatz für Passwort-Hashing.
- Passwörter niemals im Klartext speichern, protokollieren oder über URLs
  übertragen.

Die Parameter können pro Aufruf erhöht werden. Gespeicherte Hashes mit
älteren, schwächeren Parametern bleiben prüfbar.

| Parameter | Standard | Erlaubter Bereich |
|---|---|---|
| Speicher | `65536` KiB (64 MiB) | `8192` bis `1048576` KiB |
| Iterationen | `3` | `1` bis `10` |
| Parallelität | `4` | `1` bis `64` |

---

## Bestandsaufnahme (Stand vor Einführung des Moduls)

| Bereich | Vorhanden | Bewertung |
|---|---|---|
| Passwort-Hashing | keine Funktion | Lücke für sichere Anwendungen |
| Passwort-Eingabe | global `Password([prompt])` | liest ohne Echo, führt aber kein Hashing durch |
| Allgemeine Hashes | `MD5`, `SHA1`, `SHA256`, `SHA512` | Für Passwörter ungeeignet: schnell und ohne Salt |
| Kryptografie-Bibliotheken | Go-Standardbibliothek, `golang.org/x/crypto` | Argon2id bereits verfügbar, keine neue Abhängigkeit nötig |
| Sichere Zufallszahl | intern `crypto/rand` (Sessions, ACME, Zertifikate, SSH, sicheres Löschen) | keine allgemeine öffentliche Funktion; `Int` ist `math/rand` und nicht für Geheimnisse geeignet |
| Zugangsdaten | `db.ChangePassword` für SQLCipher; SSH/SFTP/SMTP/Keystore nehmen Passwörter pro Aufruf entgegen | keine zentrale Speicherung; Geheimnisse gehören in geschützte Konfiguration |
| Websocket OBS | SHA-256-Challenge | kein Passwort-Speicherverfahren |

### Bereits vorhandene Kryptografie-APIs

- Globale Hashfunktionen: `MD5`, `SHA1`, `SHA256`, `SHA512`
- Passwort-Eingabe: `Password([prompt])` (ohne Echo)
- Base64: `EncodeBase64`, `DecodeBase64`
- Datenbank: `db.ChangePassword` für verschlüsselte SQLite-Datenbanken
- Keystore: `keystore.*` für Java-Keystores
- Transport: `ssh.*`, `sftp.*`, `smtp.*`, `cert.*`, `acme.*`

Die globalen Hashfunktionen bleiben für Prüfsummen und Signaturen verfügbar,
sind aber **kein** Passwort-Hashverfahren.

---

## password.Hash(password [, memoryKiB, iterations, parallelism])
- **Konkret:**
  Erzeugt einen Argon2id-Hash mit individuellem Zufalls-Salt.
  Rückgabe ist ein PHC-String der Form
  `$argon2id$v=19$m=65536,t=3,p=4$<salt>$<hash>`.
- **Parameter:**
  - `password`: `StrVal`. Das zu hashende Passwort.
  - `memoryKiB`: Optional. `NumVal`. Speicher in KiB. Standard `65536`.
  - `iterations`: Optional. `NumVal`. Anzahl der Durchläufe. Standard `3`.
  - `parallelism`: Optional. `NumVal`. Grad der Parallelität. Standard `4`.
- **Rückgabe:**
  `StrVal` mit dem PHC-Hash, `ErrorVal` bei ungültigen Parametern.

---

## password.Verify(password, encodedHash)
- **Konkret:**
  Prüft ein Passwort gegen einen gespeicherten Argon2id-Hash.
  Der Vergleich erfolgt zeitkonstant.
- **Parameter:**
  - `password`: `StrVal`. Zu prüfendes Passwort.
  - `encodedHash`: `StrVal`. Gespeicherter PHC-Hash.
- **Rückgabe:**
  `BoolVal`: `True` bei Übereinstimmung, `False` bei falschem Passwort.
  Ein fehlerhaftes oder nicht unterstütztes Hash-Format ist ein `ErrorVal`.

---

## password.NeedsRehash(encodedHash [, memoryKiB, iterations, parallelism])
- **Konkret:**
  Vergleicht die gespeicherten Parameter mit den Zielparametern.
  Liefert `True`, wenn der Hash schwächer ist und aktualisiert werden sollte.
- **Parameter:**
  - `encodedHash`: `StrVal`. Gespeicherter PHC-Hash.
  - `memoryKiB`, `iterations`, `parallelism`: Optional. Zielparameter wie bei
    `password.Hash`.
- **Rückgabe:**
  `BoolVal`, `ErrorVal` bei ungültigem Hash.

---

## password.Params(encodedHash)
- **Konkret:**
  Liest Verfahren, Version und Rechenparameter aus einem PHC-Hash.
- **Parameter:**
  - `encodedHash`: `StrVal`. Gespeicherter PHC-Hash.
- **Rückgabe:**
  `Map` mit den Schlüsseln `algorithm`, `version`, `memory`, `iterations`,
  `parallelism`, `saltLength` und `hashLength`.

---

## Beispiel

```vbx
#use password

' Beim Anlegen eines Kontos: Hash speichern, niemals das Passwort.
Dim hash = password.Hash(passwort)
If IsError(hash) Then
    ' Fehler behandeln, keine Details an den Browser geben
End If

' Bei der Anmeldung: nur den Hash vergleichen.
If password.Verify(eingabe, gespeicherterHash) Then
    ' Anmeldung erfolgreich
End If

' Nach erfolgreicher Anmeldung veraltete Parameter aktualisieren.
If password.NeedsRehash(gespeicherterHash) Then
    gespeicherterHash = password.Hash(eingabe)
End If
```

`IsError` prüft einen Fehlerwert; `ErrorText` liefert die Meldung. In VBX wird
ein `ErrorVal` je nach Aufrufkontext als Laufzeitfehler behandelt. Entscheidend
ist, dass Fehlermeldungen keine Passwörter oder Hashes enthalten.

---

## Sichere Verwendung in VBXW

- Passwörter nur per `POST` über HTTPS übertragen, niemals in der URL.
- Zugangsdaten, Passwort-Hashes und Geheimnisse nicht in öffentlich
  erreichbaren Verzeichnissen, im Quellcode oder in öffentlichen
  Konfigurationsdateien ablegen; geschützte Konfigurationsquellen verwenden.
- Nur den PHC-Hash speichern, nicht das Passwort und keine reversible
  Verschlüsselung.
- Passwort-Hashes nicht in HTML, Logs oder Fehlermeldungen ausgeben.
- Für Formulare `web.Form*` und die zentrale CSRF-Prüfung verwenden.
- Fehlermeldungen bei der Anmeldung einheitlich halten und nicht verraten, ob
  ein Konto existiert.
- Nach erfolgreicher Anmeldung die Session-ID erneuern.
- Wiederholte Fehlversuche begrenzen und kontrolliert verzögern.

Eine vollständige Login-Funktion ist nicht Bestandteil des Moduls.

---

## Anforderungen an zukünftige Login-Funktionen

- Begrenzung fehlgeschlagener Anmeldeversuche pro Konto und pro Quelle.
- Kontrollierte Verzögerung statt dauerhafter Sperre ohne Wiederherstellung.
- Einheitliche Fehlermeldung für unbekanntes Konto und falsches Passwort.
- Sichere Session-Verwaltung mit Erneuerung der Session-ID nach der Anmeldung.
- Keine Zugangsdaten in Protokollen, Fehlerseiten oder Query-Strings.
- Nur passwortgeschützte Konten mit minimalen Datenbankrechten verwenden.
