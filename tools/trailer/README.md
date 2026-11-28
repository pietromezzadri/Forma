# The trailer

A two-minute trailer of Forma, recorded from the app itself in hidden
capture windows (no input reaches the desktop) and cut with ffmpeg:
the start-up (a stopwatch to the window's first frames), the sketcher, the
part's features, an edit of its history, a box resized by its arrows,
sections and mass properties, stress analysis, a drawing, STEP, the part
split and coloured for printing (3MF), an assembly, ISO screws in the
part's holes, the Arduino code editor, the motion study and its
wiring sheet, example models and an embossed text retyped live, between a
title card and an end card, over music. Everything is written to `tools/trailer/out/` (not in git).

Needs Node, ffmpeg (with libx264 and libfreetype) and Edge or another
Chromium (for the cards and captions; `EDGE=<path>` picks one). From the
repo root, in PowerShell:

```powershell
node tools/trailer/prep.js
$env:FORMA_CAPTURE = 'tools/trailer/out/prep.json'; go run .; Remove-Item Env:FORMA_CAPTURE
node tools/trailer/shots.js
tools/trailer/record.ps1
node tools/trailer/build.js
```

- `prep.js` builds the example models (the tutorial's bowls, the text on a
  cone, the wrapped text) from the captures' own steps and saves them to
  `out/models/`; the tutorial's names are swapped for OTTO and PIP.
- `shots.js` writes the segments as capture scripts (`out/seg_<name>.json`),
  reusing `captures/readme.json`'s steps; `part` saves the part the later
  segments open, so record it first (`record.ps1` takes segment names:
  `tools/trailer/record.ps1 part,edit`).
- `record.ps1` records each segment and encodes its frames to
  `out/seg/<name>.mp4`, printing any step a script couldn't find. With the
  `boot` segment it first times the start-up: a release build (static, as
  `tools/release/build.ps1` makes it) opened six times in a hidden window,
  the median of the last five "ready in" log lines (program start to the
  fourth frame, the first with the panels laid out) into `out/boot_ms.txt`,
  which the boot clip's stopwatch counts to.
- `build.js` trims, speeds up, crops and captions each clip (the `clips`
  table at its top), draws the cards and captions, and writes
  `out/forma_trailer.mp4`. `FORMA_VERSION` sets the version on the end card.

The capture actions it relies on besides the usual ones: `orbit:<yaw°>,<pitch°>,<dist×>@<frames>`
(an eased turntable), `cursor:off|on` (the scripted cursor hidden) and the
keys `end`, `home`, `left`, `right` (the code segment edits lines of the
sketch's code).

Music: "Scaling Up" by Ruskerdax, CC0 (see `music/CREDITS.txt`; the file isn't
in git: download it from the page there into `music/`).
