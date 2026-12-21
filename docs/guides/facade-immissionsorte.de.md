# Fassaden-Immissionsorte: vom Ort zum Pegel am Fenster

English: [facade-immissionsorte.md](facade-immissionsorte.md)

Diese Anleitung zeigt, wie Immissionsorte an Fassaden und Fenstern gesetzt, belegt und gerechnet
werden. Die Regeln mit Fundstellen stehen in
[facade-receivers.md](../research/facade-receivers.md), alle Felder in
[geojson-schema-v1.md](../geojson-schema-v1.md).

## 1. Gebiet importieren

```bash
aconiq init --name Studie --crs EPSG:25832
aconiq import --from-osm "<Süd>,<West>,<Nord>,<Ost>"
aconiq import --from-lgln "<Süd>,<West>,<Nord>,<Ost>"
aconiq validate
```

Der OSM-Import liefert Straßen und Gebäude. In Niedersachsen ersetzt der LGLN-Import danach die
Gebäude in seinem Ausschnitt durch LoD2-Gebäude. Ausschnitte werden in Grad (WGS84) angegeben.
Beide Importe gehören vor das Setzen der Punkte: Eine Fassadenverknüpfung nennt ihr Gebäude über
dessen Feature-ID und geht verloren, wenn das Gebäude ersetzt wird.

Prüfen Sie Verkehrsmengen, Fahrbahnoberflächen und Gebäudehöhen, bevor Sie einen Pegel verwenden.
Importierte Höhen können geschätzt sein (`height_source`), und OSM enthält keine Verkehrszahlen.

Ein Projekt zu einem echten Ort enthält personenbezogene Daten. Es gehört, wie jedes Foto, in kein
Repository ([data-handling.md](../policies/data-handling.md)).

## 2. Immissionsorte setzen

**Stationen entlang der Fassaden** brauchen nur die Geometrie. Jede Fassade der genannten Gebäude
erhält Punkte im angegebenen Abstand, je Geschoss einen; Brandwände erhalten keine. Für den Abstand
gibt es keinen Vorgabewert.

```bash
aconiq run --standard rls19-road --receiver-mode facade \
  --facade-building "Musterstraße 1" --facade-spacing-m 5 --allow-unconfirmed
```

`--facade-building` nimmt eine Feature-ID oder eine Adresse und darf mehrfach vorkommen.
`--facade-courtyard` ergänzt die Fassaden eines aus dem Grundriss ausgesparten Innenhofs. Dessen
Wände schirmen ab und reflektieren, wo es auch die Außenwände des Gebäudes tun. Eine Durchfahrt lässt
sich nicht abbilden: Der Hof gilt als ringsum geschlossen.

**Fenster** ersetzen die Stationen ihrer Fassade durch je einen Punkt pro _schutzbedürftigem_
Fenster. Sie werden in der Karte gezeichnet oder als Liste importiert:

```csv
id,building,edge,u_m,sill_z_m,width_m,height_m,sensitive,review_status
schlafzimmer,Musterstraße 1,1,2.0,7.3,1.2,1.5,true,proposed
```

```bash
aconiq import --windows fenster.csv
```

`edge` ist der Index der Fassade im kanonischen Umriss des Gebäudes, `u_m` der Abstand der linken
Fensterkante vom Anfang der Fassade, `sill_z_m` die Höhe der Brüstung über Grund. In der Karte öffnet
**Fassadenansicht** am gewählten Gebäude jede Fassade mit ihrer Himmelsrichtung; dort lassen sich
Fenster zeichnen, verschieben und in der Größe ändern.

Die Lage des Punkts hängt von der Norm ab:

| Norm         | Abstand zur Fassade     | Höhe am Fenster            | Ohne Fenster              |
| ------------ | ----------------------- | -------------------------- | ------------------------- |
| `rls19-road` | 0,05 m                  | Fensteroberkante + 0,2 m ¹ | Geschossdecke je Geschoss |
| `schall03`   | 0 m (auf der Fassade)   | Fensteroberkante + 0,2 m   | Geschossdecke je Geschoss |
| `iso9613`    | 0,5 m (TA Lärm A.1.3 a) | Fenstermitte               | kein Punkt                |

¹ Aus Schall 03 übernommen und als übernommen vermerkt: RLS-19 bindet die Geschossdecke nicht an das
Fenster.

## 3. Belegen

Ein Fenster kann festhalten, woran es erkannt wurde. Legen Sie in der Fassadenansicht ein Foto unter
die Fassade und klicken Sie deren vier Ecken an: unten links, unten rechts, oben rechts, oben links,
von außen gesehen. Ein darüber gezeichnetes, verschobenes oder bestätigtes Fenster vermerkt den
SHA-256 des Fotos und diese Ecken. Das Foto selbst bleibt im Browser-Tab. Ist `height_m` die
Firsthöhe, liegen die oberen Ecken über der Traufe und müssen geschätzt werden.

Zulässig sind eigene Fotos, Pläne des Auftraggebers und Bildmaterial mit passender Lizenz. **Google
Maps und Street View dürfen keine Quelle sein**: Ihre Bedingungen verbieten, Daten daraus
abzuleiten. Ein Agent darf über `aconiq mcp` Fenster vorschlagen, aber nur, wenn der Server mit
`--photo-transmission` gestartet wurde, also mit der vermerkten Entscheidung, dass das Bild an ihn
übermittelt werden darf.

## 4. Bestätigen

Ein Fenster beginnt als Vorschlag, sofern seine Liste nichts anderes angibt. Vergleichen Sie es mit seinem Beleg und setzen Sie **Prüfung**
auf _Bestätigt_ oder _Abgelehnt_; ein abgelehntes Fenster setzt keinen Punkt. Setzen Sie
**Schutzbedürftig** für die Fenster schutzbedürftiger Räume. Die Prüfhinweise der Ansicht markieren
Fenster, die der Geometrie widersprechen.

Eine normative Berechnung lehnt unbestätigte Punkte ab, ebenso Punkte mit angenommener
Geschosshöhe. `--allow-unconfirmed` rechnet trotzdem und vermerkt ihre Anzahl in Provenienz und
Bericht. Erzeugte Stationen bleiben immer Vorschläge; eine Berechnung mit ihnen braucht die Option.

## 5. Rechnen und lesen

Gerechnet wird wie in Schritt 2. Die Immissionsorttabelle nennt zu jedem Punkt Gebäude, Fassade und
Geschoss, die ID nennt das Fenster. `aconiq export` schreibt den Bericht.

An einem Punkt mit Fassadenverknüpfung lässt die Berechnung weg, was die Norm dort nicht zählt:

- RLS-19: Wege, deren **letzte** Reflexion an der eigenen Fassade liegt.
- Schall 03: **jeden** an ihr reflektierten Weg.
- Beide: Wege, die den Punkt durch ein Gebäude erreichen, von der Innenseite einer Wand oder durch
  das eigene Haus. Die Fassade schirmt den eigenen Punkt auch nicht ab, und ein Punkt bis 0,05 m
  hinter ihr und zwischen ihren Enden, wie ihn gerundete Koordinaten hinterlassen, wird auf ihr
  gerechnet; ein Punkt jenseits eines Endes bleibt, wo er steht.

Eigene Fassade sind die verknüpfte Kante und die Kanten desselben Gebäudes in ihrer Ebene. Die
Fassade eines Nachbarn reflektiert weiterhin. Ein Punkt ohne Verknüpfung, von Hand gesetzt oder aus
SoundPLAN importiert, erhält nichts davon: Vor einer reflektierenden Wand liegt er zu hoch, nach Schall 03 genau auf
ihr viel zu niedrig.

Nach einem erneuten Gebäudeimport meldet `aconiq reattach-facades` gebrochene Verknüpfungen und
ordnet sie mit `--apply` als erneut zu bestätigende Vorschläge neu zu.

## Was das Ergebnis aussagt

- **Bestätigt** heißt: Eine Person hat die Lage mit dem Beleg verglichen. Es heißt **nicht**, dass
  der Raum hinter dem Fenster im rechtlichen Sinne schutzbedürftig ist. Das folgt aus der Nutzung
  und den geltenden Regeln und bleibt Feststellung der bearbeitenden Person.
- **Schutzbedürftig** ist diese Feststellung, von einer Person eingetragen. Kein Import und kein
  Agent leitet sie aus einem Bild ab.
- **Der Beleg** zeigt, aus welchem Bild eine Lage abgelesen wurde, nicht, dass das Bild aktuell oder
  das Gebäude seither unverändert ist.
- **Vollständigkeit** wird nicht behauptet. Eine Fassade, die niemand angesehen hat, hat keine
  Fenster.
