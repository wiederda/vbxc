# VBXW

VBXW ist der eigenständige Webserver für HTML-Seiten mit eingebettetem
VBX-Code. Klassische `.html`- und `.htm`-Dateien bilden die Grundlage; VBX
ergänzt sie an den Stellen, an denen serverseitige Verarbeitung erforderlich
ist. Darstellung und clientseitige Interaktionen übernehmen HTML, CSS und
JavaScript im Browser.

VBXW ist von VBXD unabhängig. Es setzt weder eine VBXD-Installation noch das
Dienstmodul `api` voraus. Die HTTP-API von VBXD kann später als Client genutzt
werden, ihre Implementierung wird nicht übernommen.

## 1. Zuständigkeiten

| Projekt | Zuständigkeit |
|---|---|
| VBX | Programmiersprache, Runtime und Module |
| VBXD | Dienstverwaltung, Dienstlebenszyklus und dienstbezogene API |
| VBXW | Webserver, HTTP-Verarbeitung und serverseitige Verarbeitung eingebetteter VBX-Codeblöcke |

Der Webserver verwaltet den vollständigen Lebenszyklus (Start, Initialisierung,
HTTP/HTTPS, Betrieb, geordnetes Beenden). Eine Seite entscheidet nicht über
Start oder Beenden des Servers. Anwendungsseitige Lebenszyklusprozeduren wie
`OnWebStart` oder `OnWebStop` gibt es deshalb nicht.

## 2. Aufbau

| Pfad | Aufgabe |
|---|---|
| `vbxw` | Serverkern: HTTP/HTTPS, Start und Beenden, Routing, statische Dateien, Fehler, Middleware |
| `vbxw/configfile` | `config.json`: Standardwerte, Pfadauflösung und vollständige Prüfung |
| `vbxw/service` | Dienstverwaltung: Windows SCM, systemd, launchd und Protokollziel |
| `vbxw/vbxhtml` | Seitenverarbeitung: `<vbx>`-Blöcke erkennen, übersetzen, je Anfrage ausführen |
| `vbxw/internal/files` | sichere Abbildung von URL-Pfaden auf Dateien |
| `vbxw/web` | serverneutrale Anfrage-, Antwort-, Cookie- und Session-Typen |
| `vbxw/namespaces/web` | VBX-Modul `web` (Funktionen für VBX-Code) |
| `cmd/vbxw` | Kommandozeile und Zusammenbau von Server und Seitenverarbeitung |
| `md/web.md` | Referenz der `web.*`-Funktionen |

Der Serverkern `vbxw` kennt weder die VM noch `stdlib`. Die VBX-Anbindung
liegt in `vbxw/vbxhtml`. Dadurch bleibt der HTTP-Teil ohne VBX-Abhängigkeit
testbar.

### Namespace-Zuordnung

- Allgemeine VBX-Namespaces wie `math`, `file`, `json` oder `net` liegen in
  `stdlib` und stehen VBXC, VBXR, VBXD und den Standalone-Profilen zur
  Verfügung.
- Die Freigabe und die Nutzungsregeln der optionalen Namespaces `net` und
  `json` in VBXW-Seiten beschreibt `docs/VBXW-Namespaces.md`. Dieses Dokument
  bleibt die Referenz für Serverbetrieb und Sicherheitsarchitektur.
- Der Namespace `web` ist ausschließlich für VBXW bestimmt. Implementierung
  und Registrierung liegen in `vbxw/namespaces/web`; die Registrierung wird
  nur über `vbxw/vbxhtml` eingebunden.
- VBXC und VBXR importieren dieses Paket nicht. Sie registrieren `web.*`
  deshalb nicht und nehmen den Namespace auch nicht in Standalone-Profile auf.
  Ein VBXC-Programm mit `#use web` findet keinen passenden Runtime-Bestand;
  VBXR-Programme können die Funktionen nicht auflösen.
- `cmd/vbxweb` ist der frühere, VBB-basierte Ein-Datei-Prototyp. Er bindet das
  VBXW-Modul bewusst nur für seinen eigenen Betrieb ein.
- Der interne Namespace `__secure.Mark` für `Secure Dim` liegt ebenfalls in
  `vbxw/vbxhtml` und ist keine öffentliche API.

## 3. Seitenmodell

HTML- und HTM-Dateien dürfen beliebig viele VBX-Blöcke enthalten:

```html
<h1>Anmeldung</h1>
<vbx>
    Dim name = web.Query("name", "Welt")
    web.Write("<p>Hallo " & web.Html(name) & "</p>")
</vbx>
<p>Weiter unten steht normales HTML.</p>
```

Dabei gilt:

- `<vbx>` beginnt einen Codeblock, `</vbx>` beendet ihn.
- Das HTML außerhalb der Blöcke wird unverändert ausgeliefert.
- Jeder Block läuft serverseitig; seine Ausgabe ersetzt den Block.
- Der Browser erhält ausschließlich das fertige HTML-Dokument.
- Variablen und Prozeduren gelten innerhalb einer Seite über alle Blöcke
  hinweg.
- Variablen werden bei jeder Anfrage neu angelegt; Seiten halten keinen
  Zustand zwischen Anfragen. Dafür sind Sessions vorgesehen.
- `web.Write` schreibt in die HTTP-Antwort. `Print` schreibt dagegen auf die
  Serverausgabe (Konsole/Protokoll) und ist nicht für Seiteninhalte gedacht.

Die Erkennung ist textuell und unabhängig von der HTML-Struktur. `<vbx>`
innerhalb von HTML-Kommentaren oder Attributwerten wird deshalb ebenfalls als
Codeblock behandelt. Aus demselben Grund darf `<vbx>` nicht innerhalb eines
Blocks und `</vbx>` nicht innerhalb einer VBX-Zeichenkette stehen.
Verschachtelte Blöcke, ein einzelnes `</vbx>` und ein nicht geschlossener
Block sind Fehler.

Die Blöcke dürfen `#use`-Angaben enthalten (`#use math,file`). Das Modul `web`
wird ausschließlich von VBXW registriert und steht in Seiten immer bereit; es
ist kein Bestandteil der allgemeinen `stdlib`. Das VBXD-Modul `api` wird
abgelehnt.

### Wiederverwendbare Inhalte und Komponenten

HTML-/VBX-Bausteine lassen sich mit einer Include-Direktive einbinden:

```html
<!-- vbx:include partials/header.html -->
<main>
<vbx>
    Dim name = web.Query("name", "Welt")
    web.Write("<p>Hallo " & web.Html(name) & "</p>")
</vbx>
</main>
```

Dabei gilt:

- Die Direktive steht allein auf einer Zeile und außerhalb eines
  `<vbx>`-Blocks. Ohne VBXW bleibt sie ein normaler HTML-Kommentar.
- Der Pfad ist relativ zur einbindenden Datei. Erlaubt sind nur `.html`- und
  `.htm`-Dateien innerhalb des Dokumentenverzeichnisses; absolute Pfade,
  Dotfiles und Pfadausbrüche werden abgelehnt.
- Der Inhalt wird beim Übersetzen eingesetzt. Variablen, Subs und Functions
  gelten über die ganze Seite, auch über Partials hinweg.
- Partials dürfen weitere Partials einbinden; Include-Schleifen sind Fehler.
- Änderungen an einer eingebundenen Datei lösen beim nächsten Zugriff eine
  neue Übersetzung aus.

Ein Partial kann damit sowohl wiederverwendbares HTML als auch eine
Komponente mit VBX-Prozedur bereitstellen:

```html
<!-- partials/karte.html -->
<vbx>
Sub Karte(titel, text)
    web.Write("<div class=""karte""><h2>" & web.Html(titel) & "</h2><p>" & web.Html(text) & "</p></div>")
End Sub
</vbx>
```

```html
<!-- seite.html -->
<!-- vbx:include partials/karte.html -->
<vbx>Karte("Hallo", "<b>Welt</b>")</vbx>
```

### Formulare und Eingaben

Formulare bleiben normales HTML. VBX füllt die Elemente mit Daten, liest die
Eingaben aus und prüft sie. Die Elementfunktionen erzeugen nur das jeweilige
HTML-Element; Layout und Gestaltung übernehmen HTML und CSS.

```html
<form method="post">
<vbx>
Dim fehler = web.Validate("email", "required,email", "E-Mail")
If fehler <> "" Then
    web.Write("<p class=""fehler"">" & web.Html(fehler) & "</p>")
End If
web.Write(web.Label("email", "E-Mail"))
web.Write(web.TextBox("email"))
web.Write(web.Button("Senden"))
</vbx>
</form>
```

- `web.TextBox`, `web.TextArea`, `web.Hidden`, `web.Input`,
  `web.CheckBox`, `web.RadioButton`, `web.Button`, `web.Label`,
  `web.ListBox` und `web.ComboBox` erzeugen die Elemente. Attribute und Werte
  werden escaped; Ereignisattribute wie `onclick` werden abgelehnt.
- Ohne ausdrücklichen Wert übernehmen die Elemente den aktuellen
  Formularwert. Nach einem POST erscheinen die Eingaben deshalb erneut.
- `web.Form`, `web.FormAll`, `web.FormValues`, `web.FormAllValues` und
  `web.FormBool` lesen Formular- und Query-Werte. Mehrfachauswahlen und
  Checkbox-Gruppen liefern alle Werte.
- `web.Validate` prüft ein Feld, `web.ValidateAll` mehrere Felder anhand einer
  Map. Regeln umfassen Pflichtfeld, Länge, Zahlenbereich, E-Mail, URL, Muster,
  erlaubte Werte und Übereinstimmung mit einem anderen Feld.
- Die Vollständigkeit der Darstellung bleibt Aufgabe der Seite; die
  Elementfunktionen schreiben weder `<form>` noch CSS.

Eine vollständige Referenz steht in `md/web.md`.

### Ereignisse, AJAX und Teilaktualisierungen

Ereignisse werden vom Browser als normale Anfragen ausgelöst. VBXW erkennt
ein Ereignis am Feld `event` (Formular oder Query) oder am Header
`X-VBX-Event`. `web.Event()` liefert den Namen, `web.IsEvent(name)` prüft ihn.
Die Zuordnung zu VBX-Prozeduren übernimmt die Seite:

```html
<vbx>
Select Case web.Event()
Case "submit"
    Verarbeiten()
Case "change"
    NeuLaden()
End Select
</vbx>
```

`web.IsAjax()` erkennt Hintergrundanfragen an `X-Requested-With:
XMLHttpRequest`, `X-VBX-Ajax: 1` oder `ajax=1`. Clientseitige Interaktionen
bleiben Aufgabe von JavaScript.

Für Teilaktualisierungen lassen sich benannte Bereiche markieren:

```html
<h1>Liste</h1>
<!-- vbx:fragment liste -->
<ul>
<vbx>
For Each eintrag In eintraege
    web.Write("<li>" & web.Html(eintrag) & "</li>")
Next
</vbx>
</ul>
<!-- /vbx:fragment -->
```

- Ein Fragment wird mit `?vbx-fragment=liste` oder dem Header
  `X-VBX-Fragment: liste` angefordert. Die Antwort enthält nur den Bereich
  zwischen den Markierungen, vollständig verarbeitet.
- Unbekannte Fragmente liefern `404`.
- Markierungen stehen allein auf einer Zeile und außerhalb eines
  `<vbx>`-Blocks. Verschachtelung, doppelte Namen, ein fehlendes Ende und ein
  einzelnes `<!-- /vbx:fragment -->` sind Fehler.
- Fragmente sind eigenständig: Variablen der übrigen Seite stehen nicht zur
  Verfügung. Daten kommen aus Query, Formular, Cookies oder Sessions.
- Der volle Seitenaufruf bleibt unverändert; die Markierungen erscheinen nicht
  in der Antwort.

```js
async function listeAktualisieren() {
  const antwort = await fetch("/seite.html?vbx-fragment=liste", {
    headers: { "X-VBX-Ajax": "1" },
  });
  document.querySelector("#liste").innerHTML = await antwort.text();
}
```

### Übersetzung und Ausführung

Beim ersten Zugriff wird eine Seite in ein VBX-Programm übersetzt: Das
umgebende HTML wird zu `web.Write`-Aufrufen, die Codeblöcke werden unverändert
eingefügt. Dadurch teilen sich alle Blöcke einer Seite dieselben Variablen,
und die Ausgabe steht automatisch an der richtigen Stelle.

- Die Übersetzung wird je Seite zwischengespeichert und bei Änderung der Seite
  oder eines eingebundenen Partials (Zeitstempel oder Größe) wiederholt. Ein
  Neustart ist nach dem Bearbeiten einer Seite nicht nötig.
- Jede Anfrage führt das Programm in einer eigenen VM aus. Globale
  Seitenvariablen sind dadurch je Anfrage frisch.
- Die VBX-Runtime ist nicht nebenläufig sicher. VBXW nimmt parallele
  Verbindungen an, führt den VBX-Code aber serialisiert aus. Eine Anfrage
  wartet, bis die laufende Anfrage beendet ist.
- Fehler in einem Block führen zu `500`. Einzelheiten mit der Zeile der
  HTML-Seite stehen im Protokoll, nicht im Antworttext.

Ein kompiliertes Programm (`.vbb`) wird nicht benötigt.

## 4. Konfiguration und Kommandozeile

Alle Servereinstellungen stehen in einer zentralen `config.json`.
Kommandozeilenparameter für einzelne Servereinstellungen wie Port,
Dokumentenverzeichnis oder TLS gibt es nicht.

### 4.1 Beispiel

```json
{
  "server": {
    "root": "./www",
    "address": "0.0.0.0",
    "port": 0,
    "tls": {
      "enabled": false,
      "cert": "",
      "key": "",
      "pqc": true
    }
  },
  "session": {
    "timeout": "30m"
  },
  "request": {
    "max_body": 1048576,
    "csrf": true
  },
  "shutdown": {
    "timeout": "10s"
  },
  "logging": {
    "level": "info"
  }
}
```

Ein vollständiges, lauffähiges Beispiel liegt unter `beispiele/vbxw-demo/`.
Es enthält eine Startseite, einen Session-Zähler, eine Teilaktualisierung per
Fragment/AJAX, ein Kontaktformular mit Validierung, gemeinsame Partials und ein
statisches Stylesheet. Start aus dem Repository-Stamm:

```bash
go run ./cmd/vbxw -config beispiele/vbxw-demo/config.json
```

Danach ist die Demo unter `http://127.0.0.1:9080/` erreichbar.

### 4.2 Bereiche

| Bereich | Einstellung | Bedeutung |
|---|---|---|
| `server` | `root` | Dokumentenverzeichnis |
| `server` | `address` | Bind-Adresse |
| `server` | `port` | HTTP-/HTTPS-Port |
| `server.tls` | `enabled` | TLS aktivieren |
| `server.tls` | `cert` | Zertifikatsdatei (PEM) |
| `server.tls` | `key` | Private Schlüsseldatei (PEM) |
| `server.tls` | `pqc` | Hybriden PQC-Schlüsselaustausch aktivieren (`true`) oder auf klassische Verfahren beschränken (`false`); fehlt: Go-Standard |
| `session` | `timeout` | Lebensdauer einer Session |
| `request` | `max_body` | Maximale Größe des Request-Bodys in Bytes |
| `request` | `csrf` | Zentrale CSRF-Prüfung für `POST`, `PUT`, `PATCH` und `DELETE`; Standard `true` |
| `shutdown` | `timeout` | Frist für geordnetes Beenden |
| `logging` | `level` | `debug`, `info`, `warning` oder `error` |

### 4.3 Standardwerte und Pfade

- Bind-Adresse: `0.0.0.0`
- Port: `0` bedeutet Standardport; ohne TLS `80`, mit TLS `443`. Ein
  ausdrücklich konfigurierter Port hat Vorrang.
- Dokumentenverzeichnis: `./www`
- Session-Lebensdauer: `30m`
- Maximale Request-Größe: `1048576` Bytes
- Multipart-Anfrage: höchstens 1000 Formularfelder und Dateien zusammen
- CSRF-Prüfung: aktiviert (mit `request.csrf: false` ausdrücklich abschaltbar)
- Shutdown-Frist: `10s`
- Log-Level: `info`
- `server.tls.pqc` fehlt: Das TLS-Verhalten bleibt unverändert; es gelten die
  Standardwerte der verwendeten Go-Version. Ab Go 1.24 enthält der Standard
  bereits den hybriden Schlüsselaustausch `X25519MLKEM768`.
- Relative Pfade (`server.root`, `server.tls.cert`, `server.tls.key`) beziehen
  sich auf das Verzeichnis der Konfigurationsdatei. Damit startet ein Dienst
  unabhängig vom Arbeitsverzeichnis.
- Für lokale Entwicklung kann `server.address` auf `127.0.0.1` gesetzt werden.
- Die Datei wird beim Start vollständig eingelesen und geprüft. Unbekannte
  Felder, ungültige Werte, fehlende Verzeichnisse und fehlerhafte TLS-Dateien
  verhindern den Start mit einer verständlichen Meldung. Änderungen werden
  erst nach einem Neustart übernommen; ein automatisches Nachladen gibt es
  nicht.

### 4.4 TLS-Prüfung und PQC

Bei `server.tls.enabled: true` müssen Zertifikat und Schlüssel vorhanden,
lesbar und paarweise gültig sein. Geprüft wird mit `tls.LoadX509KeyPair`;
ein Fehler verhindert den Serverstart. Ist TLS deaktiviert, dürfen `cert` und
`key` nicht gesetzt sein.

Der Schlüsselaustausch wird über `server.tls.pqc` gesteuert:

| Wert | Verhalten |
|---|---|
| fehlt | Go-Standard bleibt unverändert |
| `true` | hybride PQC-Verfahren und klassische Verfahren werden angeboten |
| `false` | ausschließlich klassische Verfahren werden angeboten |

- Bei `true` bietet VBXW die von Go unterstützten hybriden Verfahren an. Das
  bevorzugte Verfahren ist `X25519MLKEM768`; zusätzlich bleiben die übrigen
  Go-Standardverfahren und die klassischen Kurven verfügbar.
- Bei `false` werden `X25519MLKEM768` und die weiteren hybriden Verfahren
  ausdrücklich nicht angeboten. Klassische Verbindungen mit `X25519`,
  P-256, P-384 und P-521 funktionieren unverändert.
- Klassische Verfahren nutzen ECDHE über X25519 oder die NIST-Kurven P-256,
  P-384 und P-521. Hybride Verfahren kombinieren einen klassischen
  ECDHE-Anteil mit ML-KEM; bei `X25519MLKEM768` müssten beide Teile gebrochen
  werden, um den Sitzungsschlüssel zu ermitteln.
- Fehlt der Parameter, setzt VBXW keine eigenen Vorgaben. Damit bleibt das
  bisherige Verhalten einschließlich der Go-Standardwerte erhalten.
- Der hybride Schlüsselaustausch wird mit TLS 1.3 ausgehandelt. Klassische
  Clients und TLS 1.2 bleiben kompatibel, weil VBXW weiterhin TLS 1.2 als
  Mindestversion zulässt.
- `pqc` wirkt nur bei aktiviertem HTTPS. Bei `server.tls.enabled: false` wird
  der Wert ignoriert.
- PQC betrifft ausschließlich den Schlüsselaustausch. Zertifikate und ihre
  Signaturen bleiben unverändert; eine Umstellung auf quantenresistente
  Zertifikatssignaturen ist nicht Bestandteil dieser Ausbaustufe.
- Go 1.27 unterstützt mit ML-DSA (FIPS 204) bereits quantenresistente
  Zertifikatssignaturen. VBXW lässt die bestehende
  X.509-/PEM-Zertifikatsverwaltung dennoch unverändert; eine spätere Umstellung
  setzt passende Zertifikate und Client-Unterstützung voraus.
- Es werden keine zusätzlichen Kryptografie-Bibliotheken benötigt. VBXW nutzt
  ausschließlich `crypto/tls` aus der Go-Standardbibliothek.
- Das tatsächlich ausgehandelte Verfahren steht bei HTTPS-Anfragen im
  Protokoll als `tls_version` und `tls_curve`.

Die PQC-Unterstützung wird durch echte TLS-Handshakes in
`vbxw/server_test.go` geprüft:

- `pqc: true`: Ein Client, der ausschließlich `X25519MLKEM768` anbietet,
  handelt dieses Verfahren mit TLS 1.3 aus. Ein klassischer P-256-Client
  verbindet sich weiterhin mit TLS 1.2.
- `pqc: false`: Clients, die ausschließlich ein hybrides Verfahren anbieten,
  scheitern am Handshake. Klassische Clients verbinden sich erfolgreich, und
  es wird kein hybrides Verfahren ausgehandelt.
- Fehlender Parameter: Das Go-Standardverhalten bleibt erhalten; sowohl ein
  PQ-only-Client als auch ein klassischer Client verbinden sich erfolgreich.

Einschränkung: Die automatisierten Tests verwenden den TLS-Client der
Go-Standardbibliothek. Reale Browser werden nicht automatisiert gestartet; ihre
Kompatibilität folgt aus dem unveränderten TLS-1.2-Mindeststandard und den
klassischen Rückfallverfahren.

### 4.5 Kommandozeile

| Aufruf | Funktion |
|---|---|
| `vbxw` | Server mit `config.json` starten |
| `vbxw -h` | Hilfe anzeigen |
| `vbxw -version` | Version anzeigen |
| `vbxw -config <datei>` | Alternative Konfigurationsdatei verwenden |
| `vbxw install` | Betriebssystemdienst installieren |
| `vbxw uninstall` | Betriebssystemdienst entfernen |
| `vbxw start` | Dienst starten |
| `vbxw stop` | Dienst stoppen |
| `vbxw status` | Dienststatus anzeigen |

Beispiel:

```bash
vbxw -config /etc/vbxw/config.json
```

Ohne Befehl wird der Server gestartet. Fehlt die Standarddatei `config.json`,
bricht `vbxw` mit einer Meldung ab. Die Dienstbefehle hinterlegen bei der
Installation den vollständigen Pfad der Konfigurationsdatei dauerhaft.

### 4.6 Containerbetrieb

Das Dockerfile setzt `VBXW_CONTAINER=1`. In diesem Modus liest VBXW
ausschließlich die folgenden Umgebungsvariablen; `config.json` und `-config`
werden nicht ausgewertet. Ohne die Kennzeichnung bleiben die Variablen
wirkungslos.

| Variable | Standard | Bedeutung |
|---|---|---|
| `VBXW_BIND` | `0.0.0.0` | Bind-Adresse |
| `VBXW_HTTP_PORT` | `80` | interner HTTP-Port |
| `VBXW_HTTPS_PORT` | `443` | interner HTTPS-Port |
| `VBXW_WEBROOT` | `/var/www/vbxw` | Dokumentenverzeichnis |
| `VBXW_TLS_ENABLED` | `false` | TLS aktivieren |
| `VBXW_TLS_CERT` | – | Zertifikatsdatei (PEM) |
| `VBXW_TLS_KEY` | – | privater Schlüssel (PEM) |
| `VBXW_TLS_PQC` | – | hybrider PQC-Schlüsselaustausch (`true`/`false`); fehlt: Go-Standard |
| `VBXW_LOG_LEVEL` | `info` | `debug`, `info`, `warning` oder `error` |
| `VBXW_LOG_TARGET` | `stdout` | `stdout` oder `stderr` |

- Bei aktiviertem TLS sind Zertifikat und Schlüssel Pflicht und werden wie im
  nativen Betrieb geprüft. Ohne TLS werden beide Variablen ignoriert, damit
  eine Compose-Datei für Reverse-Proxy-Betrieb unverändert bleibt.
- `VBXW_TLS_PQC` entspricht `server.tls.pqc`. Ohne die Variable bleibt das
  Go-Standardverhalten erhalten; ohne aktiviertes TLS wird der Wert ignoriert.
- Die internen Standardports sind `80`/`443` wie im nativen Betrieb. Ein
  ausdrücklich gesetzter Wert hat Vorrang; `0` bedeutet Standardport. Der
  Container läuft unprivilegiert; Compose erlaubt das Binden der Ports über
  `net.ipv4.ip_unprivileged_port_start=0`.
- Bei TLS lauscht VBXW auf dem HTTP- und dem HTTPS-Port. Der HTTP-Listener
  bleibt für Healthcheck und Reverse-Proxy-Betrieb erreichbar.
- Session-Laufzeit, Request-Grenzen und CSRF verwenden im Container die
  Standardwerte; dafür gibt es keine `config.json`.
- `GET /healthz` antwortet im Containerbetrieb mit `200` und `ok`.

## 5. Serverkern


### 5.1 Dateien und Routing

- Angefragte Dateien werden aus dem Dokumentenverzeichnis ausgeliefert.
- Ein Verzeichnis wird über eine vorhandene `index.html` bedient.
- `.html` und `.htm` werden verarbeitet, alle übrigen Dateien statisch
  ausgeliefert (`GET` und `HEAD`).
- Dotfiles, Verzeichnislisten und Pfadausbrüche sind ausgeschlossen.
  Symbolische Verknüpfungen dürfen das Dokumentenverzeichnis nicht verlassen.
- Unbekannte Pfade: `404`; statische Dateien mit anderer Methode: `405` mit
  `Allow`.

Für eigene Handler steht zusätzlich der Router des Serverkerns bereit:

```go
server.Router().Get("/benutzer/:id", handler)
server.Router().Post("/benutzer", handler)
server.Router().Any("/*pfad", fallback)
```

- `:name` erfasst genau ein Pfadsegment.
- `*name` erfasst den Rest des Pfades und muss am Ende stehen.
- Ein Pfad ohne Platzhalter passt exakt.
- Bekannter Pfad, falsche Methode: `405` mit `Allow`.
- `OPTIONS` auf einen bekannten Pfad: `204` mit `Allow`.
- `HEAD` fällt auf eine `GET`-Route zurück.
- Pfadparameter werden pro Anfrage im Context abgelegt (`vbxw.Param`).

### 5.2 Start und Beenden

`Server.Start` öffnet die Bind-Adresse und bedient Anfragen in einer
Goroutine. `Server.Serve(ctx)` startet den Server und beendet ihn geordnet,
sobald `ctx` endet. `Server.Shutdown(ctx)` beendet ihn direkt. Die Frist für
das Beenden steuert `Config.ShutdownTimeout`, in der Anwendung gesetzt aus
`shutdown.timeout` der `config.json`.

Signale werden in `cmd/vbxw` behandelt: `SIGINT` und `SIGTERM` lösen das
geordnete Beenden aus. Im Windows-Dienstbetrieb übersetzt der
Diensthandler die Befehle `Stop` und `Shutdown` des Service Control Managers
in dieselbe Beendigung.

### 5.3 Fehler und Paniken

- `vbxw.Error` schreibt eine schlichte Antwort ohne interne Einzelheiten.
- Paniken werden von der äußersten Middleware abgefangen, mit Aufrufstapel
  protokolliert und als `500` beantwortet.
- Ein Fehler in einem VBX-Block führt zu `500`; Einzelheiten stehen im
  Protokoll, nicht im Antworttext.

## 6. Betrieb

### 6.1 Windows, Linux, macOS

Der Serverkern `vbxw` baut ohne VBX-Abhängigkeit für Windows, Linux und macOS
(amd64 und arm64; per Cross-Build geprüft). `cmd/vbxw` baut für Windows und
Linux (amd64), ist aber nur auf amd64 lauffähig: Der JIT ist auf amd64
beschränkt. Unter macOS scheitert der vollständige Build weiterhin an
fehlenden `darwin`-Implementierungen in `stdlib`; die Dienstintegration über
launchd ist im Paket `vbxw/service` vorbereitet.

Die Dienstverwaltung ist von der Webserver-Implementierung getrennt und liegt
in `vbxw/service`:

| Betriebssystem | Umsetzung |
|---|---|
| Windows | Dienst über den Service Control Manager; Ereignisprotokoll als Log-Ziel |
| Linux | systemd-Unit mit `ExecStart=<vbxw> -config <pfad>` |
| macOS | launchd-Daemon `com.vbx.vbxw` |
| Docker | Vordergrundprozess ohne Dienstmanager |

`vbxw install` hinterlegt den vollständigen Konfigurationspfad. `uninstall`,
`start`, `stop` und `status` arbeiten über den jeweiligen Dienstmanager.
Windows meldet Start, Stop und Shutdown an den SCM und protokolliert im
Dienstbetrieb ins Windows-Ereignisprotokoll; Linux schreibt auf die
Standardfehlerausgabe (systemd-Journal), macOS in die per launchd
konfigurierte Protokolldatei. Docker nutzt Standardausgabe und Standardfehler.

### 6.2 Docker

Für den Containerbetrieb liegen `Dockerfile` und `compose.yaml` im
Repository. Das Image zielt auf `linux/amd64` und läuft als unprivilegierter
Benutzer. Das Dockerfile setzt `VBXW_CONTAINER=1`; VBXW liest dann die
`VBXW_*`-Umgebungsvariablen und keine `config.json`.

- Interne Standardports: HTTP `80`, HTTPS `443`; die Host-Ports in Compose
  sind standardmäßig `9080` und `9443`. Der unprivilegierte Container bindet
  die internen Ports über `net.ipv4.ip_unprivileged_port_start=0`.
- Bei aktiviertem TLS lauscht VBXW auf beiden Ports: HTTP bleibt für
  Healthcheck und Reverse-Proxy-Betrieb erreichbar, HTTPS liefert TLS.
- `GET /healthz` antwortet mit `200` und `ok`; der Compose-Healthcheck nutzt
  ihn.
- Persistente Daten kommen aus Volumes: `./www` (read-only), `./data`
  (persistent) und `./tls` (read-only, TLS-Dateien).
- `stop_grace_period` ist größer als `shutdown.timeout`. Docker sendet
  SIGTERM an VBXW als PID 1; der HTTP-Server wird geordnet beendet.
- Der JIT belegt ausführbaren Speicher (`mmap` + `mprotect`). Das
  Standard-seccomp-Profil von Docker erlaubt das; das Image läuft ohne
  zusätzliche Capabilities und ohne privilegierten Modus.

```bash
docker compose up -d --build
docker compose logs -f vbxw
```

Nur `linux/amd64` ist vorgesehen; das Dockerfile baut ausschließlich für
diese Plattform.

## 7. Sicherheit

- Die Bind-Adresse ist standardmäßig `0.0.0.0`. Für einen rein lokalen Betrieb
  `server.address` auf `127.0.0.1` setzen.
- Für Netzwerkbetrieb TLS über `server.tls` aktivieren und die Standardports
  beachten.
- Mit `server.tls.pqc: true` bietet VBXW den hybriden Schlüsselaustausch
  `X25519MLKEM768` an und bleibt gleichzeitig mit klassischen Clients
  kompatibel. `false` beschränkt den Schlüsselaustausch auf klassische
  Verfahren. Zertifikate und ihre Signaturen bleiben davon unberührt.
- `web.Write` gibt Text unverändert aus. Dynamische Inhalte über `web.Html`
  oder `web.Render` einsetzen.
- `web.Render` nutzt `html/template` mit kontextabhängigem Escaping.
- Formularelemente escapen Attributwerte und Inhalte; ungültige
  Attributnamen und Ereignisattribute wie `onclick` werden abgelehnt.
- Sessions sind zufällige 128-Bit-IDs aus `crypto/rand`; das Cookie erhält bei
  TLS das `Secure`-Flag.
- Dateien werden nur aus dem Dokumentenverzeichnis ausgeliefert.
- Fehlerantworten enthalten keine internen Details.
- Der VBX-Code einer Seite läuft mit denselben Rechten wie der Serverprozess
  und kann die Standardmodule (etwa `file.*`) verwenden. Seiten sind deshalb
  vertrauenswürdiger Anwendungscode, kein fremder Inhalt.
- CSRF-Schutz: standardmäßig aktiv; `request.csrf: false` schaltet die zentrale
  Prüfung ausdrücklich aus. Sie gilt für `POST`, `PUT`, `PATCH` und `DELETE`;
  `GET`, `HEAD` und `OPTIONS` sind ausgenommen. Formulare geben den
  sessiongebundenen Token mit
  `web.CSRFField()` aus, AJAX nutzt den Header `X-CSRF-Token`. Fehlende oder
  ungültige Tokens werden vor der Seitenausführung mit `403` abgelehnt;
  Tokens aus Query-Parametern werden nicht akzeptiert.
- Upload-Absicherung und Session-Cookies sind vorhanden; Authentifizierung und
  eine weitergehende Begrenzung des Dateizugriffs sind nicht Bestandteil der
  aktuellen Ausbaustufe.
- Passwörter werden mit dem optionalen Modul `password` als Argon2id-Hashes
  gespeichert (individuelles Salt, Standard 64 MiB/3/4, PHC-Format).
  `password.Verify` prüft zeitkonstant, `password.NeedsRehash` erkennt
  veraltete Parameter. Passwörter und Hashes gehören nicht in Logs, HTML,
  URLs oder Fehlermeldungen. Eine Login-Funktion ist nicht implementiert.

### 7.1 Vertrauliche Werte (`Secure Dim`)

`Secure Dim` kennzeichnet Variablen, deren Werte nicht an Browser,
Protokolle oder Fehlermeldungen gelangen dürfen. Die Kennzeichnung ist eine
VBXW-Funktion; die gemeinsame VBX-Sprache, der Parser, der Compiler und die VM
bleiben unverändert. In VBXC, VBXD und anderen Einbettungen gibt es `Secure`
nicht.

```vbx
Secure Dim pw = web.Form("password")
Secure Dim token
Secure Dim pepper = "internes-geheimnis"
token = web.Form("token")

If Len(pw) = 0 Then
    web.Write("Passwort fehlt")
Else
    Dim hash = password.Hash(pw)
    web.Write(web.Html(hash))
End If
```

Regeln:

- `Secure Dim name` und `Secure Dim name = ausdruck` sind zulässig, auch mit
  mehreren Namen. Arrays, `Const`, `Public` und eine Kombination mit anderen
  Anweisungen werden abgelehnt.
- Jeder Wert, der aus einem geschützten Ausdruck entsteht, bleibt geschützt:
  Zuweisungen, Verkettungen, Funktionsparameter, Rückgabewerte, Array- und
  Map-Elemente sowie Schleifenvariablen über geschützte Werte.
- Nur `Len`, `IsEmpty`, `password.Hash`, `password.Verify` und
  `password.NeedsRehash` gelten als unkritische Verarbeitung. Hashes dürfen
  ausgegeben werden, Klartextpasswörter nicht. CSRF-Tokens und Session-IDs
  sind keine automatischen Geheimnisse und dürfen wie bisher ausgegeben
  werden, solange sie nicht selbst als `Secure` deklariert sind.
- Geschützte Werte dürfen nicht an `web.Write`, `web.Html`, `web.Render`,
  `web.RenderFile`, die Formularhilfen (`web.TextBox`, `web.TextArea`,
  `web.Input`, `web.Hidden`, `web.CheckBox`, `web.RadioButton`,
  `web.ListBox`, `web.ComboBox`, `web.Button`, `web.Label`), `web.Redirect`,
  `web.SetHeader`, `web.SetCookie`, `Print`/`Println`, `debug.Assert` oder
  `debug.AssertEquals` übergeben werden. Solche direkten Ausgaben lehnt
  bereits die Übersetzung mit einer Zeilenangabe ab.
- Die statische Prüfung ist eine Absicherung, keine Garantie. Dynamische
  Pfade wie `web.TextBox("password")` ohne Wert oder indirekte
  Datenbank-/Dateizugriffe kann sie nicht sehen. Deshalb prüft VBXW zur
  Laufzeit zusätzlich die tatsächliche Ausgabe.
- Laufzeitprüfung: Die Antwort wird vollständig gepuffert. Enthält Body,
  Header, Cookie oder Redirect-Ziel einen geschützten Wert, wird die gesamte
  Antwort verworfen, ein Sicherheitsereignis ohne den Wert protokolliert und
  neutral `500` ausgeliefert. `Print`-Ausgaben werden vor der Weitergabe an
  Konsole bzw. Debug-Log geprüft und bei einem Treffer blockiert;
  Fehlerprotokolle werden redigiert. Das Zugriffsprotokoll maskiert
  vertrauliche Query-Parameter (`password`, `token`, `secret`, `apikey` usw.).
- Geschützte Werte gelten nur für die aktuelle Anfrage. Jede Anfrage besitzt
  einen eigenen Speicher; parallele oder aufeinanderfolgende Anfragen sehen
  keine fremden Geheimnisse.
- Erkannt werden mindestens der Rohwert, HTML-escaped, URL-kodiert sowie
  JSON-/JavaScript-escaped. Beliebige weitere Transformationen (etwa
  Verschlüsselung oder eigene Kodierungen) sind nicht abgedeckt.
- Kurze Werte (unter acht Zeichen) werden nur als eigenständiger Wert erkannt,
  nicht als Teilstring, um Fehlalarme zu vermeiden.
- Passwortfelder sollen mit `type="password"` und `POST` arbeiten und nicht
  über Query-Strings übertragen werden. Die vorhandenen Formularhelfer
  übernehmen wie bisher einen gesendeten Wert in den HTML-Quelltext, wenn kein
  expliziter Wert angegeben ist. Die `Secure`-Kennzeichnung ändert das
  Verhalten normaler, ungeschützter Formulare nicht; ein geschützter Wert, der
  auf diesem Weg erneut ausgegeben würde, wird von der Laufzeitprüfung
  blockiert.

## 8. Tests

- `vbxw`: Routing, Methoden, `HEAD`/`OPTIONS`, `405` mit `Allow`,
  Pfadparameter, kodierte Schrägstriche, statische Dateien, Dotfiles,
  Pfadausbruch, Symlink-Ausbruch, Start/Shutdown, TLS, Panikschutz,
  Konfigurationsprüfung.
- `vbxw/configfile`: Standardwerte, Standardports 80/443, ausdrücklicher
  Port, relative Pfade zur Konfigurationsdatei, unbekannte Felder, weitere
  Daten nach dem JSON, ungültige Adresse/Port/Dauer/Log-Stufe/Body-Limit,
  fehlendes Dokumentenverzeichnis sowie unvollständige und fehlerhafte
  TLS-Angaben; zusätzlich Containerbetrieb: Erkennung über
  `VBXW_CONTAINER=1`, Standardwerte, Umgebungsvariablen, TLS-Pflichtangaben,
  Log-Ziel und die internen Listener.
- `cmd/vbxw`: Optionen und Befehle in beliebiger Reihenfolge, `-config` in
  beiden Schreibweisen, Hilfe, Version und Fehlerfälle; zusätzlich
  Container-Konfigurationsquelle, Protokollziel, Health-Endpunkt sowie
  gemeinsamer Start und geordnetes Beenden mehrerer Listener.
- `vbxw/service`: Windows-Dienst und -Handler, systemd-Unit, launchd-Daemon
  und Ereignisprotokoll sind plattformspezifisch übersetzt und geprüft.
- `vbxw/vbxhtml`: Ausführung eingebetteter Blöcke, gemeinsame Variablen,
  frische Seitenvariablen je Anfrage, Zeilenenden, Anfrage-/Formulardaten,
  Status, Header, Cookies, Redirect, Kompilier- und Laufzeitfehler,
  Zeilenzuordnung, `#use`, abgelehntes `api`-Modul, statische Dateien,
  `index.html`, `404`/`405`, `HEAD` mit `Content-Length`, leere Seite,
  Neuladen nach Dateiänderung, Body-Limit, Includes/Partials,
  Formularelemente mit Validierung, CSRF-Schutz mit Session-Bindung,
  Query-Ablehnung, deaktiviertem Modus sowie Fragmente und Ereignisdaten;
  `Secure Dim`-Syntax, Datenflussanalyse, Ausgabesenken, Laufzeitprüfung von
  Body/Headern/Cookies/Redirects, kodierte Formen, kurze Werte,
  Anfrage-Isolation und Regressionen ohne Kennzeichnung.
- `vbxw/web`: Kontext je Anfrage, Wiederherstellung des vorherigen Zustands
  und serialisierte Ausführung bei parallelen Aufrufen, Formularelemente,
  Escaping, Auswahllisten, Mehrfachwerte, Validierungsregeln, CSRF-Token und
  -Methoden sowie Ereignis- und AJAX-Erkennung.
- `vbxw/namespaces/web`: Registrierung und Verhalten der `web.*`-Builtins mit
  und ohne Webserver-Kontext, Formularbindung, Validierung und Ereignisse.
- `stdlib`: Die allgemeine Standardbibliothek enthält keine `web.*`-Builtins;
  ein eigener Test sichert diese Trennung ab. Zusätzlich: Argon2id
  hashen/verifizieren, individuelles Salt, Parameter auslesen, `NeedsRehash`,
  ungültige Eingaben und keine Passwortausgabe in Logs.

## 9. Stand der Entwicklungsphasen

| Phase | Inhalt | Stand |
|---|---|---|
| 1 | HTTP/HTTPS, Start/Shutdown, Request/Response, Routing, GET/POST, statische Dateien, Fehlerbehandlung | umgesetzt |
| 2 | VBX-Runtime, `<vbx>`-Erkennung, Trennung von HTML und Code, Ausführung, Request-Daten, Kontext je Anfrage, Fehlerbehandlung | umgesetzt |
| 3 | HTML und Templates, Layouts und Komponenten | umgesetzt (`vbx:include`, Partials, `web.Render`/`web.RenderFile`) |
| 4 | Formulare und Eingaben, Komponenten, Validierung | umgesetzt (`web.Form*`, Formularelemente, `web.Validate`/`web.ValidateAll`) |
| 5 | Sessions und Ereignisse, AJAX, Teilaktualisierung | umgesetzt (Sessions, `web.Event`/`IsEvent`, benannte Fragmente) |
| 6 | Sicherheit: Authentifizierung, CSRF/XSS, TLS, Uploads | umgesetzt (CSRF-Token, Upload-Absicherung, Session-Cookie mit Secure/SameSite, `Secure Dim` mit statischer und Laufzeitprüfung) |
| 7 | JSON-Endpunkte, Datenbank, Middleware, Uploads, mehrere Anwendungen, Caching | offen |
| 8 | Betrieb auf Windows, Linux, macOS und Docker, Deployment | teilweise (Windows-/Linux-Dienst, Docker-Image und Compose umgesetzt; Laufzeittest auf Docker und macOS-Build fehlen, JIT nur amd64) |

## 10. Offene Punkte

- `darwin`-Implementierungen in `stdlib` und JIT-Unterstützung über amd64 hinaus für den Betrieb unter macOS; dadurch ist die launchd-Integration derzeit nicht im vollständigen `cmd/vbxw` nutzbar.
- JSON-Endpunkte und eigene APIs (Phase 7): keine Middleware/JSON-Backend implementiert.
- Datenbankanbindung (Phase 7): nicht implementiert.
- Middleware (Phase 7): nicht implementiert.
- Mehrere Anwendungen und Websites (Phase 7): nicht implementiert.
- Caching (Phase 7): nur leichter Cache im `Site.cache map`, keine erweiterte Middleware.
- Erweiterte Komponenten und Datenbindung (Phase 7): nicht implementiert.
- Deployment-Dokumentation für Produktionsbetrieb (Phase 8): Container- und Dienstbefehle vorhanden, aber keine vollständige Deployment-Anleitung (Benutzer, Rechte, Firewall, Zertifikatserneuerung).
- Docker-Image und `compose.yaml` sind vorhanden, wurden aber noch nicht auf einer Docker-Installation gebaut und betrieben. Offen sind der praktische Nachweis von JIT unter dem Standard-Sicherheitsprofil, Healthcheck, TLS über Compose, Persistenz und SIGTERM-Shutdown.
- TLS: Zertifikatsdateien werden beim Start geprüft und geladen; automatische Erneuerung, HSTS und erweiterte TLS-Optionen fehlen.
- HTML-Escaping: bereits vorhanden via `html/template`.
- Secure-Kennzeichnung vertraulicher Variablen (`Secure Dim`): umgesetzt für
  VBXW (statische Datenflussanalyse und Laufzeitprüfung); Architektur und
  Grenzen in [Secure-Kennzeichnung in VBXW.md](<../Secure-Kennzeichnung in VBXW.md>).
