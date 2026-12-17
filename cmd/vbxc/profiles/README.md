# Runtime-Profile (Build-Ausgabe)

Dieser Ordner enthält die eingebetteten Runtime-Profile für Standalone-Programme.
Die Dateien werden **nicht** im Repository gepflegt, sondern bei der Erstellung
von VBXC gebaut:

```bash
go run ./cmd/vbxprofiles
```

Aufbau:

```text
profiles/runtime.zst    solid-komprimiertes zstd-Archiv mit allen Profilen
profiles/manifest.json  Offsets, Größen und SHA-256-Prüfsummen
```

Das Archiv enthält genau acht Profile, jeweils für Windows und Linux/amd64:

```text
windows/core, linux/core, windows/net, linux/net,
windows/db,   linux/db,   windows/full, linux/full
```

Die Reihenfolge ist fest. Sie legt die Offsets im Manifest fest und sorgt dafür,
dass das Linux-Profil auf das unmittelbar vorhergehende Windows-Profil
zugreifen kann.

## Manifest

`manifest.json` beschreibt den unkomprimierten Datenstrom des Archivs:

```json
{
  "format": 1,
  "compression": "zstd",
  "window": 67108864,
  "entries": [
    {
      "id": "windows/core",
      "target": "windows",
      "profile": "core",
      "offset": 0,
      "size": 6415872,
      "sha256": "…"
    }
  ]
}
```

- `offset` ist der Beginn des Profils im **unkomprimierten** Datenstrom. Das
  erste Profil beginnt bei `0`; jedes weitere folgt unmittelbar auf das
  vorhergehende (`offset` = vorheriger Offset + vorherige Größe).
- `size` ist die Anzahl der unkomprimierten Profilbytes.
- `sha256` ist die Prüfsumme dieser Bytes.
- `window` ist die zstd-Fenstergröße, mit der das Archiv erzeugt wurde
  (64 MiB).

## Erzeugung

`vbxprofiles` baut jedes Profil mit Go (`GOOS`/`GOARCH=amd64`, `CGO_ENABLED=0`)
und schreibt die Rohdaten in ein temporäres Verzeichnis. Anschließend werden sie
in der oben genannten Reihenfolge in einen einzigen zstd-Stream geschrieben
(`SpeedBestCompression`, 64-MiB-Fenster, Encoder-Concurrency 1). Das Archiv und
das Manifest werden atomar ersetzt. Die früheren Einzeldateien
(`<ziel>_amd64/<profil>.gz`) werden entfernt.

Die Erzeugung ist deterministisch: gleiche Profildaten ergeben dasselbe Archiv
und dasselbe Manifest.

Mit `-targets` lässt sich der Bau für Entwicklungszwecke auf eine Plattform
beschränken, zum Beispiel `-targets linux`. Das Archiv enthält dann nur die
Profile der angegebenen Plattformen. Für eine vollständige VBXC-Version beide
Plattformen bauen (Standard).

`build/profiles.sh` ruft dieses Werkzeug auf; `build/build.sh` führt es vor dem
Bau von VBXC aus. `build/test_build.sh` baut keine Profile, sondern bettet den
vorhandenen Stand aus diesem Ordner ein.

## Verwendung

`vbxc build <ziel> <quelle.vb> --standalone` wählt das kleinste Profil, das alle
benötigten Namensräume enthält, liest genau dieses Profil sequenziell aus dem
Archiv, prüft Größe und SHA-256 und bettet es ein. Fehlen Archiv oder Manifest,
meldet der Standalone-Build das mit einem Hinweis auf diesen Ordner.
