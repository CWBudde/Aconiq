# Schall 03 Konformitätserklärung — Aconiq

Status: DRAFT — Eisenbahn Strecke + Straßenbahnen + Rangier- und Umschlagbahnhöfe + Reflexionen + Abschirmung scope (Phase 20 + 20a + 20b + 20c + 20d)

## Software

- Name: Aconiq
- Module: `schall03`
- Module version: `anlage2-2014-strecke-v1` (stamped as `model_version` on every normative run over Strecken only); `anlage2-2014-strecke-rangier-v1` on a normative run whose scene includes a Rangier- oder Umschlagbahnhof
- License: MIT

## Standard

- Standard: Schall 03 (Anlage 2 zu §4 der 16. BImSchV)
- Full title: Berechnung des Beurteilungspegels für Schienenwege
- Legal basis: 16. BImSchV (Verkehrslärmschutzverordnung)
- Source document: Anlage 2 zu §4 der 16. BImSchV (amtliches Werk per §5 UrhG — normative coefficients embeddable directly)

## Scope

### Supported (Phase 20 — Eisenbahn Strecke)

**Emission chain (Gl. 1–2)**

- Fz-Kategorien 1–10 (Eisenbahn), full Beiblatt 1 normative data
- Multi-Teilquelle per Fz: up to 11 sub-sources per vehicle category at 3 height levels (0 m, 4 m, 5 m above SO)
- Speed factor per source type (Rollgeräusch, aerodynamisch, Aggregat, Antrieb) — Table 6
- Track corrections c1 for Fahrbahnarten (Schwellengleis reference, feste Fahrbahn, feste Fahrbahn mit Absorber, Bahnübergang) — Table 7
- Surface corrections c2 (büG, Schienenstegdämpfer, Schienenstegabschirmung) — Table 8
- Bridge corrections K_Br and K_LM for types 1–4 — Table 9, applied to Teilquellen 1 and 2 only, with the Table 7 rows 1–4 Fahrbahnart corrections suppressed on bridges per Nr. 4.6 ("Korrekturen für Fahrbahnarten nach Tabelle 7 Zeile 1 bis 4 sind nicht anzusetzen")
- Curve noise Auffälligkeitskorrektur K_L / K_LA (r < 300 m, 300–500 m, ≥ 500 m) — Table 11
- 19 standard Zugarten with factory compositions — Table 4

**Propagation chain (Gl. 8–16)**

- Geometrical divergence A_div (Gl. 11)
- Atmospheric absorption A_atm (Gl. 12, octave-band α — Table 17)
- Ground attenuation A_gr = A_gr,B + A_gr,W (Gl. 13): land absorption (Gl. 14) and water body correction (Gl. 16)
- Solid angle correction D_Ω (Gl. 9)
- Directivity D_I (Gl. 8)
- Line source integration: track subdivided into Teilstücke; energetic summation over subsegments

**Barrier diffraction (Gl. 18–26)**

- Single and double barrier: A_bar per Gl. 18–19
- Path difference z (Gl. 25 for parallel edges, Gl. 26 for non-parallel)
- Meteorological correction K_met (Gl. 23–24)
- Multiple diffraction factor C₃ (Gl. 22)
- Reflective barrier correction D_refl (Gl. 20), restricted per Gl. 20 to reflective walls at d_s ≤ 5 m with an absorbing base
- D_z caps on the way over the top: 20 dB (single barrier), 25 dB (double barrier); none on the ways round the sides (deviation 8)
- The ways over and round the obstacles add up (Gl. 29), and an obstacle counts in an octave band only if it is wider than the wavelength (Gl. 17)
- Low noise walls (Nr. 6.5): a wall piece less than 2 m from the nearest track axis whose top stands more than 0.5 m and less than 1.0 m above that track's rail is computed with that height reduced by 30 percent, for shielding and reflection; buildings never
- C₂ = 40 (normative value for Strecke)

**Assessment (Gl. 29–34)**

- Beurteilungspegel L_r,Tag and L_r,Nacht (Gl. 33–34)
- K_S = 0 dB (Schienenbonus abolished for Eisenbahnen since 2015 amendment)
- Indicators: L_p,Aeq,Tag, L_p,Aeq,Nacht (unrounded), L_r,Tag, L_r,Nacht

### Supported (Phase 20a — Nr. 5 Schallemissionen von Straßenbahnen)

**Emission chain — Straßenbahnen (Nr. 5.1–5.3)**

- Fz-Kategorien 21–23 (Beiblatt 2): Fz 21 Niederflurfahrzeuge, Fz 22 Hochflurfahrzeuge, Fz 23 U-Bahn-Fahrzeuge — full normative a_A and Δa_f per Teilquelle
- Speed factors embedded per Teilquelle via `B *BeiblattSpectrum` — Table 14 (Straßenbahn-specific b-values for Rollgeräusch, aerodynamisch, Aggregat, Antrieb)
- Track type corrections c1 for Straßenbahn Fahrbahnarten (3 types) — Table 15
- Bridge corrections K_Br for Straßenbahn bridge types (5 types) — Table 16
- Speed clamp (Nr. 5.3.2): effective speed floor of 50 km/h applied when operating speed < 50 km/h, Straßenbahn segments only ✓
- Extent of the speed clamp (Nr. 5.3.2): scoped to Weichen, Kreuzungen und Haltestellen an Strecken plus 25 m on either side, declared per segment via `features` and applied by splitting the segment at the zone boundaries; a segment declaring no features keeps the clamp over its whole length ✓
- Permanently slow section exception (Nr. 5.3.2): sections with dauerhaft v ≤ 30 km/h use v = 30 km/h instead of clamping to 50 km/h (`PermanentlySlow` flag) ✓
- Curve noise penalty (Nr. 5.3.2): K_L = +4 dB for curve radii r < 200 m ✓

**Assessment (Gl. 37–38)**

- Gl. 37–38 for Straßenbahnen use the same formula structure as Gl. 33–34; supported via the existing Beurteilungspegel pipeline
- K_S = 0 dB. The Schienenbonus was abolished by the 11. BImSchG-Änderungsgesetz (BGBl. 2013 I S. 1943), effective 2019-01-01 for Straßenbahnen — the same amendment that removed it for Eisenbahnen in 2015.

### Unterstützt (Phase 20b — Nr. 4.8 Rangier- und Umschlagbahnhöfe)

#### Beiblatt 3 — Schallquellen

- Kurvenfahrgeräusch (Linienschallquelle j=1, r ≤ 300 m) ✓
- Gleisbremsengeräusch — 9 Varianten (i=2 bis i=10, L_WA 72–110 dB) ✓
- Retardergeräusch Verzögerungsstrecke (Punktschallquelle i=11, L_WA=90 dB) ✓
- Retardergeräusch Beharrungsstrecke (Linienschallquelle j=2, L_WA=62+10·lg(n_ret)) ✓
- Retardergeräusch Rangieren auf Beharrungsstrecke (Linienschallquelle j=3, L_WA=72+10·lg(n_ret)) ✓
- Hemmschuhauflaufgeräusch (Punktschallquelle i=12, L_WA=95 dB) ✓
- Auflaufstoßgeräusch — modern (i=13, L_WA=78 dB) und klassisch (i=14, L_WA=91 dB) ✓
- Anreißen/Abbremsen loser Wagen (Linienschallquelle j=4, L_WA=75 dB) ✓

#### Emissionsberechnung

- Gl. 3: Einzelschallquelle (Punktschallquelle) ✓
- Gl. 4: Linienschallquelle ✓
- Gl. 5: Flächenschallquelle (Aggregation) ✓ — nur als Bibliotheksfunktion; Flächenschallquellen werden nicht in die Szene gestellt und nicht ausgebreitet
- Gl. 6: Teilstück einer Linienschallquelle → Punktpegel ✓
- Gl. 7: Teilfläche einer Flächenschallquelle → Punktpegel ✓ — nur als Bibliotheksfunktion
- Tabelle 11, Zeilen 4 bis 13: K_L als K_k von Gl. 3 und Gl. 4 ✓ — Kurvenfahrgeräusch 6 dB; Zulaufbremse, Talbremse TW ohne oder mit Segmenten, Richtungsgleisbremse TWE einseitig mit Segmenten, Talbremse FEW 6 dB; Talbremse TW mit GG-Segmenten und schalloptimierte Bremse 3 dB; Schraubenbremse 3 dB; alle drei Retardergeräusche 3 dB (Zeile 9 „gilt auch für Rangierfahrten über Retarderstrecken“); Hemmschuhaufläufe 6 dB; Auflaufstöße 3 dB mit moderner, 6 dB mit älterer Technik; Anreißen und Abbremsen 6 dB
- K_LA = −3 dB nach Tabelle 11 Spalte D ✓ — als ausdrückliche Angabe je Quelle („Reibmodifikatoren“, Festlegungen zu Tabelle 11, Spalte D); zulässig nur für die Zeilen 4 bis 6, an jeder anderen Quelle wird sie abgewiesen
- Schraubenbremse: L_WA gilt nach Beiblatt 3 für ein Bremselement von ca. 1,2 m; die Zahl der Elemente ist eine Angabe der Quelle, und ihre Leistungen addieren sich (+10·lg n_Elemente)
- Ereigniszahlen: die Ereignisse je Stunde jeder Quelle sind Angaben des Anwenders. Die Aufteilung der Hemmschuh- und Auflaufstoßereignisse auf die Drittel der Gleisharfe (15, 25 und 60 Prozent, Festlegungen zu Tabelle 10, Zeilen 8 und 9) nimmt Aconiq nicht vor; wer die Punktquellen setzt, setzt sie mit ihren Zahlen

#### Tabelle 10, Zeilen 2, 3 und 5 — Fahrbewegungen und Abdrücken nach Beiblatt 1

- Fahrbewegungen in Einfahr-, Richtungs-, Nachordnungs- und Ausfahrgruppe sowie in Autoreisezuganlagen (Zeilen 2 und 3) ✓ — als Gleis mit Fahrbewegungen (`TrackSegment` mit `rangier`), dessen Betriebsangaben die Fahrbewegungen sind. Nach Nr. 3.3 („Fahrbewegungen … von Rangierfahrten werden nach Nummer 3.2 berücksichtigt“) ist das eine Linienschallquelle nach Gl. 1 und Gl. 2; jede Fahrbewegung ist ein Ereignis, n_Fz ist die Zahl der Fahrbewegungen je Stunde mal der Zahl der Fahrzeuge dieser Kategorie im Verband.
  - **70 km/h** in allen Teilen des Bahnhofs, gleich welche Geschwindigkeit Fahrzeuge oder Gleis zulassen (Festlegungen zu Tabelle 10). Ein solches Gleis nimmt keine eigene Geschwindigkeit an: `speed_kph` der Fahrbewegung, `strecke_max_kph`, `is_station` und die Straßenbahn-Angaben nach Nr. 5.3.2 werden abgewiesen, nicht überschrieben.
  - **Teilquellen**: das Rollgeräusch (m = 1 bis 4) jedes Fahrzeugs sowie Aggregat- und Antriebsgeräusch (m = 8 bis 11) der Lok, jeweils in Höhenbereich 1 und 2. „Der Lok“ liest Aconiq als die angetriebenen Fahrzeugkategorien nach Tabelle 3 (Fz 1, 3 bis 8); die Aggregate nicht angetriebener Wagen (Fz 2 und 9, Fz 10 hat keine) zählen nicht. Für die Zugarten der Tabelle 4 macht das bei 70 km/h höchstens 0,04 dB für lokbespannte Züge und 0 dB für Güterzüge aus; nur für ICE- und Thalys-Verbände, die in einem Rangierbahnhof nicht verkehren, bis zu 0,10 dB (**mindernd**).
  - **Aerodynamische Teilquellen** (m = 5 bis 7) nennt die Festlegung nicht; sie zählen nicht. Bei 70 km/h tragen sie für jede Zugart der Tabelle 4 höchstens 0,006 dB zur Emission bei.
  - Korrekturen für Fahrbahnart (c1, Tabelle 7), Fahrflächenzustand (c2, Tabelle 8) und Brücken (K_Br, K_LM, Tabelle 9) gelten wie auf einer Strecke; sie hängen nicht von der Geschwindigkeit ab.
  - **Keine Kurvenkorrektur nach Tabelle 11, Zeilen 1 bis 3**: Kurvenfahrgeräusch im Rangierbahnhof ist die Beiblatt-3-Quelle mit Zeile 4. Ein Kurvenradius an einem Gleis mit Fahrbewegungen wird abgewiesen.
  - Nicht zu berücksichtigen sind nach der Festlegung die Rollgeräusche der abzudrückenden Güterwagen und der abdrückenden Lok sowie der vom Ablaufberg ablaufenden Güterwagen. Das ist eine Angabe des Anwenders: wer die Fahrbewegungen einträgt, lässt diese weg. Aconiq kann sie von anderen nicht unterscheiden.
- Abdrücken (Zeile 5) ✓ — als Linienschallquelle entlang des Abdrückwegs (`RangierSource` der Art `abdruecken`) in Höhenbereich 2 (h_s = 4 m): Gl. 1 und Gl. 2 nach Beiblatt 1 für die abdrückende Lok, **Fz 7 oder 8** (andere werden abgewiesen), mit den Aggregat- und Antriebsteilquellen in Höhenbereich 2 — m = 8 für die E-Lok, m = 8 und m = 10 für die V-Lok —, ohne Roll- und aerodynamische Teilquellen. n ist die Zahl der Abdrückvorgänge je Stunde, eine Lok je Vorgang. Die **Abdrückgeschwindigkeit ist eine Pflichtangabe**: Anlage 2 nennt keine, und ohne sie (oder mit 0, negativ, NaN) wird die Quelle abgewiesen. `RangierNotes` meldet je Quelle Lok und Geschwindigkeit. Tabelle 11 hat keine Zeile für das Abdrücken, und Nr. 4.9 setzt K_L nur auf die Teilquellen 1 und 2; es wird kein K_L angesetzt. Korrekturen nach Tabellen 7 bis 9 erreichen keine der gezählten Teilquellen.
- Beide sind Quellen der Tabelle 10: keine Richtwirkung, C₂ = 20, und ihr Beitrag zählt zum Rangierbahnhofanteil von Gl. 35–36, nicht zum Streckenanteil.

Zwei Lücken, die Aconiq offenlegt statt sie zu schließen (`NormativeScene.RangierNotes` meldet sie je Quelle):

- **Gummiwalkbremse**: Beiblatt 3 führt sie (i = 8), Tabelle 11 hat keine Zeile für sie. Sie wird mit K_L = 0 dB gerechnet (**mindernd**, soweit ihr Geräusch auffällig ist).
- **Anreißen und Abbremsen**: Beiblatt 3 bezieht L_W'A = 75 dB auf eine Rangiergruppe von 20 Wagen (400 m Länge). Aconiq setzt den Wert unverändert an, ohne Umrechnung auf andere Gruppen oder Längen.

#### Ausbreitungsberechnung

Quellen in Rangier- und Umschlagbahnhöfen (`NormativeScene.RangierSources` und die Gleise mit Fahrbewegungen) laufen durch dieselbe Ausbreitungsrechnung wie die Teilstücke einer Strecke: Teilstücke nach Gl. 6 wie bei einer Strecke (höchstens 10 m), D_Ω, A_div, A_atm, A_gr über dem Geländemodell der Szene (Gl. 15, Abweichung 4), die Wege über und um die Hindernisse (Nr. 6.5, Abweichung 8), Spiegelquellen bis zur 3. Ordnung (Nr. 6.6). Die Quellhöhe ist h_s nach Beiblatt 3 bzw. Tabelle 10 über der SO/FO der Quelle; ein Gleis mit Fahrbewegungen hat die Höhenbereiche 1 und 2 von Beiblatt 1 (0 m und 4 m). Es gibt genau zwei Unterschiede:

- Keine Richtwirkung D_I für Quellen in Rangier- und Umschlagbahnhöfen ✓ — weder auf dem direkten Weg noch als D_Ir einer Spiegelquelle (Gl. 28)
- Schirmmaß mit C₂ = 20 (statt C₂ = 40 für Strecken) ✓ — in D_z (Gl. 21) jedes Wegs: über die Oberkante, um die Seitenkanten und auf Spiegelwegen. Die Grenze von 20 und 25 dB gilt wie bei Strecken nur über die Oberkante.
- Gl. 30: Immissionspegelberechnung (energetische Summation aller Quellbeiträge, Tag und Nacht getrennt) ✓

#### Beurteilung

- Gl. 35–36: Kombinierter Beurteilungspegel (Rangierbahnhof + Strecke) ✓
- Gl. 35–36 addieren K_S ausschließlich zum Streckenanteil, nicht zum Rangierbahnhofanteil ✓. Der Wert ist K_S = 0 dB: der Schienenbonus wurde durch das 11. BImSchG-Änderungsgesetz (BGBl. 2013 I S. 1943) abgeschafft — für Eisenbahnen zum 01.01.2015, für Straßenbahnen zum 01.01.2019. Die Termstruktur bleibt erhalten, der Zuschlag ist null.
- Eine Szene mit Strecken und Quellen in Rangier- und Umschlagbahnhöfen liefert je Immissionsort den Streckenanteil (Gl. 29), den Rangierbahnhofanteil (Gl. 30) und die Summe nach Gl. 35–36 (`NormativeReceiverLevels`). Eine Szene ohne Rangierbahnhofquellen rechnet bit-identisch wie zuvor; eine Szene nur aus Rangierbahnhofquellen ist zulässig.

#### Nachweis

Die Kette für Rangier- und Umschlagbahnhöfe ist **nur gegen Handrechnungen geprüft** (`rangier_test.go`, `rangier_movement_test.go`): K_L je Zeile von Tabelle 11, C₂ = 20 gegen C₂ = 40 an einer Wand mit den drei Wegen von Hand, keine Richtwirkung an einer gedrehten Linienquelle, die Summe zweier Quellen nach Gl. 30, die Anteile und die Summe nach Gl. 35–36, h_m über Gelände wie bei einer Strecke, eine Spiegelquelle an einer Wand; für Tabelle 10 Zeilen 2, 3 und 5 eine Fahrbewegung (E-Lok und Güterwagen) und ein Abdrückvorgang (V-Lok) nach Gl. 1 und Gl. 2 von Hand, die Abweisung jeder anderen Geschwindigkeit als 70 km/h und eines Abdrückens ohne Geschwindigkeit, und die Anteile neben einer Strecke. Es gibt keine amtliche Testaufgabe und keinen Vergleich mit einer anderen Software.

#### Software-Version

`phase20b-normative-rangierbahnhof-v3`

### Unterstützt (Phase 20c — Nr. 6.6 Pegelerhöhung durch Reflexionen)

- Table 18: Absorptionsverlust an Wänden (4 Wandoberflächentypen: hart, Gebäude, absorbierend, hoch absorbierend) ✓
- Gl. 27: Fresnel-Zonenprüfung der Mindestabmessung des Reflektors (bei 63 Hz), an jedem Reflexionspunkt eines Wegs ✓
- Gl. 28: Schallleistungspegel der Spiegelschallquelle (L*WA + D*ρ + D_Ir) ✓
- Reflexionen bis einschließlich 3. Ordnung ✓
- Spiegelpunktgeometrie ✓ — ein Weg zählt nur, wenn er von der Quelle bis zum Immissionsort konstruierbar ist: jeder Reflexionspunkt liegt auf seiner Wand, beide Teilstrecken liegen auf derselben Seite der Wand und bei Gebäuden auf deren Außenseite (Abweichung 3)
- Ausbreitungsberechnung entlang des Reflexionsweges (Gl. 8–16) ✓
- Energetische Summation von direktem und reflektiertem Beitrag (Gl. 29) ✓

#### Software-Version

`phase20c-normative-reflections-v1`

### Unterstützt (Phase 20d — Nr. 6.5 Abschirmung durch Hindernisse)

- Abschirmung durch Hindernisse (Gl. 18–26) im Ausbreitungsweg ✓ — mit den Lesarten und Grenzen aus Abweichung 8.
- Niedrige Schallschutzwände (Nr. 6.5) ✓ — für Wände mit 1,0 m > h_LSW > 0,5 m und d_s < 2 m zur nächstgelegenen Gleisachse wird die Höhe h_LSW über der Schienenoberkante für die Ausbreitungsrechnung um 30 Prozent reduziert. Beide Grenzen gehören, wie im Text, nicht dazu: eine Wand mit h_LSW von genau 0,5 m oder 1,0 m oder im Abstand von genau 2 m behält ihre Höhe. Aconiq liest die Regel so:
  - **h_LSW** ist die Höhe der Wandoberkante über der Schienenoberkante: Gelände unter der Stelle der Wand, die dem Gleis am nächsten ist, plus `height_m` der Wand, minus `elevation_m` des nächstgelegenen Gleises. Verläuft die Wand parallel zum Gleis, ist sie ihm auf einer ganzen Strecke gleich nah; das Gelände wird dann in der Mitte dieser Strecke abgelesen, gleich in welcher Richtung Wand und Gleis gezeichnet sind und wie das Gleis in Abschnitte geteilt ist. Als gleich nah gilt, was weniger als 1 µm weiter entfernt ist (`geo.HullCollinearToleranceM`), und die Abstände werden auf jeder Rechnerarchitektur gleich gerundet. Ohne DGM ist das Gelände die Bezugsebene 0; auf ebenem Boden mit der Schiene auf Geländehöhe ist h_LSW also `height_m`, und neben einer Schiene 2 m über Gelände ist eine 2,8 m hohe Wand eine niedrige. Hat das DGM unter diesem Punkt keine Höhe, bleibt die Wand unverändert. Der Wandfuß bleibt, wo er ist; gerechnet wird die Wand mit `height_m` − 0,3·h_LSW über Grund.
  - **d_s** wird je Wandstück gemessen (je Kante eines `barrier`-Features), vom nächstgelegenen Punkt des Stücks zur nächstgelegenen Gleisachse. Gleisachse ist jedes Gleis mit Fahrbewegungen: eine Strecke ebenso wie ein Gleis mit Fahrbewegungen in einem Rangier- oder Umschlagbahnhof (Tabelle 10, Zeilen 2 und 3). Die übrigen Quellen eines Rangierbahnhofs sind keine Gleisachse — weder die Punkt- und Linienquellen nach Beiblatt 3 (Bremsen, Retarder, Kurvenfahrgeräusch) noch der Abdrückweg, dessen Rollgeräusch Tabelle 10 ausnimmt; liegt eine solche Quelle auf einem Gleis mit Fahrbewegungen, ist dieses Gleis die Achse. Ein Stück, das nur mit einem Ende in die 2-m-Zone reicht, ist ganz eine niedrige Wand; ein Stück derselben Wand, das sich vom Gleis entfernt, behält seine Höhe. Liegen zwei Gleise gleich nah, entscheidet das erste des Modells.
  - **Die geminderte Höhe gilt für Abschirmung und Reflexion.** Eine reflektierende niedrige Wand reflektiert mit derselben geminderten Höhe (l_min in Gl. 27); die Breite nach Gl. 17 folgt aus der neuen Höhe. Die Sockelhöhe h_abs (Gl. 20) bleibt unverändert, und die Eingabeprüfung liest die gebaute Höhe.
  - **Gebäude** sind keine Schallschutzwände und werden nie gemindert. Ein Gebäude erkennt Aconiq allein an `building_ref` an seinen Wandtafeln und Wänden. Die CLI setzt es für jedes `building`-Feature; wer eine Szene als Bibliotheksaufruf oder JSON-Szenario selbst zusammenstellt, muss es an den Tafeln eines Gebäudes angeben, sonst wird ein niedriges Gebäude nah am Gleis wie eine Wand gemindert.
- Mindestbreite eines Hindernisses (Gl. 17) ✓ — ein Hindernis zählt in einem Oktavband nur, wenn es quer zur Verbindungslinie von Quelle und Immissionsort breiter ist als die Wellenlänge, bei 63 Hz also breiter als 5,40 m. Gemessen wird das ganze Hindernis, nicht die einzelne Wandtafel, und auf einem Spiegelweg quer zu der Teilstrecke, auf der es steht. Zählt es in einem Band nicht, so ist es in diesem Band nicht da, weder für den Weg über die Oberkante noch für die Wege um die Seiten.
- Gummibandmethode (Upper Convex Hull) zur Auswahl maßgeblicher Beugungskanten ✓ — eine Kante, die weniger als 1 µm über der Geraden zwischen ihren Nachbarn steht, gilt als auf ihr liegend und wird nicht gewählt (`geo.HullCollinearToleranceM`). Liegt sie genau darauf, entschied zuvor die letzte Rundung zwischen Einfach- und Doppelbeugung; im CI-safe-Fall `b5_reflective_barrier` (Quelle auf 4 m, Schirmkanten auf 5 m und 6 m im Abstand von 10 m) wählte die Rundung die mittlere Kante für einzelne Teilstücke, auf amd64 und arm64 für verschiedene. Der Fall steigt damit um 0,011 dB.
- Einfachbeugung und Mehrfachbeugung (C₃ nach Gl. 22), über die Oberkante begrenzt auf D_z ≤ 20 dB und D_z ≤ 25 dB ✓
- Seitliche Beugung (Gl. 18) ✓ — je ein Weg links und rechts um alle Hindernisse des Ausbreitungswegs zusammen, um so viele Seitenkanten, wie ein gespanntes Seil im Grundriss berührt
- Energetische Summe der Wege über die Oberkante und um die beiden Seiten je Oktavband (Nr. 6.5 Anmerkung 2, Gl. 29) ✓ — bis Dezember 2026 rechnete Aconiq nur den am wenigsten gedämpften dieser Wege und lag damit zu niedrig, wo mehrere ähnlich viel Schall durchlassen
- D_refl-Korrektur nach Gl. 20 ✓ — ausschließlich für reflektierende Schallschutzwände im Abstand d_s ≤ 5 m mit absorbierendem Sockel der Höhe h_abs; absorbierende Wände und Wände mit d_s > 5 m behalten ihre volle Abschirmwirkung (Gl. 20 Anmerkung 5). Die Eigenschaft „reflektierend“ wird über das Feld `reflective` je `BarrierSegment` gesetzt; ohne Angabe gilt die Wand als absorbierend.
- e nach Bild 6 als Laufweglänge zwischen erster und letzter Schirmkante (e = e₁ + e₂ + e₃ …), nicht als Sehne zwischen den äußeren Kanten ✓
- Meteorologische Korrektur K_met (Gl. 23–24) ✓
- Barriereattenuation auf direkten Ausbreitungswegen ✓
- Barriereattenuation auf reflektierten Ausbreitungswegen, entlang ihrer tatsächlichen Teilstrecken ✓ (Abweichung 3)
- Einheitliche Szenen-API: `ComputeNormativeReceiverLevelsWithScene(receiver, segments, walls, barriers)` ✓
- Geschlossene Gebäudegrundrisse als abschirmende Hindernisse ✓ — der Strahl durchstößt Vorder- und Rückwand, die Gummibandmethode behält beide Kanten, e ist die Gebäudetiefe und es gilt die Doppelbeugung nach Gl. 22 mit D_z ≤ 25 dB.
- Wandtafeln mit gemeinsamer `ObstacleID` bilden ein Hindernis ✓ — das Seil läuft um das ganze Hindernis und nie um einen Punkt zwischen zwei Tafeln, an dem der Weg durch das Hindernis hindurch führte. Ein `BarrierSegment` ohne `ObstacleID` ist ein Hindernis für sich.
- Eine reflektierende Fläche schirmt ihre eigene Reflexion nicht ab ✓ — der Reflexionspunkt, an dem eine Teilstrecke endet und die nächste beginnt, ist keine Beugungskante. Das gilt unabhängig von der `ObstacleID`. Alle übrigen Wände des reflektierenden Gebäudes schirmen wie jedes andere Hindernis.

#### Software-Version

`phase20d-normative-barrier-diffraction-v2`

## Reachability from the CLI

Everything checkmarked above is library behaviour. What a user gets from
`aconiq run --standard schall03` depends on which of two chains the run
resolves to, and the two are not variants of one another.

| `schall03_engine` | Chain                                                                                      | `compliance_boundary`                  |
| ----------------- | ------------------------------------------------------------------------------------------ | -------------------------------------- |
| `auto` (default)  | Normative when the model carries `schall03_operations` or `schall03_yard_kind`; else fails | see below                              |
| `normative`       | Same, but fails rather than resolving anything else                                        | see below                              |
| `preview`         | `BuiltinDataPack()` — invented spectra, **not** Schall 03                                  | `baseline-preview-no-normative-tables` |

A normative run is stamped by what its scene computes:

| Scene                                                                                       | `model_version`                   | `compliance_boundary`                                        |
| ------------------------------------------------------------------------------------------- | --------------------------------- | ------------------------------------------------------------ |
| Strecken only                                                                               | `anlage2-2014-strecke-v1`         | `anlage2-2014-strecke-eisenbahn-strassenbahn`                |
| Any source of a Rangier- oder Umschlagbahnhof (`schall03_yard_kind`) or yard movement track | `anlage2-2014-strecke-rangier-v1` | `anlage2-2014-strecke-rangierbahnhof-eisenbahn-strassenbahn` |

The resolved engine, model version and compliance boundary are written to
`provenance.json` and `run-summary.json` for every run; the preview chain also
writes a warning line to `run.log`. Before 28 August 2026 the CLI reached the
preview chain unconditionally while stamping a normative-sounding model version
beside a preview compliance boundary, so this document's checkmarks described
code no `aconiq run` invocation could reach. See PLAN.md Priority 2.

### Reachable from the CLI today

- Eisenbahn and Straßenbahn Strecken: full emission chain, propagation chain,
  barrier diffraction and reflection, driven from GeoJSON `source` features
  carrying `schall03_operations` (see `docs/geojson-schema-v1.md`).
- Shielding from `barrier` features and, unconditionally, from `building`
  features: every edge of the footprint, courtyards included, becomes a wall
  panel of the building's height, and all panels of one footprint form one
  obstacle. Reflection stays opt-in — from `barrier` features
  marked `schall03_reflective` and from `building` features marked
  `schall03_reflecting_wall` — because it raises levels for every model that
  never asked for it.
- The Nr. 5.3.2 substitution extent, from `schall03_track_features` on the
  `source` feature — the Weichen, Kreuzungen und Haltestellen the 50 km/h
  substitute speed is scoped to.
- **Rangier- und Umschlagbahnhöfe (Nr. 4.8, Tabelle 10).** A `source` feature
  carrying `schall03_yard_kind` is a Beiblatt 3 source or Abdrücken, and a track
  carrying `schall03_yard_movements: true` is a yard movement track (Tabelle 10
  rows 2 and 3, Beiblatt 1 at 70 km/h); see the `schall03_yard_*` vocabulary in
  `docs/geojson-schema-v1.md`. A model of a yard alone runs. Such a run is stamped
  `anlage2-2014-strecke-rangier-v1` /
  `anlage2-2014-strecke-rangierbahnhof-eisenbahn-strassenbahn`, and `run.log`
  records the notes of `RangierNotes` (Gummiwalkbremse with K_L = 0 dB,
  Anreißen und Abbremsen unscaled, the Abdrück speed and loco). Its receiver
  table carries the total L_r of Gl. 35–36 (`LrDay`, `LrNight`) and, beside
  it, the shares it is formed from: `LpAeqDayStrecke` and `LpAeqNightStrecke`
  (Gl. 29) and `LpAeqDayRangier` and `LpAeqNightRangier` (Gl. 30), K_S being
  added to the Strecke share only. A share with no contribution at a receiver
  is written as -999 dB, the sentinel the totals use for silence. The raster
  keeps the two totals, and `provenance.json` names the six-column
  `indicator_order`. `run-summary.json` carries a `schall03_rangier` block: the
  Rangier sources by kind, the yard movement tracks, the Tabelle 11 row, K_L
  and K_LA each Rangier source is
  computed with (per source, because the row depends on the brake and the
  Rangiertechnik), the notes, and the statement that the yard chain is
  checked by hand calculation only. How many sources of other standards the
  run left out is the summary's top-level `left_out_source_count`, as on every
  Schall 03 run. The report shows the shares beside L_r and all of that in a
  section of its own. A Strecke-only run writes neither the
  shares nor the block, and its receiver table, raster and output hash are
  unchanged. The yard chain is checked by hand calculation only (see
  Evidence).

### Library-only, not reachable from the CLI

- **Flächenschallquellen (Gl. 5, Gl. 7)** of a Rangier- oder Umschlagbahnhof
  are library functions only; no scene places them.
- **Measured vehicle data (Nr. 9).** `measured_vehicle.go` accepts it; no input
  format carries it.

### Not yet supported (deferred)

| Feature                                  | Reason deferred |
| ---------------------------------------- | --------------- |
| Section 9 measurement-based vehicle data | Out of scope    |

## Evidence

- CI-safe test suite: repo-authored synthetic scenarios covering emission (straight track, bridge, bridge combined with Feste Fahrbahn, a 40 km/h Eisenbahn line, Straßenbahn, Straßenbahn Langsamfahrstelle, Straßenbahn Haltestellenbereich), propagation (free field, two-receiver distance check, water body, single barrier, barrier plus reflecting wall, a wall whose ends let more through than its top, a three-edge barrier scene, a reflective barrier reaching Gl. 20's D_refl, a closed building footprint whose front and back wall form the double edge of Gl. 22), and full assessment including Straßenbahn full-chain
- Suite location: `backend/internal/qa/acceptance/schall03/testdata/ci_safe_suite.json`
- No official conformance test suite exists for Schall 03; comparison with hand-calculated reference values used for unit tests

## Tolerances

- Comparison tolerance for golden snapshot tests: 0.0001 dB (numerical identity)
- Expected precision for real calculations: within 0.1 dB of hand-calculated reference values

## Known limitations and deviations

1. **Line source integration step**: Subsegment length is variable (auto-computed from track geometry); this may introduce minor numerical differences vs. implementations using a fixed step. Results converge to the same value as step length decreases.
2. **Ground absorption**: Both A_gr,B (land, Gl. 14) and A_gr,W (water body, Gl. 16) are implemented. The water body fraction is specified per `TrackSegment` via `water_body_fraction_w` (0–1), which is a simplification: in a full terrain model, water fractions would be computed per propagation path.
3. **Spiegelwege und Abschirmung auf Spiegelwegen (Gl. 27–28 in Kombination mit Nr. 6.5)**: Die frühere Abweichung — Hindernisse wurden nicht mitgespiegelt, geprüft wurde nur das letzte Teilstück richtig — ist geschlossen. Spiegelquellen-Reflexionen werden bis zur 3. Ordnung berücksichtigt; gesucht wird über alle Wandfolgen, und ein Weg zählt genau dann, wenn er konstruierbar ist (Nr. 6.6) und jede seiner Wände Gl. 27 genügt. D_Ir blickt entlang der tatsächlichen ersten Teilstrecke.
   Abgeschirmt wird der Weg entlang seiner tatsächlichen Teilstrecken, von der Quelle über die Reflexionspunkte zum Immissionsort. Für jede Teilstrecke werden dazu nicht die Hindernisse gespiegelt, sondern Quelle und Immissionsort; das ist dieselbe Rechnung im aufgefalteten Bild. Die Kanten aller Teilstrecken bilden in ihrem Abstand entlang des Wegs **eine** Beugung nach Nr. 6.5. Ein Schirm hinter der reflektierenden Wand, den nur der Strahl der Spiegelquelle trifft, wirkt nicht.

   Die Anlage zeichnet nur eine einzelne Reflexion (Bild 8). Für Wege mit mehreren Reflexionen und für ihre Abschirmung liest Aconiq sie so:
   - **Gl. 27 an jeder Wand**: d_so ist der Laufweg von der Quelle bis zu diesem Reflexionspunkt, d_or der verbleibende Laufweg bis zum Immissionsort, β der Reflexionswinkel dort.
   - **Ecken und Fugen**: Fallen zwei aufeinanderfolgende Reflexionspunkte in einer Ecke zusammen, ist das kein Weg. Trifft ein Weg 2. oder 3. Ordnung genau die Fuge zweier Wandstücke, zählt er einmal; eine einzelne Reflexion genau auf der Fuge zählt für beide Stücke.
   - **Seitliche Beugung am reflektierenden Gebäude**: Auf den Teilstrecken vor und nach der Reflexion zählen nur Ecken, die vor der Ebene der reflektierenden Wand liegen (mehr als 0,05 m), etwa die eines vorspringenden Flügels. Der Schall ist vor der Wand; um eine Ecke dahinter führt kein Weg. Bei jedem anderen Hindernis zählt eine Seitenkante wie auf dem direkten Weg, auch wenn sie hinter dieser Ebene liegt.
   - **Seitliche Beugung über mehrere Teilstrecken**: Die Hindernisse aller Teilstrecken liegen im aufgefalteten Bild nebeneinander. Dort wird links und rechts je ein Seil um sie gespannt, wie auf dem direkten Weg (Abweichung 8).

4. **Mittlere Höhe des Ausbreitungswegs h_m (Gl. 14/15)**: Gl. 15 definiert h_m = S/d, mit S der Fläche zwischen dem Ausbreitungsweg und dem Geländeprofil (Bild 4). Bis zu dieser Änderung führte Aconiq für die Schall-03-Ausbreitung kein Geländeprofil mit und wertete stattdessen den **ebenen Sonderfall** aus, bei dem die Fläche unter dem geradlinigen Weg Quelle–Immissionsort ein Trapez ist und S/d exakt auf (h_g + h_r)/2 zusammenfällt — unabhängig davon, was zwischen den beiden Enden tatsächlich liegt. Da h_m in Gl. 14 mit negativem Vorzeichen steht, bedeutet ein zu großes h_m **zu wenig** Bodendämpfung und damit einen zu hohen Pegel, bis die Begrenzung auf ≥ 0 dB greift und die Bodendämpfung vollständig entfällt.

   Die Abweichung ist geschlossen, **soweit ein Geländemodell vorliegt**. S/d zerfällt in zwei unabhängig bildbare Mittelwerte: die mittlere Höhe des geradlinigen Wegs über der Bezugsebene, also (h_g + h_r)/2, abzüglich der mittleren Geländehöhe über derselben Ebene. Letztere wird je Paar (Teilstück × Immissionsort) einmal aufgelöst als

   > (Geländehöhe unter dem Teilstück + Geländehöhe unter dem Immissionsort) / 2 + mittlere Erhebung des Geländes über dieser Sehne

   (`terrain.MeanRiseAboveChord`, nomineller Abtastschritt 25 m). Das Gelände wird dabei gegen die eigenen beiden Endpunkte gemessen und nicht absolut, sodass ein DGM seine **Form** und nicht seinen Höhenbezug beisteuert. Die Höhe unter dem Immissionsort ist dessen `TerrainZ` (Abweichung 10), die unter dem Teilstück ein DGM-Wert an dessen Grundrisspunkt — ausdrücklich **nicht** `elevation_m`, denn das ist die Schienenoberkante und nicht der Grund darunter. h_m wird bei 0 m begrenzt: Gl. 15 kennt keinen Weg unterhalb des mittleren Geländes, und eine Extrapolation ließe die Klammer in Gl. 14 unbegrenzt wachsen; Gelände, das über den Weg steigt, ist ein Fall der Abschirmung nach Nr. 6.5 und nicht der Bodendämpfung.

   Wirkung, end-to-end über die CLI gemessen: an einem freistehenden Immissionsort 60 m neben der Strecke, unter dem der Weg eine 3 m tiefe Mulde quert, lag der bisherige ebene Ansatz **1,16 dB zu niedrig** (L_r,Tag 57,65 dB gegen 58,81 dB). Ein Geländerücken zwischen Quelle und Immissionsort wirkt in die Gegenrichtung.

   **Verbleibende Näherungen**, die diese Änderung nicht aufhebt:
   - Ohne Geländemodell — und ebenso für jeden Ausbreitungsweg, dessen beide Stützpunkte nicht **gemeinsam** im Raster liegen — fällt h_m auf den ebenen Sonderfall zurück. Der Bodenterm gilt ganz oder gar nicht: ein Weg, den das DGM nur an einem Ende erreicht, erhält keinen anteiligen Beitrag, denn `TerrainZ` ist nur dort eine Messung, wo das DGM den Immissionsort überdeckt (andernfalls tritt das Mittel der überdeckten Immissionsorte an seine Stelle, Abweichung 10), und die halbe Differenz zwischen diesem ersatzweisen Mittel und einem echten Rasterwert am Quellenende wäre eine Korrektur auf eine an keinem Ende gemessene Zahl. Das rechnet **bit-identisch** wie der bisherige Stand; eine Fehlstelle wird nicht als Höhe 0 gelesen. Ein normativer Lauf ohne DGM vermerkt beides in `run.log`.
   - Die Bezugsebene für D_Ω (Gl. 9), für d (Gl. 11/12) und für die Abschirmprüfung nach Nr. 6.5 bleibt **eben** (siehe Abweichung 10). Gl. 9 spiegelt die Quelle in einer Ebene, und Nr. 6.5 braucht zwei Endpunkthöhen in einem Bezugssystem; beide sind Endpunktgrößen und haben kein Profil, an dem sie sich ausrichten könnten. Insbesondere schirmt Gelände nicht ab: ein Damm oder eine Kuppe zwischen Quelle und Immissionsort erhöht die Bodendämpfung, erzeugt aber kein D_z. Das wirkt **erhöhend** auf den berechneten Pegel und damit zugunsten des Schutzguts.
   - Auf **Spiegelwegen** wird h_m über dem realen Korridor Teilstück → Immissionsort gemittelt, nicht über dem aufgefalteten Strahl. Der Ursprung eines aufgefalteten Strahls ist eine Konstruktion und kein Ort; das Gelände unter ihm ist Gelände, über das der Schall nie läuft. RLS-19 grenzt an derselben Stelle gleich ab (`hmRefl`).
   - Quellen in Rangier- und Umschlagbahnhöfen stehen auf demselben Gelände wie die Strecken: sie laufen durch dieselbe Ausbreitungsrechnung und erhalten h_m aus dem Geländemodell der Szene. Die frühere Einzelfunktion `ComputeYardPointSourceImmission`, die nur den ebenen Sonderfall kannte, ist entfernt.

5. **Lateral diffraction around a Seitenkante**: A way round the side climbs evenly from source to receiver along its length in plan view, which is the shortest way there is, and no corner is passed above the top of its obstacle. The standard specifies the geometry only through Gl. 25, Gl. 26 and Bild 5; this is the shortest-path reading of it.
6. **Extent of the Nr. 5.3.2 substitute speed**: Nr. 5.3.2 restricts the 50 km/h substitution to Weichen, Kreuzungen und Haltestellen an Strecken (each plus 25 m on either side). Aconiq models that extent: a `TrackSegment` may declare those features via `features` (`weiche`, `kreuzung`, `haltestelle`, each a point projected onto the track centerline), and the segment is split at the resulting zone boundaries — the 25 m either side of a feature carry the substitute speed, the stretches between them are computed at the real track speed. Overlapping zones are merged, and a feature more than 25 m from the centerline is rejected rather than projected onto a track it is not on. This deviation is closed.
   A segment that declares **no** features keeps the substitution over its whole length. That fallback is deliberate and is the one remaining deviation on this point: reading "no features declared" as "no substitution anywhere" would lower levels for every existing model without the modeller having said anything, and Anmerkung 1 to Nr. 5.3.2 justifies the raised speed by noise sources — Weichen, Isolier- und Schweißstöße, Beschleunigungs- und Bremsstrecken — that are not strictly confined to the listed lengths. The precision is therefore opt-in, and a model that declares its Weichen und Haltestellen gets the narrower, normative extent.
   `permanently_slow` and declared features are mutually exclusive and rejected together, because the "dauerhaft v ≤ 30 km/h" exception presupposes a section carrying no Weichen, Kreuzungen oder Haltestellen.
   The related deviation on the Eisenbahn side is closed: the 50 km/h floor is no longer applied to Eisenbahn segments. Nr. 4.3 prescribes no substitute speed below the 70 km/h that applies im Bereich von Personenbahnhöfen und Haltepunkten, which is implemented via the `is_station` flag; slow Eisenbahn lines are now computed at their real speed. The previous behaviour read 2.2 dB high at 1000 Hz and 5.5 dB high at 2000 Hz for a 30 km/h approach.
7. **Fahrbahnart default**: `FahrbahnartType` and `SFahrbahnartType` are numbered so that Schwellengleis — the reference track type of Nr. 4.4 and Nr. 5.4, carrying no c1 correction — is the zero value. A `TrackSegment` whose JSON omits `fahrbahn` or `s_fahrbahn` therefore receives no Tabelle 7 or Tabelle 15 correction. Before 28 August 2026 the zero value was Feste Fahrbahn (Eisenbahn) and straßenbündiger Bahnkörper (Straßenbahn), so an omitted field silently added +7/+3 dB Schiene and +1 dB Reflexion, respectively up to +8 dB at 1000 Hz. Scenario files no longer carry those ordinals at all: `fahrbahn`, `s_fahrbahn`, `surface` and the wall `surface` are read and written as names from the stable vocabulary (for example `schwellengleis`, `feste-fahrbahn`), and a bare JSON number is rejected with an error naming the accepted values. A file written against the old numbering therefore fails loudly instead of being misread, which is why no schema-version field or migration entry is needed for it.
8. **Wege über und um Hindernisse (Nr. 6.5, Gl. 17–19 und 29)**: Geschlossen ist die frühere Abweichung, dass je Seite nur eine Ecke zählte. Aconiq spannt jetzt im Grundriss je ein Seil links und rechts um alle Hindernisse, die den Weg verstellen. Alle Ecken, die es berührt, bilden eine Beugung: z ist der Umweg des Seils (Gl. 25/26), e die Strecke zwischen erster und letzter Ecke, und ab zwei Ecken gilt C₃ nach Gl. 22. Zusammen mit dem Weg über die Oberkante sind das bis zu drei Wege, deren Energien addiert werden. D_I, A_div, A_atm und A_gr sind für alle drei die der geraden Verbindung, auch wo ein Weg um die Seite in eine andere Richtung beginnt und länger ist.

   Der Text der Anlage lässt hier Fragen offen. Aconiq liest ihn so:
   - **Die Grenze von 20 und 25 dB gilt nur über die Oberkante.** Nr. 6.5 sagt, D_z „sollte“ bei dünnen und dicken Schallschirmen „in einem beliebigen Oktavband“ nicht größer angenommen werden, und nimmt die Wege um die Seiten nicht aus. Mit der Grenze ließe jedes Ende einer noch so langen Wand so viel Schall durch wie ihre Oberkante. Ohne sie ist der Pegel niedriger (**mindernd**): hinter einer 200 m langen und 4 m hohen Wand um 0,5 dB, hinter einer Wand von 2 km Länge und 6 m Höhe um 1,9 dB, hinter einer solchen Wand von 4 m Höhe und einer Häuserreihe um 4,1 dB. Für Quellen in Rangier- und Umschlagbahnhöfen gilt dasselbe; `ComputeAbarYard` ist dieselbe Formel mit C₂ = 20.
   - **Ein Weg je Seite um alle Hindernisse zusammen.** Lücken zwischen Hindernissen werden nicht als Durchgang gerechnet (**mindernd**). Eine Wand hinter einem Haus öffnet damit keinen Weg durch das Haus und umgekehrt.
   - **Ein Hindernis macht keinen Weg lauter.** Die Summe der Wege wird nicht kleiner als 0 dB angesetzt. Wo der Bodeneinfluss größer ist als D_z und die Seitenkanten nah sind, ergäbe sie bis zu −2,2 dB (**mindernd**).
   - **Hindernisse unter der Sichtlinie.** Besteht Sichtverbindung, versieht Nr. 6.5 z mit negativem Vorzeichen, und K_met ist 1 (Gl. 24). D_z nach Gl. 21 ist dann auf der Sichtlinie 10·lg 3 = 4,77 dB und fällt darunter stetig, bis es bei z = −2λ/C₂ den Wert 0 dB erreicht; darunter gilt 0 dB (Anmerkung 4). Ein Hindernis unter der Sichtlinie zählt in einem Oktavband, solange sein D_z dort über 0 dB liegt und es nach Gl. 17 breiter ist als λ, mit dem C₂ der Quellenart (40 für Strecken, 20 für Rangier- und Umschlagbahnhöfe). Überragt kein Hindernis die Sichtlinie, berührt das Gummiband keine Kante: Der Weg über die Oberkante führt dann über die eine Kante mit dem am wenigsten negativen z, als Einfachbeugung (C₃ = 1), mit A_bar nach Gl. 19. Die Wege um die Seiten werden wie über der Sichtlinie gerechnet, als Seil im Grundriss um die zählenden Hindernisse. Hebt sich eine Kante durch die Sichtlinie, ändert sich der Pegel stetig; bis Dezember 2026 sprang er dort um bis zu 4,77 dB. Hindernisse, deren D_z in keinem Oktavband über 0 dB liegt, werden nicht weiter betrachtet; das ändert kein Ergebnis.

   Das bleibt offen:
   - **Hindernisse, die nur der Umweg trifft**, zählen nicht, denn berücksichtigt werden nur Hindernisse auf der Verbindungslinie (**erhöhend**). Hinter einer geschlossenen Häuserzeile, deren Häuser einzelne Hindernisse sind, liegt der Pegel deshalb noch 2,7 dB über dem hinter einem gleich langen Haus; bis Dezember 2026 waren es 10,3 dB.
   - **Wege teils über, teils um Hindernisse** werden nicht gerechnet (**mindernd**).
   - **Buchten**: Steht die Quelle oder der Immissionsort in einer Bucht, die ein Hindernis auf einer Seite schließt, etwa im Hof eines U-förmigen Hauses, oder liefe das Seil durch einen Teil eines Hindernisses, der erst hinter einem der beiden Punkte auf die Verbindungslinie trifft, so gibt es auf dieser Seite kein Seil. Die Wege um ein solches Hindernis unterscheidet Aconiq dann nach ihrer Windungszahl: Schließt man einen Weg entlang der Verbindungslinie, so umläuft er das Hindernis eine bestimmte Anzahl von Malen, und Wege mit gleicher Zahl lassen sich ineinander überführen, ohne das Hindernis zu durchqueren. Je Windungszahl wird der kürzeste Weg über die Ecken des Hindernisses gesucht; die beiden kürzesten sind die Wege um seine beiden Seiten. Das ist auch dort der kürzeste Weg, wo er sich in eine Wand hineinwinden muss, die wie eine Spirale um Quelle oder Immissionsort läuft, wo ein freies Ende genau auf der Verbindungslinie liegt oder wo eine Ecke die Verbindungslinie überschreitet; der Pegel ändert sich dort stetig. Steht ein Immissionsort mit Fassadenverknüpfung auf der Ecke am Ende seiner Fassade, oder bis 0,05 m von ihr entfernt, wie es auch für die Seile als auf der Ecke gilt, und läuft die letzte Strecke eines solchen Wegs an der Flanke entlang zu ihm, so ist diese Ecke die letzte Beugungskante des Wegs, mit d_r = 0. Ein Immissionsort knapp vor der Fassade hat dort eine Beugungskante unmittelbar vor sich; der Pegel auf der Ecke ist der Grenzwert seines Pegels. Verglichen mit dem kürzesten Weg in Zufallsszenen stimmen beide Wege auf 10⁻⁹ überein (`pocket_ways_test.go`). Schließt ein Hindernis eine Seite, so gelten diese Wege für beide Seiten. Auf der Seite, die es schließt, wird das Seil um die übrigen Hindernisse gespannt; eine Seite, die kein solches Hindernis schließt, behält das Seil um alle. Jede Seite nimmt den längsten dieser Wege, und eine Ecke, an der zwei Hindernisse zusammenstoßen, ist so hoch wie das höhere. Läuft einer dieser Wege durch einen Teil eines weiteren Hindernisses, das noch keine Bucht schließt, der erst hinter einem der beiden Punkte auf die Verbindungslinie trifft, auf welcher Seite auch immer, so wird auch um dieses Hindernis nach Windungszahl gerechnet, und die Wege werden neu bestimmt, bis keiner mehr ein solches Hindernis so durchläuft. Auf welcher Seite der Teil liegt, entscheidet die Stelle, an der der Weg ihn schneidet. Liegt sie auf der Seite des Wegs, schließt das Hindernis diese Seite; lässt es sich nicht nach Windungszahl rechnen, zählt dort eine seiner Ecken. Liegt sie auf der anderen Seite, die ein gewundener Weg kreuzt, gilt dasselbe nur, wenn das Hindernis eine Ecke hat, die für den Weg dort stehen kann; sonst bleibt der Weg dieser Seite bestehen. Nach jeder Neubestimmung der Wege wird das wieder geprüft, auch für ein Hindernis, das schon eine Bucht schließt und dabei eine Ecke behält. Jeder dieser Wege geht aber nur um sein eigenes Hindernis oder um die übrigen: Der gewählte Weg kann durch ein anderes Hindernis laufen, auch durch eines, das selbst eine Bucht schließt. Er ist dann kürzer als der wahre Weg um alle (**erhöhend**); in Zufallsszenen mit zwei Hindernissen und einer Bucht bei drei von fünf Seiten (vorher bei neun von zehn). Bei einem einzelnen Hindernis kommt das nicht mehr vor (vorher bei vier von fünf Seiten). Der wahre Weg um alle zusammen ist mindestens so lang (**erhöhend**). Welche Hindernisse eine Bucht schließen, wird an den Seilen um alle Hindernisse entschieden, bevor ein Weg ersetzt wird; welches Ende die Quelle ist, ändert daran nichts mehr. Sind zwei Windungszahlen bis auf ein Milliardstel gleich lang, etwa weil sich ihre Wege nur im Umlaufsinn einer Schleife um einen Teil des Hindernisses unterscheiden, so gilt die, die auf dem Weg die Wege übrig lässt, die am wenigsten abschirmen: die kürzeren, bei gleicher Länge die um weniger Kanten, mit kürzerem e und größerem d_s·d_r (**erhöhend**); auch das hängt nicht davon ab, welches Ende die Quelle ist. In 200 000 Zufallsszenen mit zwei bis drei Wänden und Häusern stimmen beide Richtungen auf 10⁻⁹ dB überein (vorher wichen 49 Wege ab).

     Es bleibt:
     - Kreuzt oder berührt eine Wand sich selbst, zerfällt ein Hindernis in mehrere Teile, wie ein Gebäude auf einem Spiegelweg, von dem nur zählt, was vor der reflektierenden Wand steht, erreicht nur eine Windungszahl den Immissionsort, sind mehr als vier Windungszahlen gleich lang oder auf einem Weg mehr als 64 Wahlen zwischen gleich langen zu treffen, oder bräuchte die Suche auf einem Weg mehr als ihr festes Arbeitsbudget (2²⁹ Arbeitsschritte, gezählt als geprüfte Wandstücke und Ecken, durchlaufene Zellen des Suchrasters und Schritte der Suche, auf dem Entwicklungsrechner rund 3,5 s; erreicht etwa von einer Wand mit 20 000 Ecken, die im Zickzack an der Verbindungslinie entlangläuft, oder einem Block mit 20 000 Ecken, von keiner Szene der Tests und Benchmarks bis 3 000 Ecken), so zählt auf der geschlossenen Seite weiterhin eine Ecke dieses Hindernisses: bei einem geschlossenen die äußerste dieser Seite, bei einem offenen das freie Ende mit dem kleinsten Umweg. Der wahre Weg ist meist länger (**erhöhend**); an einer Wand, die sich wie eine Spirale windet, kann er kürzer sein (**mindernd**). Das Budget hängt nicht davon ab, welches Ende die Quelle ist; wie oft es überschritten wurde, steht als `schall03_pocket_budget_fallbacks` in `run.log` und in `run-summary.json`, wenn es vorkommt.

     Das Haus hinter der Fassade, auf der ein Immissionsort steht, bildet für eine Quelle davor keine Bucht: Ein Seil um einen Erker oder Flügel endet an der Fassade.

   - **Hindernisse unter der Sichtlinie neben einem, das sie überragt**: Überragt mindestens ein Hindernis die Sichtlinie, zählen die Hindernisse darunter nicht. Das Gummiband über die überragenden Kanten berührt sie ohnehin nicht, aber die Seile gehen nur um die überragenden Hindernisse (**erhöhend**, wo ein Seil um ein niedrigeres Hindernis länger wäre). Hebt sich eine Kante durch die Sichtlinie, während weitere Hindernisse unter ihr zählen, fallen diese aus den Seilen heraus, und der Pegel kann dort springen.
   - **Hindernisse unter der Sichtlinie über Wasser**: Über Wasser ist A_gr nach Gl. 16 negativ (bis −3 dB), und A_bar nach Gl. 19 ist D_z − D_refl − A_gr. Ein Hindernis unter der Sichtlinie schirmt deshalb kurz bevor es nicht mehr zählt (D_z → 0) noch um bis zu |A_gr| ab, danach um nichts. Sinkt seine Oberkante durch z = −2λ/C₂, springt der Pegel dort um bis zu 3 dB (**erhöhend**). Das betrifft nur Wege mit Wasseranteil; Gl. 19 sagt nichts darüber, wie der Wasserterm unter der Sichtlinie auslaufen soll.

   Amtliche Prüfaufgaben mit mehreren Wegen sind nicht bekannt. Belegt ist die Rechnung durch Handrechnung und durch den Vergleich der Seile und der Wege um Buchten mit dem kürzesten Weg in zufälligen Szenen (`side_ways_test.go`, `pocket_ways_test.go`).

   Gl. 20's D_refl wird auf Gebäudewände **nicht** angewendet: die Gleichung ist auf reflektierende Schallschutzwände mit absorbierendem Sockel beschränkt, und ein Wohnhaus ist keine Schallschutzwand. Gebäudetafeln tragen daher `Reflective: false`.
   Gitterimmissionsorte, die echt innerhalb eines Gebäudegrundrisses liegen, werden weiterhin berechnet und stehen weiterhin in der Immissionsorttabelle — dort von der einen Ringkante abgeschirmt, die ihr Strahl durchstößt. Im Ergebnisraster trägt ihre Zelle jedoch den Nodata-Wert −9999, und `run-summary.json` nennt ihre Anzahl als `grid_masked_cells`: der Wert an einem Punkt innerhalb eines Gebäudes ist kein Immissionsort, und eine Isophone durch das Gebäude beschriebe nichts. Punkte auf einer Fassade oder am Rand eines Innenhofs werden nicht maskiert, Punkte im Innenhof ebenfalls nicht. RLS-19 und alle übrigen Module verhalten sich gleich, denn die Maskierung geschieht einmal, vor der Wahl des Moduls (`cli.buildingNoDataCells`, `geo.MaskPointsInFootprints`).

9. **Das reflektierende Gebäude auf Spiegelwegen**: Die frühere Abweichung — alle Tafeln des reflektierenden Hindernisses wurden aus der Hindernisliste des Spiegelwegs entfernt — ist geschlossen. Jede Wand schirmt, auch die übrigen Wände des Gebäudes, an dem reflektiert wurde (Abweichung 3); liegt ein Reflexionspunkt auf der Innenseite einer Gebäudewand, entfällt der Weg an jedem Immissionsort.
   Für Innenhöfe, also Aussparungen im Grundriss, gilt dieselbe Rechnung. Zwischen Hof und Außenraum gibt es weder auf dem direkten Weg noch auf einem Spiegelweg eine seitliche Beugung, denn der Schall gelangt nur über das Dach hinein: Führt eine Teilstrecke in einen Hof oder aus ihm heraus, entfällt die seitliche Beugung für den ganzen Weg, auch an anderen Hindernissen. Verläuft eine Teilstrecke innerhalb eines Hofs, führen Wege um die Hindernisse im Hof herum, um das umgebende Gebäude aber nicht: Verstellt eine Ecke dieses Gebäudes die Teilstrecke, bleibt nur der Weg über das Dach. Eine Ecke eines Hofs ist nie eine Seitenkante für Schall, der außen am Gebäude vorbeiläuft.
   Es bleibt: Schließt ein Flügel des reflektierenden Gebäudes eine Seite, weil er dort an der Wand ansetzt, und steht auf dieser Seite noch etwas vor der Wand vor, so wird die äußerste Ecke davon als Umweg angesetzt, obwohl das Gebäude diesen Umweg versperrt. Das wirkt **erhöhend**.
10. **Bezugsebene der Ausbreitungsgeometrie (Gl. 9, Gl. 11/12, Gl. 14/15)**: `elevation_m` einer Strecke ist eine **absolute** Höhe — der SoundPLAN-Import schreibt die Z-Koordinate der Schienenoberkante hinein —, die Höhe eines Immissionsorts (`height_m`) dagegen eine Höhe **über dem Grund, auf dem er steht**. Bis zu dieser Änderung wurden beide Zahlen unmittelbar gegeneinander gerechnet: h_g ging als absolute Höhe in Gl. 9 und Gl. 14/15 ein, und d nach Gl. 11/12 war die Differenz zweier Zahlen aus verschiedenen Bezugssystemen. An einem Standort 400 m über NN ergab das h_m ≈ 204 m statt 3,75 m; die Klammer in Gl. 14 wurde negativ, die Begrenzung auf ≥ 0 dB griff und die **Bodendämpfung entfiel vollständig** (+4,1 dB). Zugleich wuchs d von 200,0 m auf 447,7 m und mit ihm A_div und A_atm (−7,0 dB). Beide Fehler wirken gegenläufig, im freien Feld verschob sich der Summenpegel deshalb nur um −2,7 dB. Die ungleich größere Wirkung hatte die **Abschirmung**: eine 4 m hohe Schallschutzwand steht einer Quelle in scheinbar 404 m Höhe nicht mehr im Weg, hinter der Wand lag der berechnete Pegel **7,0 dB zu hoch**.

    Die Ausbreitungsgeometrie wird jetzt gegen eine Grundebene gerechnet, deren absolute Höhe der Immissionsort mitführt (`ReceiverInput.TerrainZ`); die CLI belegt sie je Immissionsort aus dem importierten DGM, bilinear interpoliert zwischen den Mittelpunkten der Rasterzellen. Ob der Passpunkt der GeoTIFF-Datei die Ecke oder den Mittelpunkt einer Zelle bezeichnet, sagt deren `GTRasterTypeGeoKey`; fehlt die Angabe, gilt die Ecke (`PixelIsArea`, die Vorgabe des GeoTIFF-Formats). `h_g`, `h_r` und damit `D_Ω` und die Abschirmprüfung sind Höhen über dieser Ebene, `d` ist der Abstand zweier Punkte in ein und demselben Bezugssystem; `h_m` geht von dieser Ebene aus und wird um das Gelände unter dem Weg korrigiert (Abweichung 4). Eine Szene, deren Grundebene bei Z = 0 liegt — und damit jede Szene ohne DGM, in der `elevation_m` selbst als Höhe über Grund gemeint ist —, rechnet **bit-identisch** wie zuvor. Findet das DGM für einen Immissionsort keine Stütze, wird das Mittel der beprobten Immissionsorte angesetzt und die Zahl der Stützen in `run.log` vermerkt; eine Fehlstelle wird nicht als Höhe 0 gelesen. Diese Bezugsebene ist eben und bleibt es. Für `h_m` ist das seit der Umsetzung des Geländeprofils keine Näherung mehr — Gl. 15 misst dort gegen das abgetastete Gelände unter dem Weg (Abweichung 4) —, für `D_Ω` nach Gl. 9 und für die Abschirmprüfung nach Nr. 6.5 dagegen sehr wohl: beide setzen Endpunkthöhen über einer einzigen Ebene an. Genau das ist die verbleibende Näherung, die Abweichung 4 benennt.

    Die Korrektur greift, **soweit ein DGM vorliegt**. Der SoundPLAN-Import, der `elevation_m` als absolute Höhe schreibt, erzeugt das DGM aus den Höhendaten des Projekts, und zwar aus der ersten Quelle, die eine Fläche ergibt: `GeoTmp.geo`, `Höhen.txt` oder die eine `.dgm`-Datei. Höhen unter −500 m und über 9000 m können kein Gelände sein; sie werden weggelassen und im Importbericht gezählt. Punkte und Linien werden trianguliert, Höhen- und Bruchlinien bleiben dabei Kanten. Innerhalb eines Dreiecks wird linear interpoliert und die Fläche an den Mittelpunkten von 2-m-Zellen abgetastet, oberhalb von 4 Millionen Zellen gröber. Hat das Projekt schon ein DGM, bleibt dieses bestehen. Der Einfluss auf den Pegel ist mit einem erfundenen Projekt gemessen (`import_soundplan_terrain_test.go`): ein ebener Standort in 400 m Höhe rechnet wie derselbe Standort auf Meereshöhe; ohne DGM läge der Tagespegel in 201 m Abstand 3,1 dB niedriger. **An einem echten SoundPLAN-Projekt ist die Umwandlung nicht geprüft.** Es bleiben:
    - **Kein DGM** entsteht, wenn das SoundPLAN-Projekt keine verwertbaren Höhendaten enthält, wenn es ohne bessere Quelle mehrere `.dgm`-Dateien enthält oder wenn das CRS des Projekts in Grad rechnet. Hat das erzeugte DGM an keinem Immissionsort des Modells eine Höhe, wird es gespeichert, aber nicht verwendet. Vor dieser Änderung importierte Projekte haben ebenfalls keines, bis sie erneut importiert werden. Solche Projekte rechnen weiterhin gegen eine Grundebene bei Z = 0 und lesen die Z-Koordinate der Schienenoberkante als Höhe über Grund, mit den oben bezifferten Folgen.
    - **Außerhalb des vermessenen Gebiets** hat das DGM keine Höhen; es wird nicht extrapoliert. An dessen Rand kann die Höhe schon bis zu eine Zelle weiter innen fehlen, weil die bilineare Abfrage vier Zellen mit Höhe braucht. Für einen Immissionsort dort gilt das oben beschriebene Mittel der beprobten Immissionsorte; der Import warnt und nennt ihre Anzahl.
    - **Platzhalter**, die eine mögliche Höhe sind, etwa 0, erkennt der Import nicht. Sie gehen in das DGM ein. Der Importbericht nennt die niedrigste und die höchste verwendete Höhe.
    - **Geländeform**: Was zwischen den Höhendaten liegt, gibt das DGM nicht wieder. Eine Böschungskante ist durch die Abtastung nur auf die Zellgröße genau. Kreuzen sich zwei Linien, bleibt nur eine von ihnen eine Kante. Haben mehrere Höhendaten dieselbe Lage, gilt ihr Mittel. Der Importbericht nennt die Anzahl beider Fälle.

    Enthält ein normativer Lauf mindestens eine Strecke mit `elevation_m` ungleich 0 und kein Geländemodell, vermerkt `run.log` eine Warnung, die beide Lesarten benennt und auf `aconiq import --terrain` verweist. Abgelehnt wird der Lauf nicht: eine von Hand modellierte Brücke oder Dammlage, bei der `elevation_m` tatsächlich eine Höhe über Grund ist, bleibt zulässig. Umgekehrt wird ein Lauf abgelehnt, dessen DGM **keinen einzigen** Immissionsort überdeckt — Ursache ist in aller Regel ein CRS- oder Ausdehnungsfehler, und Z = 0 anzusetzen würde stillschweigend zur alten Bezugsebene zurückkehren.

11. **Eigene Fassade am Immissionsort (Nr. 2.2.10)**: Nr. 2.2.10 legt den Immissionsort an Gebäuden auf die Fassade und lässt **alle** Reflexionen an der zugehörigen Fassade unberücksichtigt. Für einen Immissionsort **mit Fassadenverknüpfung** — gesetzt durch `--receiver-mode facade` oder als eigener Immissionsort mit `facade` — entfällt deshalb jeder Weg, der die eigene Fassade berührt, in jeder Ordnung, und die eigene Fassade schirmt ihn nicht ab. Als eigene Fassade gelten die verknüpfte Grundrisskante und alle Kanten desselben Gebäudes, die höchstens 0,05 m von ihrer Ebene abweichen; die Fassade eines Nachbarn jenseits der Brandwand gehört nicht dazu. Ebenso entfällt ein Weg, dessen letzte Teilstrecke das eigene Gebäude durchquert, etwa von der Brandwand des Nachbarn her. Frühere Teilstrecken dürfen es durchqueren und werden dabei von allen seinen Wänden abgeschirmt, die eigene Fassade eingeschlossen. Eine Wandtafel, die durch den Immissionsort selbst geht, wie die Flanke an einer Gebäudeecke oder die Wände des Nachbarn an der Brandwand, schirmt ihn nicht ab, denn ein Strahl berührt sie nur dort, wo er endet. Ein Immissionsort mit Fassadenverknüpfung, der ein wenig hinter seiner Fassade steht, etwa durch gerundete Koordinaten, wird auf die Fassade gesetzt, sofern er höchstens 0,05 m hinter einer Wand des Gebäudes steht, so weit wie eine Kante von der Ebene der Fassade abweichen darf, die die Verknüpfung benennt und nach derselben Seite zeigt wie sie, und der Fußpunkt des Lots zwischen den Enden dieser Wand liegt, mehr als 10⁻⁶ m von jedem: an den Punkt, an den `--receiver-mode facade` ihn gesetzt hätte, gleich weit entlang der Wand und 0 m vor ihr. Versetzt wird auf die Wand, die die Szene hält, nicht auf die Linie der Verknüpfung, die bis zu 1 mm neben der Grundrisskante liegen darf. Die Verknüpfung benennt eine Wand, wenn beide Enden der Wand höchstens 1 mm von der Strecke der Verknüpfung entfernt liegen, so weit, wie die Validierung die Enden einer Verknüpfung von der benannten Grundrisskante abweichen lässt (`receiver.facade.moved`): die Kante selbst oder ein Stück von ihr, wo der Grundriss sie teilt. Ein Versatz quer zur Fassade, eine vom Ende der Fassade abgeknickte Wand oder die Wand eines anderen Gebäudeteils, die der Fassade über einen Spalt von wenigen Zentimetern gegenübersteht, liegt nicht auf dieser Strecke und nimmt den Immissionsort nicht auf, wie kurz die Fassade auch ist. Nach welcher Seite eine Wand zeigt, ergibt sich aus ihrem eigenen Umring, nicht aus der Verknüpfung. Alle Wege werden von dort gerechnet, die Abschirmung eingeschlossen, die Geländehöhe wird am neuen Punkt aus dem Geländemodell genommen, und der Pegel ist bitgleich mit dem auf der Fassade. Sonst liefe Schall, der fast in der Ebene der Fassade ankommt, erst jenseits ihres Endes durch diese Ebene und würde von der Flanke des Hauses oder vom Nachbarn abgeschirmt, für den einzelnen Weg um bis zu etwa 20 dB. Ein Immissionsort hinter der Fassade, aber jenseits eines ihrer Enden oder bis auf 10⁻⁶ m an einem, wird nicht versetzt: `--receiver-mode facade` setzt keinen Punkt auf eine Ecke, und an einer Brandwand beginnen dort die Fassade und die Brandwand des Nachbarn. Ein Immissionsort auf der Fassade bis auf einen Rundungsfehler (10⁻⁶ m), vor ihr, jenseits eines Endes oder an einem Ende hinter ihr oder ohne Verknüpfung wird gerechnet, wo er steht. Vor einem alleinstehenden Gebäude, auch auf seiner Ecke, und in der Mitte einer geschlossenen Häuserzeile entspricht der Pegel damit dem des freien Feldes. Es bleiben:
    - **Immissionsorte ohne Verknüpfung**, von Hand gesetzt oder aus SoundPLAN importiert. 0,05 m vor einem Gebäude mit `schall03_reflecting_wall = true` liegen sie **+2,52 dB** über dem freien Feld (erhöhend). Genau auf der Fassade (0 m) gilt die eigene Grundrisskante noch als Hindernis, das der Weg an seinem Ende berührt: **−1,68 dB** mit dem Grundriss allein (**mindernd**, zulasten des Schutzguts); mit reflektierenden Wänden hängt das Ergebnis dort von der Plattform ab.
    - **Immissionsorte mit Verknüpfung mehr als 0,05 m hinter ihrer Fassade**, also im Gebäude, **oder hinter ihr jenseits eines ihrer Enden**: Sie werden gerechnet, wo sie stehen. Läuft der Schall fast in der Ebene der Fassade, so trifft er diese Ebene erst jenseits ihres Endes und gilt dort als abgeschirmt, von der Flanke des Hauses oder vom Nachbarn (**mindernd**, für den einzelnen Weg um bis zu etwa 20 dB). Ein Punkt 1 cm hinter und 2 cm jenseits des Endes einer Fassade an der Brandwand steht im Nachbarhaus und liegt 10,3 bis 12,5 dB unter dem Punkt auf der Fassade 1 cm vor ihrem Ende (**mindernd**). Auf der Fassade, bis 0,05 m dahinter zwischen ihren Enden und davor stimmt der Pegel mit dem eines Immissionsorts ohne Verknüpfung knapp vor ihr überein.
    - **Quellen hinter dem Gebäude**: Die zweite Beugungskante an der eigenen Fassade entfällt, die Abschirmung fällt um 4,9 dB geringer aus (erhöhend).

    Gemessen mit `own_facade_reflection_test.go` und `row_facade_test.go`.
