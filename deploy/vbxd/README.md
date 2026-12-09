# VBXD im Container – Beispiel

Dieses Verzeichnis enthält die Konfiguration und ein minimales Dienstprogramm
für `compose.vbxd.yaml` im Repository-Hauptverzeichnis.

## Voraussetzungen

- Docker mit Compose (Linux/amd64)
- Go zum Bauen des VBXD-Images und des Beispielprogramms
- Der Beispiel-API-Schlüssel im Verzeichnis `secrets/vbxd`

## 1. Linux-Programm bauen

Die `.vbb`-Datei ist an Ziel-OS und Architektur gebunden. Für den Container
muss sie für Linux/amd64 erzeugt werden:

Im Repository-Hauptverzeichnis:

```powershell
go run ./cmd/vbxc build linux deploy/vbxd/BeispielDienst.vb -o deploy/vbxd/BeispielDienst.vbb
```

Unter Linux entsprechend mit der gebauten VBXC-Binary:

```bash
go build -o vbxc ./cmd/vbxc
./vbxc build linux deploy/vbxd/BeispielDienst.vb -o deploy/vbxd/BeispielDienst.vbb
```

## 2. API-Schlüssel anlegen

Im Container wird `authentication.sec=false` verwendet, weil die geschützte
Windows-Schlüsselablage (DPAPI) unter Linux nicht verfügbar ist. Der Schlüssel
wird als Datei gelesen:

```powershell
New-Item -ItemType Directory -Force secrets\vbxd | Out-Null
# Einen zufälligen Schlüssel erzeugen und speichern:
-join ((48..57) + (65..90) + (97..122) | Get-Random -Count 40 | ForEach-Object { [char]$_ }) |
    Set-Content -NoNewline secrets\vbxd\api-key.txt
```

```bash
mkdir -p secrets/vbxd
head -c 32 /dev/urandom | base64 | tr -d '\n' > secrets/vbxd/api-key.txt
```

Die Datei darf nicht in die Versionsverwaltung gelangen (`/secrets/` ist in
`.gitignore` eingetragen).

## 3. Container starten

```bash
docker compose -f compose.vbxd.yaml up -d --build
```

Status und Health:

```bash
docker compose -f compose.vbxd.yaml ps
curl http://127.0.0.1:8080/healthz
# Antwort: ok
```

Geschützte Beispielroute:

```bash
curl -H "Authorization: Bearer $(cat secrets/vbxd/api-key.txt)" \
     http://127.0.0.1:8080/api/status
```

Logs:

```bash
docker compose -f compose.vbxd.yaml logs -f
```

Beenden:

```bash
docker compose -f compose.vbxd.yaml down
```

## Verzeichnisse und Persistenz

| Ort | Zweck |
|---|---|
| `deploy/vbxd` | Konfiguration und `.vbb` (read-only in den Container eingebunden) |
| `secrets/vbxd` | API-Schlüsseldatei (read-only) |
| Volume `vbxd_data` | persistente Anwendungsdaten (`/var/lib/vbxd`) |
| Volume `vbxd_logs` | Datei-Logs (`/var/log/vbxd`) |

Die Named Volumes bleiben bei `docker compose down` erhalten. Zum Löschen
zusätzlich `-v` verwenden.

## Hinweise

- Der Container läuft als unprivilegierter Benutzer `10001`.
- `api.bind` steht im Beispiel auf `0.0.0.0:8080`, damit die API innerhalb des
  Containers erreichbar ist. Die Veröffentlichung auf dem Host ist in
  `compose.vbxd.yaml` standardmäßig auf `127.0.0.1` beschränkt.
- `stop_grace_period` ist größer als `shutdown_timeout`; `docker stop` löst den
  kontrollierten Shutdown über SIGTERM aus.
- Für einen anderen Port müssen `api.bind`, `ports` und der Healthcheck
  gemeinsam angepasst werden.
