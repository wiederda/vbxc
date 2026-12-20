# Windows-Schnellstart: Manuell gestartete VBX-Dienste

Bei Windows-Diensten mit dem Starttyp **Manuell** kann es bei aktiviertem Schnellstart zu einem unerwarteten Verhalten kommen.

Wenn ein solcher Dienst beim Herunterfahren von Windows noch läuft, kann er beim nächsten Einschalten weiterhin laufen. Windows stellt beim Schnellstart die gespeicherte Kernel-Sitzung wieder her, anstatt einen vollständigen Systemstart durchzuführen.

Das betrifft sowohl **VBXD** als auch **VBXW**.

Dabei gilt:

- Der Dienst wird nicht regulär beendet.
- `OnStop` und `OnShutdown` werden nicht ausgeführt.
- Der Dienst läuft nach dem Einschalten mit seinem bisherigen Prozesszustand weiter.
- Der Starttyp **Manuell** verhindert dieses Verhalten nicht.

**Empfehlung:** Wenn ein manuell gestarteter Dienst beim nächsten Einschalten nicht weiterlaufen soll, muss er vor dem Herunterfahren manuell gestoppt oder der Windows-Schnellstart deaktiviert werden.

## Schnellstart deaktivieren

1. Windows-Systemsteuerung öffnen.
2. **Hardware und Sound → Energieoptionen** aufrufen.
3. **Auswählen, was beim Drücken von Netzschaltern geschehen soll** öffnen.
4. **Einige Einstellungen sind momentan nicht verfügbar** anklicken.
5. **Schnellstart aktivieren (empfohlen)** deaktivieren.
6. Änderungen speichern.