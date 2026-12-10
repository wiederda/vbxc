# VBXD

VBXD ist die Dienstruntime für VBX. Sie führt speziell für den Dienstbetrieb
erstellte `.vbb`-Programme als Windows-Dienst (Service Control Manager) oder
unter Linux als systemd-Dienst aus. Unter Linux ist auch der Betrieb als
Container möglich (Abschnitt 5.1).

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
keine neuen Timer mehr ausgelöst. Laufende Timer-Rückrufe werden bis zum
verbleibenden `shutdown_timeout` abgewartet. Erst danach folgen `OnShutdown`
(nur beim Systemshutdown) und `OnStop`. Alle Aufrufe sind durch
`shutdown_timeout` begrenzt.

### 3.1 Timer und Dienstisolation

Jede VBXD-Runtime besitzt ihre eigene Timerverwaltung mit eigenen
Auslöseschleifen. Da jeder Dienst als eigener Prozess läuft, können Timer
unterschiedlicher Dienste weder über gleiche Namen noch über gemeinsame
Zeitpläne kollidieren. Ein länger laufender Timer-Rückruf in einem Dienst
blockiert keine Timer anderer Dienste.

Auch innerhalb eines Dienstes laufen die Timer unabhängig voneinander. Jeder
Timer besitzt eine eigene Auslöseschleife, und jeder Rückruf läuft auf einer
eigenen Caller-VM mit eigenem Ausführungsstapel. Ein Mutex schützt den
gemeinsamen Interpreterzustand, wird aber an blockierenden Builtins (Datei-,
Netzwerk-, Datenbankzugriffe, `timer.Delay`) sowie periodisch während der
Ausführung freigegeben. Dadurch hält ein langer Rückruf die übrigen Timer
desselben Dienstes nicht an. Rückrufe desselben Timers laufen nie gleichzeitig;
ein noch laufender Rückruf verhindert die nächste Auslösung dieses Timers.
Das gilt auch für einen erneuten Start oder `timer.Restart`: Der Name ist je
Dienst eindeutig, und ein neuer Rückruf beginnt erst nach dem Ende des
vorigen.

Beim Stoppen werden laufende Rückrufe bis zum `shutdown_timeout` abgewartet,
bevor `OnShutdown`/`OnStop` laufen.

Timer-Namen werden ohne Beachtung der Groß-/Kleinschreibung verglichen. Bereits
beim Bauen prüft `vbxc build` im Service-Modus die Eindeutigkeit der Namen
sowie die Zuordnung zwischen `OnStart` und `OnStop`; ein Verstoß verhindert die
VBB-Datei. Dynamische Timer-Namen werden abgelehnt, weil sie sich nicht
statisch prüfen lassen. `timer.StopAll()` in `OnStop` gilt als vollständige
Bereinigung.

Die Abnahmekriterien aus der Timer-Anforderung prüft
`vbxd/timer_services_test.go`: zwei Dienste mit gleichem Timernamen, ein
blockierender Handler in einem anderen Dienst, ein langer Handler neben einem
weiteren Timer desselben Dienstes, ein Dienstneustart sowie das Stoppen während
eines laufenden Handlers. `vbxd/timer_isolation_test.go` prüft zusätzlich, dass
Rückrufe desselben Namens auch nach einem erneuten Start nicht überlappen und
dass `timers.max_concurrent` wirkt.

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

### 4.2 Umgebungsvariablen

VBXD wertet dieselben Umgebungsvariablen aus wie VBXR:

| Variable | Wirkung |
|---|---|
| `VBX_FFMPEG` | Pfad zur auszuführenden FFmpeg-Binary. Ohne Angabe wird `ffmpeg` über `PATH` gesucht. |
| `VBX_PLUGIN_PATH` | Verzeichnis der WASM-Plugins. Ohne Angabe `plugins/` neben der VBXD-Binary. |
| `VBX_PLUGIN_CACHE` | Verzeichnis für den Plugin-Cache. Ohne Angabe das Benutzer-Cache-Verzeichnis. |

Zusätzlich wertet VBXD folgende Variablen aus (insbesondere im Container):

| Variable | Wirkung |
|---|---|
| `VBXD_HOME` | Datenverzeichnis für Konfigurationssuche und Standard-Logpfad. Ohne Angabe `%ProgramData%\vbxd`, `$XDG_CONFIG_HOME/vbxd` beziehungsweise `$HOME/.config/vbxd`. |
| `VBXD_CONFIG` | Pfad zur Dienstkonfiguration, wenn `vbxd service run` ohne Konfigurationsargument gestartet wird. |

**Wichtig für den Dienstbetrieb:**

Die Umgebungsvariablen müssen systemweit (global) als Systemumgebungsvariablen eingerichtet sein, sofern sie im Dienstbetrieb benötigt werden.

Benutzerbezogene Umgebungsvariablen reichen nicht aus, da Windows- und Linux-Dienste häufig unter einem anderen Dienstkonto als dem Benutzerkonto des Administrators ausgeführt werden.

Änderungen an den Systemumgebungsvariablen werden erst nach einem Neustart des Dienstes wirksam.

## 5. Kommandozeile

```text
vbxd service install <konfiguration.json> [--exe <pfad>]
vbxd service uninstall <name> [--purge]
vbxd service eventlog
vbxd apikey approve <konfiguration.json>
vbxd apikey status <konfiguration.json>
vbxd service run <name> [<konfiguration.json>]   (intern, vom Dienstmanager)
vbxd service run                                 (Container; Pfad aus VBXD_CONFIG)
```

Die öffentliche CLI dient der Installation und Deinstallation. Die laufende
Dienststeuerung erfolgt ausschließlich über das Betriebssystem:

| Aufgabe | Windows | Linux |
|---|---|---|
| Starten | `sc.exe start <name>` | `systemctl start vbxd-<name>.service` |
| Stoppen | `sc.exe stop <name>` | `systemctl stop vbxd-<name>.service` |
| Status | `sc.exe query <name>` | `systemctl status vbxd-<name>.service` |
| Pause/Fortsetzen | `sc.exe pause|continue <name>` | nicht unterstützt |

`vbxd run` und der direkte Start einer `.vbb` sind entfallen. Der interne
Einstiegspunkt `vbxd service run` bleibt für den Dienstmanager erhalten; im
Container ist er der Einstiegspunkt (Abschnitt 5.1), im klassischen
Dienstbetrieb kein Benutzerbefehl. Wird kein Konfigurationspfad als Argument
angegeben, verwendet `service run` den Wert von `VBXD_CONFIG`.

`vbxd service install` übernimmt Starttyp und Dienstkonto aus der JSON und
hinterlegt den vollständigen Pfad der JSON-Datei in der Dienstkommandozeile.
Damit findet Windows die Konfiguration unabhängig vom Arbeitsverzeichnis.

Unter Linux schreibt `service install` eine systemd-Unit. `pause`/`continue`
werden von systemd nicht unterstützt.

### 5.1 Betrieb im Container (Linux)

VBXD lässt sich als Linux/amd64-Container betreiben. Die Container-Laufzeit
übernimmt dabei die Rolle des Dienstmanagers; systemd und
`vbxd service install` sind nicht erforderlich. Der Einstiegspunkt ist der
interne Dienststart `service run`.

Im Repository liegen dafür:

| Datei | Zweck |
|---|---|
| `Dockerfile.vbxd` | Multi-Stage-Image, unprivilegierter Benutzer 10001 |
| `compose.vbxd.yaml` | Beispiel für Ports, Volumes, Healthcheck und Sicherheit |
| `deploy/vbxd/` | Beispielkonfiguration, Dienstprogramm und Anleitung |

Das Dockerfile setzt `VBXD_CONFIG=/etc/vbxd/config.json` und
`VBXD_HOME=/var/lib/vbxd`. `service run` ohne Argumente liest den
Konfigurationspfad aus `VBXD_CONFIG`. Die vorhandene `config.json` bleibt die
einzige Konfigurationsquelle; es gibt keine Docker-spezifische Parallelstruktur.

```bash
docker compose -f compose.vbxd.yaml up -d --build
```

Verzeichnisse im Container:

```text
/app                 vbxd-Binary
/etc/vbxd            config.json und .vbb (read-only)
/var/lib/vbxd        persistente Anwendungsdaten
/var/log/vbxd        optionale Datei-Logs
/run/secrets         API-Schlüsseldatei bei authentication.sec=false (read-only)
```

Voraussetzungen und Grenzen:

- **Nur `linux/amd64`.** Die `.vbb` ist an Ziel-OS und Architektur gebunden
  (`vbxc build linux ...`). Auf `linux/arm64` lässt sie sich ohne Emulation
  nicht laden; der JIT existiert nur für amd64.
- **Kein `service install`.** Es verlangt root, schreibt eine systemd-Unit und
  ruft `systemctl` auf. Im Container wird stattdessen `service run` direkt
  gestartet.
- **Keine Windows-Container.** Der Windows-Startpfad verlangt den
  Dienstmanager (SCM).
- **Ausführbarer Speicher.** Der JIT belegt Code über `mmap` und
  `mprotect(PROT_EXEC)`. Das Standard-seccomp-Profil von Docker erlaubt das;
  restriktive Profile müssen es zulassen. Für `.vbb` gibt es keinen
  Interpreter-Rückfall. `seccomp=unconfined` ist nicht erforderlich.
- **Konsole und Datei-Log.** Im Container bleibt `log.console` aus der
  `config.json` wirksam; Standard ist `true`, sodass Meldungen über stderr in
  `docker logs` erscheinen. Zusätzlich kann `log.file` auf
  `/var/log/vbxd/...` zeigen. Unter systemd wird die Konsole wie bisher
  abgeschaltet.
- **API erreichbar machen.** Für Zugriff aus anderen Containern oder über die
  Portweiterleitung `api.bind` auf `0.0.0.0:<port>` setzen und die
  Authentifizierung aktivieren. `api.authentication.sec=true` ist nur unter
  Windows verfügbar; im Container `sec=false` mit Schlüsseldatei (z. B.
  Docker-Volume oder Secret) verwenden.
- **Health-Endpunkt.** `GET /healthz` ist in die API eingebaut und antwortet
  ohne API-Schlüssel mit `200` und `ok`, sobald der HTTP-Server läuft. Der
  Compose-Healthcheck nutzt diesen Endpunkt. Das Dienstprogramm muss dazu
  `api.Start()` aufrufen; `api.enabled` allein startet den Server nicht.
- **Geordnetes Beenden.** `docker stop` sendet SIGTERM und wird verarbeitet.
  `stop_grace_period` in Compose ist größer als `shutdown_timeout`
  (`35s` gegenüber `10s` im Beispiel).
- **Persistenz.** `vbxd_data` und `vbxd_logs` sind Named Volumes. Sie bleiben
  bei `docker compose down` erhalten und funktionieren mit dem
  unprivilegierten Benutzer, weil Docker die Eigentümerschaft aus dem Image
  übernimmt.
- **Keine systemd-Abfragen.** `service.List` und `service.Status` benötigen
  systemd und sind im Container ohne systemd nicht nutzbar.
- **Schreibrechte.** Das Root-Dateisystem ist read-only; `/tmp` ist ein
  tmpfs. Schreibpfade sind auf die eingebundenen Volumes beschränkt.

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
- `api.permissions.read` (Standard `true`) erlaubt `GET`- und `HEAD`-Anfragen.
  Bei `false` werden lesende Anfragen mit `403` abgelehnt. Authentifizierung
  und Berechtigung sind unabhängig: Ein gültiger Token allein schaltet keine
  Aktion frei.
- `api.permissions.services` steuert die Dienststeuerung und ist standardmäßig
  gesperrt (`"enabled": false`). Nur Dienste, die in `start`, `stop` oder
  `restart` ausdrücklich genannt sind, dürfen gesteuert werden; leere Listen
  erlauben nichts. Die Prüfung greift auch bei direkten Aufrufen von
  `service.Start`, `service.Stop` und `service.Restart` aus der VBB und lässt
  sich nicht durch eine ausgetauschte VBB umgehen.
- `service.SetStartType`, `service.Install` und `service.Delete` sind nicht
  Teil des Berechtigungsmodells; dafür gelten weiterhin die Windows-Rechte des
  Dienstkontos.
- `GET /healthz` ist ein eingebauter Status-Endpunkt. Er antwortet mit `200`
  und `ok`, sobald der HTTP-Server läuft, und benötigt keinen API-Schlüssel.
  Authentifizierung, `OnAccess` und `api.permissions.read` werden für diesen
  Pfad bewusst nicht ausgewertet. Der Pfad ist reserviert und kann nicht über
  `api.Route` überschrieben werden.
- Nur ausdrücklich über `api.Route` registrierte Pfade werden bedient; alle
  anderen Anfragen enden mit `404` (Ausnahme: `/healthz`).
- Die API läuft unter dem Konto des VBXD-Dienstes und erweitert dessen
  Berechtigungen nicht.
- `tls_cert` und `tls_key` aktivieren HTTPS.
- `max_body_bytes` begrenzt eingehende Anfragen.

```json
"api": {
  "permissions": {
    "read": true,
    "services": {
      "enabled": true,
      "start": ["Spooler"],
      "stop": ["Spooler"],
      "restart": []
    }
  }
}
```

Die Prüfreihenfolge lautet: Route und Methode, Authentifizierung,
Berechtigung, Handler. Bei fehlender Berechtigung wird der Handler nicht
aufgerufen. Die Berechtigungen stammen ausschließlich aus der JSON-Datei; die
VBB kann sie weder erweitern noch überschreiben.

## 8. Fehlstartschutz

Für Windows-Dienste mit Starttyp `Automatisch` zählt VBXD aufeinanderfolgende
erfolglose Starts. Nach fünf Fehlstarts wird der Windows-Starttyp von
`Automatisch` auf `Manuell` gesetzt, der Dienst bleibt gestoppt und der Vorgang
wird als sicherheitsrelevanter Fehler protokolliert (Datei-Log, bei
aktiviertem Ereignisprotokoll auch dort). Ein erfolgreicher Start setzt den
Zähler zurück.

Der Dienstprozess versucht die Änderung selbst; fehlen ihm die Rechte, wird ein
kritischer Eintrag geschrieben. Der Schutz ist eine interne Dienstfunktion; ein
separater CLI-Befehl `vbxd service failguard` existiert nicht mehr. Die
Auswertung erfolgt beim Dienststart.

Die JSON-Datei wird dabei nicht verändert; die tatsächliche
Windows-Dienstkonfiguration bleibt maßgeblich. Die Rücksetzung erfolgt nicht
automatisch, sondern durch einen Administrator.

## 9. Protokollierung

Logausgabe erfolgt auf Konsole (sofern eine Konsole vorhanden ist), in eine
Datei mit Größenrotation und – unter Windows – in das Ereignisprotokoll. Im
klassischen Dienstbetrieb (Windows-Dienstmanager, systemd) besitzt der Prozess
keine interaktive Konsole; VBXD deaktiviert die Konsolenausgabe dort unabhängig
von der JSON-Datei. Im Container bleibt `log.console` dagegen wirksam und
schreibt nach stderr, sodass die Meldungen über `docker logs` abrufbar sind.

### 9.1 Windows-Ereignisprotokoll

`log.eventlog: true` aktiviert die Protokollierung wichtiger
**Fehlerereignisse** im Windows-Protokoll `Anwendung`. Erfolgreiche
Dienststarts und reguläre Dienstenden werden dort nicht eingetragen; Windows
beziehungsweise der Service Control Manager dokumentiert den Dienstlebenszyklus
bereits im Systemprotokoll. VBXD schreibt niemals eigene Einträge in das
Systemprotokoll.

Normale Programmmeldungen, Warnungen, Debug-Ausgaben, Timer-Aufrufe und
einzelne HTTP-Anfragen erscheinen nicht im Ereignisprotokoll; sie bleiben im
normalen Log. Pro fehlgeschlagenem Vorgang entsteht genau ein Eintrag mit der
Ursache; spezifische und allgemeine Startmeldungen werden nicht doppelt
geschrieben. Die Einstellung `log.level` beeinflusst das Ereignisprotokoll
nicht.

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
| 1100 | `ServiceStartFailed` | Error |
| 1101 | `RuntimeFatalError` | Error |
| 1102 | `ApiStartFailed` | Error |
| 1103 | `ApiKeyLoadFailed` | Error |
| 1104 | `ServiceUnexpectedStop` | Error |
| 1105 | `ServiceStopFailed` | Error |
| 1106 | `SecurityOperationFailed` | Error |

Die IDs 1000 (`ServiceStarted`), 1001 (`ServiceStopped`) und 1200
(`ServiceWarning`) sind für frühere Erfolgs- und Warnmeldungen reserviert und
werden nicht mehr geschrieben. Alle IDs und technischen Ereignisnamen bleiben
dauerhaft stabil und werden nicht für andere Bedeutungen wiederverwendet. Ein
Eintrag hat diesen Aufbau:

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
| API-Modul `api` | Nein | Ja |

Eine Dienst-`.vbb` kann nicht mit VBXR ausgeführt werden; eine interaktive
`.vbb` wird von VBXD abgelehnt.
