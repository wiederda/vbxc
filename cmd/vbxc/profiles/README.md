# Runtime-Profile (Build-Ausgabe)

Dieser Ordner enthält die eingebetteten Runtime-Profile für Standalone-Programme.
Die Dateien werden **nicht** im Repository gepflegt, sondern bei der Erstellung
von VBXC gebaut:

```bash
go run ./cmd/vbxprofiles
```

Aufbau:

```
profiles/windows_amd64/core
profiles/windows_amd64/net
profiles/windows_amd64/db
profiles/windows_amd64/media
profiles/windows_amd64/full
profiles/linux_amd64/...
```

`vbxc build <ziel> <quelle.vb> --standalone` wählt das kleinste Profil, das alle
benötigten Namensräume enthält, und bettet den Maschinencode ein. Fehlen die
Profile, meldet der Standalone-Build das mit einem Hinweis auf diesen Ordner.
