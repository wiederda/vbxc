# 🌐 api.* – HTTP-Server und HTTP-Client

HTTP-API für VBX-Programme. Die Serverfunktionen gehören zum optionalen Modul
`api` und werden von der Runtime **VBXD** bereitgestellt; die Clientfunktionen
sind reine HTTP-Aufrufe und funktionieren überall, wo das Modul eingebunden
ist.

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

Passen mehrere Routen, gewinnt die spezifischste: feste Segmente vor `{param}`
vor `*`. Ein allgemeiner Zweig wie `/api/*` verdeckt also keinen exakten Pfad.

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

## Sicherheit

- Standard-Bind ist `127.0.0.1`; ein Server ist damit nicht ungeschützt im
  Netzwerk erreichbar.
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
- Nicht erlaubte Methoden liefern `405`, fehlende Anmeldung `401`.
- GET-Routen dürfen nur lesen und keine zustandsverändernden Aktionen
  ausführen.
