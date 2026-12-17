# 🌐 api.* – HTTP-Server und HTTP-Client

HTTP-API für VBX-Programme. Das Modul `api` gehört zur Dienstruntime **VBXD**.
VBXR führt interaktive Programme aus und stellt das Modul nicht bereit; dort
stehen für HTTP-Aufrufe die `net.*`-Funktionen zur Verfügung.

```vbx
#use api
```

Ohne VBXD-Dienst-Host liefern die Serverfunktionen einen Fehlerwert.

---

## Beispiel: eigener HTTP-Endpunkt

```vbx
#use api

Sub OnStart()
    api.Route("GET", "/api/status", "Status")
    api.Route("POST", "/api/echo", "Echo")
    api.Start()
End Sub

Function Status(req)
    Status = api.Response(200, "ok")
End Function

Function Echo(req)
    Echo = api.Response(200, req["body"], "text/plain")
End Function
```

Die Konfiguration (`api.bind`, `api.authentication`, TLS, erlaubte Methoden)
steht in der VBXD-Konfigurationsdatei.

---

## api.Start()

- **Konkret:**
  Startet den HTTP-Server mit der konfigurierten Bind-Adresse.
- **Parameter:** keine.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

`api.Start()` kehrt nur dann erfolgreich zurück, wenn die Initialisierung
abgeschlossen ist: Die Bind-Adresse wird synchron geöffnet und bei aktiviertem
HTTPS werden Zertifikat und privater Schlüssel vor der Rückkehr geprüft. Ein
ungültiges Zertifikat-/Schlüsselpaar oder ein belegter Port liefert einen
Fehlerwert. Ein späterer erfolgreicher Start setzt einen vorherigen Startfehler
zurück; ein abgeschlossenes `api.Stop()` hinterlässt keinen veralteten
Fehlerzustand.

---

## api.Stop()

- **Konkret:**
  Stoppt den HTTP-Server kontrolliert.
- **Parameter:** keine.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

Aus einem laufenden Handler heraus wartet `api.Stop` auf dessen eigenes Ende
und endet deshalb erst nach dem Timeout (5 s). Zum Beenden des Dienstes
`OnStop` verwenden.

---

## api.Route(method, path, handler, [requireAuth])

- **Konkret:**
  Registriert einen Endpunkt. Der Pfad darf Platzhalter der Form `{name}` und
  am Ende `*` enthalten.
- **Parameter:**
  - `method`: `GET`, `HEAD`, `OPTIONS`, `POST`, `PUT`, `PATCH`, `DELETE` oder `*`.
  - `path`: Pfad, muss mit `/` beginnen (z. B. `/api/item/{id}`).
  - `handler`: Name einer Function oder eines Subs.
  - `requireAuth`: Optional. `True` erzwingt einen gültigen Token auch für
    `GET` und `HEAD`; ohne Angabe bleiben lesende Methoden anonym.
- **Rückgabe:**
  `BoolVal(true)` oder Fehlerwert.

Ein **Function**-Handler erhält die Anfrage als Map und liefert die Antwort
als Map (z. B. über `api.Response`) oder als String. Ein **Sub**-Handler ruft
`api.Response` auf.

Doppelte Registrierungen für dieselbe Methode und denselben Pfad werden mit
einem Fehlerwert abgelehnt und nicht stillschweigend überschrieben. Einzige
Ausnahme ist die interne Systemroute `GET /health`: Sie darf über
`api.Route("GET", "/health", "GetHealth")` gezielt durch eine eigene VBB-Route
ersetzt werden. Ohne eigene Registrierung bleibt der interne Healthcheck aktiv.
Die Überschreibung von `/health` ist keine allgemeine Prioritätsregel für
andere Routen.

Die Root-Route `/` ist ausschließlich dem API Explorer vorbehalten. Jede
VBB-Registrierung mit dem Pfad `/` wird unabhängig von der Methode (auch `*`)
mit einem Fehlerwert abgelehnt, der die reservierte Route und den Konflikt mit
dem API Explorer benennt (`Route "/" is reserved by the VBXD API Explorer.`).
Gleichwertige Schreibweisen wie `//` werden ebenso abgewiesen.

Passen mehrere Routen, gewinnt die spezifischste: feste Segmente vor `{param}`
vor `*`. Ein allgemeiner Zweig wie `/api/*` verdeckt also keinen exakten Pfad.
VBXD reserviert kein pauschales Präfix wie `/api/`; beide Formen
(`/api/status` und `/status`) sind gleichwertig.

Alle internen und über `api.Route` registrierten Routen werden in einem
zentralen Routenregister mit Methode, Pfad, Handler und Herkunft (`VBXD` oder
`VBB`) geführt. HTTP-Routing, Healthcheck und API Explorer verwenden dasselbe
Register; eine zusätzliche Registrierung oder Dokumentation für den API Explorer
ist nicht erforderlich. Die interne Systemroute `GET /` (API Explorer) kann
nicht überschrieben werden; `/health` bleibt die einzige Ausnahme.

`HEAD` verwendet dieselbe Route wie `GET`, wenn keine eigene `HEAD`-Route
registriert ist. `OPTIONS` antwortet ohne eigene OPTIONS-Route automatisch mit
`204` und dem `Allow`-Header der erlaubten Methoden.

---

## api.Response(status, body, [contentType])

- **Konkret:**
  Erstellt eine HTTP-Antwort als Map und merkt sie für den laufenden
  API-Aufruf vor.
- **Parameter:**
  - `status`: HTTP-Statuscode (100–599), Standard `200`.
  - `body`: Antworttext.
  - `contentType`: Optional, Standard `text/plain; charset=utf-8`.
- **Rückgabe:**
  Map mit `status`, `body`, `contentType`, `headers`.

---

## Anfrage-Map

Jeder Handler erhält eine Map mit:

| Schlüssel | Inhalt |
|---|---|
| `method` | HTTP-Methode |
| `path` | Angefragter Pfad |
| `query` | Query-String ohne `?` |
| `remote` | Adresse des Clients |
| `body` | Anfragetext |
| `headers` | Map der Header |
| `params` | Map der Pfadparameter (`{name}`) |
| `json` | Geparster Body, wenn `Content-Type` JSON ist |

---

## api.IPMatch(ip, pattern)

- **Konkret:**
  Prüft, ob eine IP-Adresse mit einer einzelnen Adresse oder einem CIDR-Netz
  übereinstimmt. IPv4 und IPv6 werden unterstützt; IPv4-in-IPv6-Adressen
  werden normalisiert.
- **Parameter:**
  - `ip`: Zu prüfende IP-Adresse.
  - `pattern`: Einzelne IP-Adresse oder CIDR-Netz (z. B. `192.168.178.0/24`).
- **Rückgabe:**
  `BoolVal(true/false)` oder Fehlerwert bei ungültiger IP bzw. ungültigem
  Muster.

Die Funktion ist besonders für `OnAccess` gedacht und funktioniert ohne
VBXD-Dienst-Host.

---

## IP-Zugriffskontrolle mit OnAccess(ip)

VBXD ruft bei jeder eingehenden API-Anfrage die optionale VBX-Funktion
`OnAccess(ip)` auf. Die Funktion erhält die IP-Adresse des Aufrufers ohne Port.

- Rückgabe `True`: Anfrage wird zugelassen.
- Rückgabe `False` oder ein Fehler: Anfrage wird mit `403 Forbidden` abgewiesen.
- Ist `OnAccess` nicht definiert, gibt es keine zusätzliche IP-Einschränkung.
- Die IP-Prüfung ersetzt niemals die Token-Authentifizierung. Beide
  Mechanismen gelten unabhängig voneinander.
- `OnAccess` muss als `Function` mit Rückgabewert definiert sein und wird vor
  Methoden-, Routen- und Tokenprüfung ausgeführt.

Beispiel mit Adressen und CIDR-Netzen:

```vbx
#use api

Dim erlaubteNetze = {"192.168.178.0/24", "10.0.0.5", "::1"}

Function OnAccess(ip)
    Dim ok = False
    For Each netz In erlaubteNetze
        If api.IPMatch(ip, netz) Then
            ok = True
        End If
    Next
    OnAccess = ok
End Function
```

Die Prüfung verwendet die direkte Verbindungsadresse (`RemoteAddr`). Hinter
einem Reverse Proxy ist das die Adresse des Proxys; eingehende
`X-Forwarded-For`-Header werden nicht automatisch ausgewertet.

`OnAccess` läuft im serialisierten VM-Kontext. Die Funktion sollte deshalb
kurz und ohne blockierende Aufrufe arbeiten.

---

## Interner Healthcheck

VBXD registriert automatisch die interne Systemroute `GET /health`. Sie liefert
JSON, sobald der HTTP-Server läuft:

```json
{
  "status": "ok",
  "service": "mkv-convert",
  "started": "2026-12-15T08:00:00Z",
  "uptime": "1h 0m"
}
```

- `status`: ausschließlich `ok` (HTTP `200`) oder `notok` (HTTP `503`). Ein
  zusätzlicher Statuswert `error` wird nicht verwendet.
- `service`: Name des installierten Dienstes
- `started`: Zeitpunkt des Dienststarts (RFC 3339, UTC)
- `uptime`: Laufzeit seit Dienststart
- `reason`: optional bei `notok`, z. B. bei nicht betriebsbereitem Dienst

Der interne Healthcheck ist bewusst schlank und prüft keine Datenbank-,
Dateisystem- oder externen Abhängigkeiten. Er unterliegt denselben
Sicherheitsregeln wie die übrigen API-Endpunkte (Bearer-Authentifizierung,
`OnAccess`, `api.permissions.read`) und wird nicht öffentlich freigegeben.

Die VBB kann die Route über `api.Route()` gezielt ersetzen und dabei eigene
Prüfungen oder zusätzliche Informationen liefern:

```vbx
api.Route("GET", "/health", "GetHealth")
```

Auch ein durch die VBB überschriebener Healthcheck verwendet ausschließlich die
Statuswerte `ok` (`200`) und `notok` (`503`). Ohne eigene Registrierung bleibt
der interne Standard aktiv.

---

## API Explorer und Testclient

VBXD stellt unter `GET /` automatisch eine HTML-Übersichtsseite bereit. Sie
wird bei jedem Aufruf aus dem zentralen Routenregister erzeugt und zeigt alle
tatsächlich registrierten Endpunkte einschließlich der internen Systemroute
`GET /health`. Die Explorer-Route `GET /` selbst wird nicht als Endpunkt in der
Übersicht aufgeführt und ist exklusiv dem API Explorer vorbehalten; eine
VBB-Registrierung des Pfads `/` wird unabhängig von der Methode abgewiesen.
Eine zusätzliche Registrierung, Deklaration oder
Quellcodeanalyse der VBB ist nicht erforderlich. Überschriebene Systemrouten
erscheinen nur einmal; Handler-Implementierungen oder interne Quelltexte werden
nicht offengelegt.

Die Oberfläche orientiert sich an den FastAPI-Docs (Swagger UI): einspaltige,
nach Herkunft gruppierte, aufklappbare Operationskarten; der Testclient liegt
direkt im aufgeklappten Endpunkt. Routen mit `RequireAuth` tragen ein
Lock-Symbol. Jeder Eintrag zeigt Methode, Pfad, Handler und Herkunft (`VBXD` oder
`VBB`). Die Liste kann nach HTTP-Methode und Pfad gefiltert werden. Die
HTTP-Methoden sind farblich unterschieden: `GET` grün, `POST` blau, `PUT`
orange, `PATCH` gelb und `DELETE` rot; weitere Methoden sind ergänzt.

Der integrierte Testclient führt Requests ausschließlich nach ausdrücklicher
Benutzeraktion aus: Zuerst wird der Endpunkt über `Try it out` geöffnet, die
Ausführung erfolgt dann über `Execute`. Er bietet:

- aus der Route abgeleitete Pfad-Parameter mit manueller Eingabe
- manuell eingebbare Query-Parameter und Request-Header
- ein Bearer-Token-Feld sowie einen JSON-Request-Body
- die aus der registrierten Route übernommene HTTP-Methode
- Anzeige von HTTP-Status, Response-Headern, Response-Body und Antwortzeit

Der Testclient ruft die Zielrouten über denselben HTTP-Server auf und erhält
keine zusätzlichen Berechtigungen. Es gelten die normalen API-Sicherheitsregeln
(Bearer-Authentifizierung, `OnAccess`, `api.permissions.read`,
`allowed_methods`). Der API Explorer selbst ist wie der Healthcheck geschützt;
ein eingegebener Bearer-Token wird nur im Arbeitsspeicher der Seite gehalten
und nicht dauerhaft im Browser gespeichert.

Der API Explorer gehört fest zur aktivierten API. Es gibt keine separate
Konfiguration `api.explorer.enabled`; die gesamte API wird ausschließlich über
`api.enabled` ein- oder ausgeschaltet. Bei `api.enabled: false` werden kein
HTTP-Server, keine VBB-API-Routen, kein `/health` und kein Explorer
bereitgestellt. Das Routenregister ist dann ebenfalls nicht aktiv.

---

## api.Get(url, [headers])

Führt eine externe GET-Anfrage aus.

## api.Post(url, [body], [headers])

Führt eine externe POST-Anfrage aus.

## api.Put(url, [body], [headers])

Führt eine externe PUT-Anfrage aus.

## api.Delete(url, [body], [headers])

Führt eine externe DELETE-Anfrage aus.

`headers` ist eine Map aus Header-Name und Wert.

**Rückgabe der Clientfunktionen:** Map mit `status` (Number), `body` (String)
und `headers` (Map). Fehler kommen als Fehlerwert zurück. Timeout: 30 Sekunden,
Antwortgröße maximal 16 MiB.

---

## Was per API abfragbar ist

Außer den internen Systemrouten `GET /` (API Explorer) und `GET /health` erzeugt
die API **keine automatischen Endpunkte**. Abfragbar ist ausschließlich das, was
eine VBB-Datei über `api.Route` ausdrücklich registriert. Die Route legt Methode,
Pfad und Handler fest; der Handler entscheidet, welche Runtime-Funktion
aufgerufen und wie das Ergebnis aufbereitet wird.

```vbx
#use api,computer,json,map

Sub OnStart()
    api.Route("GET", "/api/disks", "GetDisks")
    api.Start()
End Sub

Sub OnStop()
    api.Stop()
End Sub

Function GetDisks(req)
    Dim result = map.Create()
    map.Set(result, "disks", computer.Disks())
    Return api.Response(200, json.ToJSON(result), "application/json")
End Function
```

`OnStart` und `OnStop` müssen gemeinsam definiert werden; VBXC baut das
Programm sonst nicht als Dienstprogramm. Routen werden vor `api.Start()`
registriert.

Ohne passende Route antwortet der Server mit `404` (Ausnahme: die internen
Systemrouten `/` und `/health`). Eine Runtime-Funktion wird nicht allein dadurch
erreichbar, dass sie im Dienst vorhanden ist. Die folgenden Tabellen nennen
geeignete **lesende** Funktionen und typische Routen; sie sind Beispiele, keine
eingebauten Endpunkte.

### Anfragedaten

Die Request-Map (siehe [Anfrage-Map](#anfrage-map)) ist die einzige
Eingabequelle. `query` enthält den rohen Query-String (`name=explorer&limit=20`),
`params` die bereits aufgelösten Werte aus `{name}`-Platzhaltern. Beide sind
Zeichenketten und werden vom Handler selbst ausgewertet.

Pfad- und Query-Parameter sind Benutzereingaben und müssen vor der Verwendung
geprüft werden. Für Laufwerksabfragen beispielsweise nur Laufwerksbuchstaben
zulassen, nicht beliebige Dateipfade.

### System, Hardware und Betriebssystem

| Funktion | Rückgabe | Typische Route |
|---|---|---|
| `computer.Disks()` | Array der Laufwerks- bzw. Mountpoint-Pfade | `/api/disks` |
| `computer.DiskSpace(path)` | `[Total, Free, Used]` in Bytes | `/api/disk/{drive}` |
| `computer.CPUCount()` | Anzahl logischer Prozessoren | `/api/system` |
| `computer.CPUCores()` | Anzahl physischer Kerne | `/api/system` |
| `computer.Distro()` | Betriebssystem-ID | `/api/system` |
| `computer.IsAdmin()` | Programm läuft mit Admin-/Root-Rechten | `/api/system` |
| `computer.USBReady()` | `[Found, Path, Name, FileSystem]` | `/api/usb` |
| `computer.NeedsReboot()` | Neustart erforderlich | `/api/system` |
| `Uptime()` / `UptimeString()` | Laufzeit in Sekunden bzw. lesbar | `/api/status` |
| `SystemMemory()` | `[Total, Available, UsedPercent]` | `/api/system` |
| `ComputerName()`, `UserName()`, `UserDomain()` | Zeichenketten | `/api/status` |
| `OS()`, `Arch()` | Betriebssystem und Architektur | `/api/status` |
| `FormatSize(bytes)` | Lesbare Größenangabe | Hilfsfunktion für Antworten |

### Prozesse – `proc.*`

| Funktion | Rückgabe | Typische Route |
|---|---|---|
| `proc.Tasklist()` | Formatierter Text, eine Zeile je Prozess | `/api/processes` |
| `proc.GetPids()` | Array aller PIDs | `/api/processes` |
| `proc.GetPidsEx()` | Array von `[PID, Path]` | `/api/processes` |
| `proc.GetPidsByName(name)` | PIDs mit passendem Namen | `/api/processes?name=...` |
| `proc.GetPidsByNameEx(name)` | Details zu passenden Prozessen | `/api/processes?name=...` |
| `proc.GetPidsByPath(path)` | PIDs mit passendem Executable-Pfad | `/api/processes?path=...` |
| `proc.GetChildPids(pid)` | PIDs der Kindprozesse | `/api/process/{pid}/children` |
| `proc.PidExists(pid)` | `BoolVal` | `/api/process/{pid}` |
| `proc.ExistsByName(name)` | `BoolVal` | `/api/processes?name=...` |
| `proc.ExistsByPath(path)` | `BoolVal` | `/api/processes?path=...` |
| `proc.IsSystem(pid)` | `BoolVal` | `/api/process/{pid}` |
| `proc.Info(pid)` | `[Name, Status, Startzeit, Benutzer, PID]` | `/api/process/{pid}` |
| `proc.CurrentPid()` | PID des Dienstprozesses | `/api/process/self` |
| `proc.ParentPid([pid])` | Eltern-PID | `/api/process/{pid}` |
| `proc.Memory(pid [, type])` | Arbeitsspeicher in Bytes | `/api/process/{pid}` |
| `proc.CPU(pid)` | CPU-Auslastung in Prozent | `/api/process/{pid}` |
| `proc.GetPriority(pid)` | Priorität | `/api/process/{pid}` |
| `proc.Uptime(pid)` / `proc.UptimeString(pid)` | Laufzeit | `/api/process/{pid}` |
| `proc.CountByPath(path [, mode])` | Anzahl passender Prozesse | `/api/processes?path=...` |

`proc.CPU` misst über ein kurzes Intervall und blockiert den Handler entsprechend
kurz. Für Statusrouten sind die übrigen Funktionen besser geeignet.

### Windows-Dienste – `service.*`

| Funktion | Rückgabe | Typische Route |
|---|---|---|
| `service.List([server, showDisplayNames])` | Array der Dienste | `/api/services` |
| `service.Status(name [, server])` | Status-String des Dienstes | `/api/service/{name}` |

Die Funktionen sind plattformabhängig. Unter Windows greifen sie auf den
Dienstmanager zu, unter Linux auf systemd, unter macOS auf die Prozessliste.
Rückgabeform und Status-Strings unterscheiden sich deshalb je nach System.

### Timer – `timer.*`

| Funktion | Rückgabe | Typische Route |
|---|---|---|
| `timer.Exists(name)` | Timer ist registriert | `/api/timer/{name}` |
| `timer.Enabled(name)` | Timer ist aktiv | `/api/timer/{name}` |
| `timer.Interval(name)` | Intervall in Millisekunden | `/api/timer/{name}` |

Unbekannte Timernamen liefern einen Fehlerwert. Handler müssen ihn mit
`IsError(...)` prüfen, bevor sie das Ergebnis ausgeben.

### Dateien und Ordner – `file.*` / `folder.*`

| Funktion | Rückgabe | Typische Route |
|---|---|---|
| `file.Exists(path)` | `BoolVal` | `/api/file?path=...` |
| `file.Size(path [, unit])` | Größe in Bytes oder mit Einheit | `/api/file?path=...` |
| `file.ModTime(path)`, `file.CreateTime(path)`, `file.AccessTime(path)` | Zeitstempel | `/api/file?path=...` |
| `file.LineCount(path)` | Zeilenanzahl | `/api/file?path=...` |
| `file.Hash(path [, algo])` | Prüfsumme | `/api/file?path=...` |
| `file.ProductVersion(path)` | Produktversion | `/api/file?path=...` |
| `file.Ext(path)`, `file.Name(path)`, `file.Dir(path)` | Pfadbestandteile | `/api/file?path=...` |
| `folder.Exists(path)` | `BoolVal` | `/api/folder?path=...` |
| `folder.Size(path [, human])` | Gesamtgröße rekursiv | `/api/folder?path=...` |
| `folder.Count(path [, ignore])` | Zusammenfassung aus Ordnern, Dateien und Größe | `/api/folder?path=...` |
| `folder.ModTime(path)`, `folder.CreateTime(path)`, `folder.AccessTime(path)` | Zeitstempel | `/api/folder?path=...` |
| `folder.GetFiles(path [, pattern, recursive, fullPath])` | Dateiliste | `/api/folder/files?path=...` |
| `folder.GetSubFolders(path [, ...])` | Unterordnerliste | `/api/folder/dirs?path=...` |
| `folder.isFolderEmpty(path)` | `BoolVal` | `/api/folder?path=...` |
| `folder.FindDuplicates(path [, pattern])` | Duplikatgruppen | `/api/folder/duplicates?path=...` |

Datei- und Ordnerabfragen können große Datenmengen liefern oder lange laufen.
Routen sollten nur freigegebene Basispfade akzeptieren und die Ausgabe
begrenzen.

### Netzwerk – `net.*`

| Funktion | Rückgabe | Typische Route |
|---|---|---|
| `net.LocalIPs()` | Lokale IP-Adressen | `/api/network` |
| `net.MACs()` | MAC-Adressen | `/api/network` |
| `net.PublicIP()` | Öffentliche IP | `/api/network` |
| `net.Resolve(host, type [, dnsServer])` | Auflösung eines Namens | `/api/dns?host=...` |
| `net.ResolveAll(host)` | Alle Adressen eines Namens | `/api/dns?host=...` |
| `net.CanResolve(host [, dnsServer])` | `BoolVal` | `/api/dns?host=...` |
| `net.Status([url])`, `net.LastStatus()` | Letzter HTTP-Status | `/api/network/status` |
| `net.Available(url)` | Erreichbarkeit einer URL | `/api/network/available?url=...` |

`net.PublicIP`, `net.Status` und `net.Available` führen externe Zugriffe aus und
können blockieren. Sie sind für häufige Statusabfragen ungeeignet.

### Datenbanken – `db.*`

| Funktion | Rückgabe | Typische Route |
|---|---|---|
| `db.Query(alias, sql)` | Array von Zeilen-Arrays | `/api/db/query` |
| `db.QueryParams(alias, sql, params)` | Wie `db.Query`, mit Parameterbindung | `/api/db/query` |
| `db.QueryArray(alias, sql)` | Ergebnis als 2D-Array | `/api/db/query` |
| `db.Count(alias, table [, filter, val])` | Anzahl Datensätze | `/api/db/count` |
| `db.TableExists(alias, tableName)` | `BoolVal` | `/api/db/table` |
| `db.ListTables(alias)` | Tabellenliste | `/api/db/tables` |
| `db.ListColumns(alias, table)` | Spaltenliste | `/api/db/columns` |
| `db.ListViews(alias)`, `db.ListProcedures(alias)`, `db.ListDatabases(alias)` | Metadaten | `/api/db/meta` |
| `db.DatabaseName(alias)` | Datenbankname | `/api/db/meta` |
| `db.GetBlob(alias, table, col, whereCol, whereVal)` | Base64-Inhalt | `/api/db/blob` |

Datenbankabfragen sind nur sinnvoll, wenn der Dienst bereits eine Verbindung
geöffnet hat. Ergebnisse können vertrauliche Daten enthalten und sollten nicht
ungeprüft veröffentlicht werden.

### Nicht für lesende GET-Routen

Die folgenden Funktionen verändern Zustand oder starten Aktionen. Sie gehören
nicht in `GET`-Routen, weil Browser, Proxies und Monitoring-Systeme GET-Anfragen
wiederholen können:

- `proc.Start`, `proc.Exec*`, `proc.Kill*`
- `service.Start`, `service.Stop`, `service.Restart`,
  `service.SetStartType`, `service.Install`, `service.Delete`
- `timer.Start`, `timer.StartDaily`, `timer.Stop`, `timer.StopAll`,
  `timer.Restart`, `timer.SetInterval`, `timer.Enable`, `timer.Disable`,
  `timer.Delay`
- `file.Write*`, `file.Delete`, `file.Copy`, `file.Move`, `file.Rename`,
  `file.Replace*`, `file.Insert*`, `file.UpdateValue`, `file.SecureDelete`
- `folder.Create`, `folder.Delete`, `folder.Copy`, `folder.Move`,
  `folder.Rename`, `folder.EmptyFolder`, `folder.SecureDelete`
- `computer.Reboot`, `computer.Shutdown`, `computer.Mount`,
  `computer.Unmount`, `computer.Exit`
- `db.Exec*`, `db.Insert`, `db.ClearTable`, `db.SetBlob`,
  `db.SyncTable`, `db.Backup`
- `net.Post*`, `net.Download`, `net.WakeOnLan`
- `api.Start`, `api.Stop`

### Methoden und Statuscodes

Der Server unterstützt alle in `allowed_methods` freigegebenen Methoden. Die
Berechtigung richtet sich nach der ausgeführten Aktion, nicht allein nach der
HTTP-Methode. Der Server behandelt Anfragen wie folgt:

| Situation | Antwort |
|---|---|
| Registrierte Route | Handler-Antwort, Standard `200` |
| `GET /` (API Explorer) | Automatisch erzeugte HTML-Seite |
| `GET /health` (Healthcheck) | JSON mit Status `ok`/`notok` |
| `HEAD` auf eine `GET`-Route | Wie `GET`, jedoch ohne Antwortkörper |
| `OPTIONS` auf eine Route | `204` mit `Allow`-Header |
| Unbekannter Pfad | `404` |
| Methode in `allowed_methods` nicht erlaubt | `405` mit `Allow`-Header |
| Route mit `requireAuth` ohne gültigen Token | `401` mit `WWW-Authenticate` |
| Abgelehnt durch `OnAccess(ip)` | `403` |
| Keine Leseberechtigung (`permissions.read: false`) | `403` |

`allowed_methods` ist konfigurierbar und enthält standardmäßig alle sieben
Methoden. Ist die Authentifizierung aktiviert, verlangen schreibende Methoden
immer einen gültigen Token; `GET`, `HEAD` und `OPTIONS` bleiben ohne Token
erlaubt, solange die Route nicht mit `requireAuth` geschützt ist. Ohne
Authentifizierung wird nicht unterschieden. Schreibende Routen sind nur
sinnvoll, wenn die zugehörige Aktion in der Dienstkonfiguration freigegeben ist.

### Berechtigungen

Authentifizierung und Berechtigung sind getrennt: Ein gültiger Token bestätigt
nur den Besitz des Schlüssels. Welche Aktionen erlaubt sind, legt ausschließlich
die Dienstkonfiguration fest; `api.Route` erteilt keine Berechtigung.

```json
"api": {
  "permissions": {
    "read": true
  }
}
```

- `permissions.read` (Standard `true`) erlaubt `GET` und `HEAD`. Bei `false`
  antwortet der Server mit `403`; `OPTIONS` bleibt als Protokollabfrage
  erlaubt.
- Die Dienststeuerung ist nicht Teil der API-Berechtigungen. Sie wird
  ausschließlich über `system_services.allowed` in der Dienstkonfiguration
  freigegeben; Einzelheiten stehen in der VBXD-Dokumentation (Abschnitt 4.3).
  Die Prüfung greift auch bei direkten Aufrufen von `service.Start`,
  `service.Stop` und `service.Restart` aus der VBB. Eine ausgetauschte VBB
  erhält dadurch keine zusätzlichen Rechte.

Die Prüfreihenfolge ist: Route und Methode, Authentifizierung, Berechtigung,
Handler. Bei fehlender Berechtigung wird der Handler nicht aufgerufen.

### Antwortformat

Die API schreibt kein festes Schema vor. Empfohlen ist eine einheitliche
JSON-Antwort, die der Handler selbst aufbaut:

```json
{
  "status": "ok",
  "timestamp": "06.12.2026 04:21:38",
  "data": {}
}
```

`api.Response(status, body, contentType)` setzt Statuscode, Body und
MIME-Type. Bei Fehlern sollten die Statuscodes aus Abschnitt 16 verwendet und
interne Details nicht ungeprüft nach außen gegeben werden.

### Sicherheitsgrenzen

- Nur ausdrücklich registrierte Pfade sind erreichbar; alles andere endet mit
  `404`.
- `GET`-Routen dürfen ausschließlich lesen.
- `permissions.read: false` sperrt alle lesenden Routen.
- Dienststeuerung nur über `system_services.allowed` freigeben; die
  Freigabeliste gilt auch für direkte `service.*`-Aufrufe.
- Sensible Routen mit `api.Route(..., True)` schützen und die globale
  Authentifizierung aktivieren.
- Zusätzlich kann `OnAccess(ip)` den Zugriff auf Adressen oder CIDR-Netze
  beschränken.
- Pfad- und Query-Parameter niemals ungeprüft an Datei-, Prozess- oder
  Datenbankfunktionen weiterreichen.
- Keine API-Schlüssel, Passwörter, Umgebungsvariablen oder vertraulichen
  Konfigurationswerte zurückgeben.
- Große Prozess-, Dienst- oder Dateilisten filtern, begrenzen oder paginieren,
  damit Antworten und Laufzeit kontrollierbar bleiben.
- Blockierende Abfragen (Dateibaumgröße, Netzwerkzugriffe, `proc.CPU`) sparsam
  einsetzen.

## Sicherheit

- Standard-Bind ist `127.0.0.1:49180`; ein Server ist damit nicht ungeschützt im
  Netzwerk erreichbar. Eine konkrete interne Netzwerkadresse ist zulässig, eine
  reguläre Bindung an `0.0.0.0` ist nicht vorgesehen.
- `api.authentication.enabled` aktiviert die Prüfung über `X-API-Key` oder
  `Authorization: Bearer <schlüssel>`.
- Bei aktiver Authentifizierung benötigen `POST`, `PUT`, `PATCH` und `DELETE`
  immer einen gültigen Token. `GET`, `HEAD` und `OPTIONS` sind standardmäßig
  anonym; einzelne Routen schützt `api.Route(..., True)`.
- Ein mitgesendeter ungültiger Token wird auch bei lesenden Methoden mit `401`
  abgelehnt.
- `api.authentication.sec: true` speichert den Schlüssel DPAPI-geschützt in der
  Registry; `sec: false` liest ihn aus der unter `api_key` angegebenen Datei.
- `allowed_methods` begrenzt die erlaubten HTTP-Methoden.
- `tls_cert` und `tls_key` aktivieren HTTPS.
- `max_body_bytes` begrenzt die Größe eingehender Anfragen.
- Der API Explorer unter `GET /` ist fester Bestandteil der aktivierten API.
  `api.enabled: false` deaktiviert zugleich Server, Routenregister, Healthcheck
  und Explorer; eine separate Explorer-Konfiguration gibt es nicht.
- Nicht erlaubte Methoden liefern `405`, fehlende Anmeldung `401`.
- GET-Routen dürfen nur lesen und keine zustandsverändernden Aktionen
  ausführen.
