# VBXD

VBXD ist die Dienstruntime für VBX. Sie führt speziell für den Dienstbetrieb
erstellte `.vbb`-Programme als Windows-Dienst (Service Control Manager) oder
unter Linux als systemd-Dienst aus.

Im Gegensatz zu VBXR übernimmt VBXD nicht nur die Ausführung eines Programms,
sondern auch dessen Einbindung in den Dienstlebenszyklus.

## 1. Aufgaben von VBXD

VBXD übernimmt:

- Ausführung von speziell für VBXD erstellten `.vbb`-Dateien
- Einbindung in den Windows Service Control Manager beziehungsweise systemd
- Verwaltung des Dienstlebenszyklus
- Aufruf der verpflichtenden Einstiegspunkte `OnStart` und `OnStop`
- Timer- und Ereignissteuerung
- HTTP-API für den Dienst
- Protokollierung in Datei, Konsole und Windows-Ereignisprotokoll
- Schutz vor wiederholten Fehlstarts (Windows)

## 2. Dienstprogramm und VBB-Dateien

Ein Dienstprogramm wird beim Kompilieren für den Dienstbetrieb gekennzeichnet.
Das geschieht automatisch, sobald das Programm `OnStart` und `OnStop`
definiert:

```text
vbxc build windows MeinDienst.vb -o MeinDienst.vbb
vbxc build linux   MeinDienst.vb -o MeinDienst.vbb
```

`-service` erzwingt den Dienstmodus ausdrücklich, `-interactive` erzwingt ein
interaktives Programm für VBXR. Ohne diese Angaben entscheidet VBXC anhand der
Lebenszyklusprozeduren: beide vorhanden → Dienst, keine vorhanden →
interaktiv. Ein Programm mit nur einer der beiden Prozeduren wird abgelehnt.

VBXD prüft vor der Ausführung:

1. ob die Datei im Modus `service` kompiliert wurde,
2. ob `OnStart` und `OnStop` vorhanden sind.

Eine interaktive `.vbb` wird von VBXD abgelehnt. Umgekehrt verweigert VBXR die
Ausführung einer Dienst-`.vbb`. Ältere Dateien ohne Modusangabe gelten als
interaktiv und müssen für den Dienstbetrieb neu gebaut werden.

Es wird keine separate Runtime-EXE für jedes einzelne Skript benötigt. VBXD ist
die gemeinsame Runtime für mehrere Dienstprogramme.

## 3. Dienstlebenszyklus

Ein VBXD-Programm muss die beiden Einstiegspunkte `OnStart` und `OnStop`
definieren. Beide sind verpflichtend; fehlt einer, wird das Programm nicht
ausgeführt und der Start gilt als fehlgeschlagen.

| Ereignis | Verpflichtung | Funktion |
|---|---|---|
| `OnStart` | Verpflichtend | Initialisierung und Start der programminternen Abläufe |
| `OnStop` | Verpflichtend | Kontrollierte Beendigung und Freigabe von Ressourcen |
| `OnShutdown` | Optional | Reaktion auf das Herunterfahren des Betriebssystems |
| `OnPause` | Optional | Reaktion auf das Pausieren des Dienstes |
| `OnContinue` | Optional | Reaktion auf das Fortsetzen des Dienstes |

Der Dienst meldet den Start erst als erfolgreich, wenn `OnStart` ohne Fehler
zurückgekehrt ist. Beim Beenden wird zuerst die API gestoppt, danach werden
keine neuen Timer mehr ausgelöst. Es folgen `OnShutdown` (nur beim
Systemshutdown) und `OnStop`. Laufende Timer-Rückrufe werden anschließend bis
zum verbleibenden `shutdown_timeout` abgewartet. Alle Aufrufe sind durch
`shutdown_timeout` begrenzt.

## 4. Konfiguration

Die Dienstkonfiguration liegt in einer externen JSON-Datei. Relative Pfade für
`program` und `log.file` werden relativ zum Verzeichnis der JSON-Datei
aufgelöst. Die JSON-Datei wird bei der Installation weder kopiert noch
verändert.

```json
{
  "name": "DemoDienst",
  "display_name": "VBXD Demo-Dienst",
  "description": "Beispieldienst mit Timer und HTTP-API",

  "program": "DemoDienst.vbb",

  "shutdown_timeout": 10000,

  "service": {
    "start_type": "automatic",
    "account": "LocalSystem"
  },

  "log": {
    "level": "info",
    "file": "logs/DemoDienst.log",
    "console": false,
    "eventlog": true,
    "max_file_size": 10485760,
    "max_files": 10
  },

  "api": {
    "enabled": true,
    "bind": "127.0.0.1:8080",
    "authentication": {
      "enabled": true,
      "type": "bearer",
      "sec": true,
      "api_key": "HKCU\\Software\\VBX\\Services\\DemoDienst\\ApiKey"
    }
  }
}
```

| Feld | Bedeutung |
|---|---|
| `name` | Technischer Dienstname |
| `display_name` | Anzeigename des Dienstes |
| `description` | Dienstbeschreibung |
| `program` | Pfad zur auszuführenden `.vbb`-Datei |
| `shutdown_timeout` | Maximale Beendigungszeit in Millisekunden |
| `service` | Installationsvorgaben für den Betriebssystemdienst |
| `log` | Protokollierung |
| `api` | HTTP-API |

`log.max_file_size` ist die Rotationsgröße in Bytes, `log.max_files` die Anzahl
aufbewahrter Dateien. `log.max_size_mb` wird aus Kompatibilitätsgründen weiter
akzeptiert. `log.eventlog` aktiviert die Windows-Ereignisprotokollierung
(Abschnitt 9.1).

### 4.1 Installationsvorgaben

`service.start_type` (`automatic`, `manual`, `disabled`) und `service.account`
gelten ausschließlich bei der erstmaligen Installation. Danach sind die
Einstellungen in der Windows-Dienstverwaltung maßgeblich. Ein Passwort wird nie
in der JSON gespeichert; es wird ausschließlich über die Windows-
Dienstverwaltung hinterlegt.

## 5. Kommandozeile

```text
vbxd run <programm.vbb> [--config <datei>] [--name <name>]
                        [--log-level <stufe>] [--log-file <pfad>] [--console]
vbxd service install <konfiguration.json> [--exe <pfad>]
vbxd service uninstall <name> [--purge]
vbxd service start|stop|status|pause|continue <name>
vbxd service failguard <name>
vbxd service eventlog
vbxd apikey approve <konfiguration.json>
vbxd apikey status <konfiguration.json>
```

`vbxd service install` übernimmt Starttyp und Dienstkonto aus der JSON und
hinterlegt den vollständigen Pfad der JSON-Datei in der Dienstkommandozeile.
Damit findet Windows die Konfiguration unabhängig vom Arbeitsverzeichnis.

Unter Linux schreibt `service install` eine systemd-Unit. `pause`/`continue`
werden von systemd nicht unterstützt.

## 6. Dienstkonto und geschützte Schlüsselablage

Die Sicherheit der API-Schlüsselverwaltung hängt von der tatsächlichen
Windows-Prozessidentität ab. Die Angabe `service.account` in der JSON ist nur
eine Installationsvorgabe und kein Nachweis für die laufende Identität.

Bei `api.authentication.sec: true` wird der Schlüssel mit Windows DPAPI im
Modus `CurrentUser` verschlüsselt. `LocalSystem`, `LocalService` und
`NetworkService` sind dafür nicht zulässig:

| Kontoart | Installation | Initialisierung und Dauerbetrieb bei `sec: true` |
|---|---|---|
| Lokales Benutzerkonto | Zulässig | Zulässig |
| Domänenbenutzerkonto | Zulässig | Zulässig |
| LocalSystem / LocalService / NetworkService | Zulässig | Nicht zulässig |

gMSA-Konten werden derzeit nicht unterstützt.

### 6.1 Ablauf der Initialisierung

1. Dienst mit `vbxd service install <konfiguration.json>` anlegen.
2. Dienstkonto bei Bedarf in der Windows-Dienstverwaltung ändern.
3. Initialisierung ausdrücklich freigeben:

   ```text
   vbxd apikey approve <konfiguration.json>
   ```

4. Klartextschlüssel in die Übergabedatei legen. Ohne eigene Angabe ist das
   `api-key.txt` im Verzeichnis der JSON-Datei; über
   `api.authentication.handover_file` lässt sich ein anderer Pfad setzen.
5. Dienst starten. VBXD prüft Prozess-SID und Dienstkonto, verschlüsselt den
   Schlüssel, prüft die Entschlüsselung und setzt den Status auf `Completed`.
   Die Übergabedatei wird anschließend gelöscht.

Die Freigabe ist einmalig. Ein normaler Dienststart löst die Verschlüsselung
nie selbst aus. Nach einem Fehler bleibt der Status `Pending`, die
Übergabedatei bleibt erhalten und ein Administrator muss erneut freigeben.

Der Status lässt sich ohne Preisgabe des Schlüssels abfragen:

```text
vbxd apikey status <konfiguration.json>
```

Nach einem Kontowechsel stimmt die gespeicherte SID nicht mehr mit der
Prozess-SID überein. VBXD verweigert dann den Start, ohne den Schlüssel
automatisch neu zu verschlüsseln.

Bei `sec: false` wird der Schlüssel aus der unter `api_key` angegebenen Datei
gelesen. Diese Variante bietet nicht denselben Schutz wie DPAPI.

## 7. API-Zugriffsschutz

- Standard-Bind ist `127.0.0.1`.
- `api.authentication.enabled` aktiviert die Prüfung über `X-API-Key` oder
  `Authorization: Bearer <schlüssel>`.
- Schreibende Methoden (`POST`, `PUT`, `PATCH`, `DELETE`) benötigen einen
  gültigen Token. `GET`, `HEAD` und `OPTIONS` sind standardmäßig anonym;
  einzelne Routen lassen sich mit `api.Route(..., true)` ausdrücklich
  schützen. Ein mitgesendeter ungültiger Token wird immer mit `401` abgelehnt.
- Optional kann die VBB `OnAccess(ip)` definieren. VBXD ruft die Funktion für
  jede eingehende Anfrage auf; `False` oder ein Fehler wird mit `403`
  abgewiesen. Fehlt die Funktion, gibt es keine zusätzliche IP-Einschränkung.
  `api.IPMatch` unterstützt dabei einzelne Adressen und CIDR-Netze (IPv4/IPv6).
- `allowed_methods` begrenzt die erlaubten HTTP-Methoden.
- Nur ausdrücklich über `api.Route` registrierte Pfade werden bedient; alle
  anderen Anfragen enden mit `404`.
- Die API läuft unter dem Konto des VBXD-Dienstes und erweitert dessen
  Berechtigungen nicht.
- `tls_cert` und `tls_key` aktivieren HTTPS.
- `max_body_bytes` begrenzt eingehende Anfragen.

## 8. Fehlstartschutz

Für Windows-Dienste mit Starttyp `Automatisch` zählt VBXD aufeinanderfolgende
erfolglose Starts. Nach fünf Fehlstarts wird der Windows-Starttyp von
`Automatisch` auf `Manuell` gesetzt, der Dienst bleibt gestoppt und der Vorgang
wird im Ereignisprotokoll festgehalten. Ein erfolgreicher Start setzt den Zähler
zurück.

Der Dienstprozess versucht die Änderung selbst; fehlen ihm die Rechte, wird ein
kritischer Eintrag geschrieben. Die privilegierte Auswertung ist zusätzlich
getrennt verfügbar:

```text
vbxd service failguard <name>
```

Die JSON-Datei wird dabei nicht verändert; die tatsächliche
Windows-Dienstkonfiguration bleibt maßgeblich. Die Rücksetzung erfolgt nicht
automatisch, sondern durch einen Administrator.

## 9. Protokollierung

Logausgabe erfolgt auf Konsole (nur im Vordergrundbetrieb), in eine Datei mit
Größenrotation und – unter Windows – in das Ereignisprotokoll. Ein Dienst
besitzt keine Konsole; VBXD deaktiviert die Konsolenausgabe im Dienstbetrieb
unabhängig von der JSON-Datei.

### 9.1 Windows-Ereignisprotokoll

`log.eventlog: true` aktiviert die Protokollierung wichtiger
Betriebsereignisse im Windows-Protokoll `Anwendung`. Normale
Programmmeldungen, Debug-Ausgaben, Timer-Aufrufe und einzelne HTTP-Anfragen
erscheinen dort nicht; sie bleiben im normalen Log.

Alle VBX-Dienste verwenden die gemeinsame Ereignisquelle `VBX`. Der konkrete
Dienstname steht zusätzlich in jedem Eintrag. Die Quelle wird bei der
Installation idempotent registriert und beim Deinstallieren des letzten
VBX-Dienstes entfernt; der laufende Dienst benötigt keine Administratorrechte.

Zur Quelle gehört eine Nachrichtendatei unter
`%ProgramData%\VBX\vbxmsg-1.dll`. Sie enthält für alle VBX-Event-IDs die
Formatzeichenkette `%1`, sodass Windows den von VBXD übergebenen Meldungstext
als Beschreibung anzeigt. Ohne diese Datei würden IDs außerhalb von 1–1000 als
„Beschreibung nicht gefunden“ erscheinen. Die Datei wird bei der Installation
erzeugt; eine beschädigte oder veraltete Datei wird ersetzt. Mit

```text
vbxd service eventlog
```

lässt sich die Registrierung als Administrator reparieren, ohne einen Dienst
neu zu installieren.

| Event-ID | Ereignis | Level |
|---:|---|---|
| 1000 | `ServiceStarted` | Information |
| 1001 | `ServiceStopped` | Information |
| 1100 | `ServiceStartFailed` | Error |
| 1101 | `RuntimeFatalError` | Error |
| 1102 | `ApiStartFailed` | Error |
| 1103 | `ApiKeyLoadFailed` | Error |
| 1104 | `ServiceUnexpectedStop` | Error |
| 1200 | `ServiceWarning` | Warning |

Die IDs und technischen Ereignisnamen bleiben dauerhaft stabil und werden
nicht für andere Bedeutungen wiederverwendet. Ein Eintrag hat diesen Aufbau:

```text
EventID=1102
Event=ApiStartFailed
Service=DemoDienst
Level=Error
Version=1.0.0
Message=...
Code=1102
```

`Code` wird nur bei Fehlern geschrieben. Fehler beim Schreiben ins
Ereignisprotokoll werden einmal im normalen Log vermerkt und deaktivieren die
EventLog-Senke; der Dienstbetrieb läuft weiter. Vertrauliche Werte wie
API-Schlüssel, Tokens oder Passwörter werden nie protokolliert.

## 10. Abgrenzung zu VBXR

| Eigenschaft | VBXR | VBXD |
|---|---|---|
| Einsatzzweck | Normale Programmausführung | Dienstbetrieb |
| Betriebssystem | Windows und Linux | Windows (SCM) und Linux (systemd) |
| Programmdatei | Interaktive `.vbb` | Dienst-`.vbb` (`-service` oder automatisch über `OnStart`/`OnStop`) |
| Dienstlebenszyklus | Nein | Ja |
| `OnStart` | Nicht erforderlich | Verpflichtend |
| `OnStop` | Nicht erforderlich | Verpflichtend |

Eine Dienst-`.vbb` kann nicht mit VBXR ausgeführt werden; eine interaktive
`.vbb` wird von VBXD abgelehnt.
