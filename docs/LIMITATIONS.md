# Known limitations

What Forma can't do yet, or does only roughly, for working on later. Each has
an ID to refer to; strike one through (or delete it) when it's fixed, and add
new ones as features land.

## Kernel and booleans (`brep/`)

- ~~K1 Coplanar faces aren't merged~~ (M8: `brep.MergeFaces` after every
  boolean). Still: **K1b curved faces aren't merged** — two pieces of one
  cylinder (a hole drilled into each of two blocks before joining them, a
  round split by a cut) stay two faces with a line between them, and arcs
  meeting such a line stay two arcs. Merging them needs the loops sorted
  into outer and holes in a periodic parameter space.
- ~~K2 Intersection curves are polylines~~ (M8: lines, circles and
  ellipses where the surfaces meet in one, `geom.ExactCurve`). Still:
  **K2b other curves stay polylines** — a plane cutting a cone at a slant
  (an ellipse, parabola or hyperbola), a plane along a cone's apex, a
  sphere off a cylinder's axis, two crossing cylinders, a revolved or
  extruded spline face against a face not on its axis (a plane through a
  revolved spline's axis meets it in the profile itself; it is still
  contoured). The faces are
  split along the contoured polyline even where the edge is exact, so
  regions match the exact edge only to the contour tolerance.
- **K3 Speed** (M12: 2–3× faster, see MILESTONES). Still: an everyday
  boolean takes 15–60 ms, a body with many faces more, and every boolean
  meshes both bodies again from scratch, so a long history regenerates
  slowly. Ideas: caching face meshes between booleans, bounding-box
  culling per face pair before contouring, regenerating on release while
  dragging.
- **K4 Tangent contact.** Surfaces touching along a line or curve (a cylinder
  lying on a plane, a sphere in a cylinder of its radius) only work where the
  touching curve is also an edge. A general case is likely to fail.
  (M9: a revolved face against faces on its own axis is intersected
  exactly, profile against profile, so a foot leaving a ring's floor
  tangentially joins.)
- **K4b Nearly coincident faces fail.** Two cylinders of one radius whose
  axes are a hair apart (0.0002 mm: a ring's outside and a flange revolved
  onto it about an axis the ring's centre had drifted off) or a few mm
  apart (they cross along two lines at a grazing angle) make the join
  fail; exactly coaxial ones work. Sketches now keep a pinned origin and
  move the loosest geometry when a dimension changes, so this no longer
  happens by itself, but a centre placed off the axis by hand still
  hits it.
- ~~K4c Faces that only touch~~ (fixed: a box on a hub's cap, a face through
  a cylinder's axis and boxes side by side with their tops level work, as
  `TestBooleanTouchingFaces` checks. The last case, a box notching a U's
  end wall from inside while lying on the floor and against a side wall
  ("edge used twice the same way"), was an edge running along a face's
  edge only part of the way and then on across the face: it was never
  imprinted there. Now it is, and its pieces on the boundary are left out
  (`coveredByFace`, `TestBooleanNotchFlushTwoFaces`).)
- **K5 Non-manifold results are refused.** Bodies meeting only along an edge
  or at a point make no solid; the boolean reports an error.
- **K6 Equal crossing cylinders are a special case.** Two cylinders of one
  radius whose axes cross are cut by their two planes
  (`splitPlanes`); other degenerate pairs (equal cones, a sphere touching a
  cylinder) have no such help.
- ~~K7 Holes across a tapered wall, wavy splits, text on revolved
  splines~~ (fixed after M16, found modelling two pet bowls: see
  MILESTONES). A spline face is now carried on past its curve's ends
  along the end tangents when a boolean cuts it; a face lying along such
  a tangent (a plane where a revolved profile ends flat on it) meets a
  whole band of the carried-on surface, which hasn't been tried.
- ~~K8 Many ribs through raised letters~~ (fixed: 48, 60 and 72 ribs
  join a bowl with its name raised; see MILESTONES). Still: a pattern
  whose copies have to go in a few at a time (a group failed) is slow on
  a detailed body — 60 ribs through a raised name take about a minute,
  each union with the lettered bowl 1–6 s (K3).

## Fillet and chamfer (`ops/fillet.go`)

- **F1 Only some edges.** Straight edges between flat faces, and circles where
  a flat face meets a cylinder or cone square on. Not edges between two
  curved faces (two cylinders, a cylinder and a sphere), torus or sphere
  edges, a plane meeting a cylinder at a slant, spline edges or the edges
  of revolved or extruded spline faces (M9).
- **F2 Corner patches** (partly fixed, M19: ball corners; edge sets): where
  three rounded edges of one size meet at a corner of three flat faces, the
  corner is the rolling ball's patch, as Fusion makes it. Where sizes
  differ (edge sets with radii of their own), the larger rounds go first and
  the smaller carry round the arcs they leave on the faces: uprights larger
  than the rims give a smooth corner; smaller ones end where they meet the
  larger rounds, which then meet each other in a mitre (no setback or
  six-sided vertex blend: that needs a free-form surface the kernel hasn't
  got). Still mitred too: corners where an edge is curved or a face isn't
  flat, corners of four or more edges, a chamfer's corners, and corners
  whose edges are too short for the ball.
- ~~F3 Tangent chains aren't followed~~ (M19: a fillet or chamfer carries
  itself on along the edges running on smoothly from the picked ones,
  "Follow tangent edges", on for new steps; double-clicking an edge still
  picks its chain). The chain stops at an edge between two curved faces,
  which the kernel can't round (F1), and steps made before the option keep
  their shape (it is off for them).
- **F4 Square ends.** A round stops square at an end where no other picked
  edge meets it at an angle. Where the face beyond that end is slanted, it
  leaves a sliver of the sharp edge; where it is carried on into a mitre past
  a slanted face, it can cut into it.
- **F5 Chamfers** (partly fixed, M19: two distances, or a distance and an
  angle, the first along the face each edge's reference names first, Swap
  for the other way, the same for every edge of the step). No
  variable-radius or chord-length fillets.

## Shell (`ops/shell.go`)

- **S1 Thin features.** The body less a copy with every face moved in; that
  copy keeps the body's topology, so a wall thicker than a feature (a round
  smaller than the thickness, a slot narrower than twice it) is refused
  rather than the feature closing up.
- **S2 Busy vertices.** A vertex where four or more faces meet that don't
  agree once moved (the tip of a pyramid) has no place and fails.
- **S3 One thickness.** No per-face thickness, no shelling outward.
- **S4 Spline faces aren't offset:** a body with revolved or extruded spline
  faces can't be shelled (an offset spline isn't a spline; it needs fitting).

## Emboss and inlay (`ops/emboss.go`, `doc/emboss.go`)

- **EM1 Projected, not wrapped** (partly fixed: Wrap places the letters
  by arc length round a cylinder or cone): each letter is still a flat
  piece projected where it lands, so a letter wider than about a sixth of
  the way round sits proud at its edges; on spheres and tori text is only
  projected (a name 30 mm wide on a 40 mm radius is 3–4 % wider at its
  ends, its walls leaning against the face's normal there). Each wrapped
  letter is cut along the normal at its own middle, so neighbours' cuts
  close in under the surface: engraved neighbours whose cuts meet now go
  in as one tool, and an inlay's pockets each end at a plane through the
  axis in the gap between them (a wall stays between them all the way
  down). Letters kerned so close that one reaches over the other round
  the face can still fail (with a plain message: space them out).
- **EM2 One face:** the letters must land on the one face picked; a name
  running over the edge between two faces (a bowl's side and its foot)
  fails ("the letters run off the face").
- **EM3 Faces it works on:** planes, cylinders, cones, spheres, tori and
  revolved one-span Bézier profiles (not extruded spline faces, nor
  revolved profiles of several spans).
- ~~EM4 Clearance needs text~~ (M12: any profile, grown by the sketch
  offset).
- **EM5 Speed** (M12: letters apart from each other go in together, two
  booleans a name): a Cooper Black name inlaid in a cylinder rebuilds in
  about 2 s; a face with many letters is still slower (K3).
- **EM6 Boolean robustness:** the cuts between the letters' walls and a
  curved face are traced on a grid, and a cut landing just so on its points
  can still fail; the letter is then tried again reaching a little further
  past the surface (up to four times). Very tight letter curves (a heavy
  font's small counter grown by more than its own radius) are offset
  roughly where the offset folds over.

## Combine (`doc/modify.go`)

- **C1 Bodies by key:** Combine keeps its target and tools as body keys
  (feature and index); an upstream edit that changes how many bodies a
  feature makes can point it at another body or lose one (reported).
- **C2 One target:** the tools all go into one body, in the order picked;
  no "each with each" or splitting a body by another into pieces kept
  apart. It is as robust as the booleans (K-limits).
- **C3 With by key:** a step limited to some bodies (its "With") keeps
  them as body keys too, as C1; one that is gone is left out, and with none
  left a Join makes a body of its own and a Cut or Intersect says it
  touches no body.

## Split (`ops/split.go`, `doc/modify.go`)

- **X1 Split by a plane only:** XY, XZ, YZ (moved along the normal) or a
  flat face of another body; not by a sketch's lines, a curved face or
  another body. Where the plane cuts a body into several pieces on one
  side (across a U's arms), those stay one body (several lumps).
- **X2 Keeps by key:** with Both, the body keeps the front and the back
  is a new body of the split step; an edit upstream that changes which
  side is the front swaps them (C1 applies to what refers to them).

## Holes, patterns, mirror, move

- **H1 Holes:** threads drawn, or modelled as facets (FS1); the
  countersink is always 90° and the drill point 118°; holes go square into
  the sketch's face only.
  A hole made for a screw takes its diameters from the tables (FS3).
- **P1 Linear patterns** run along X, Y or Z only (not along an edge or a
  sketch line); no pattern along a path; no skipping instances.
- **P2 Feature patterns and mirrors** repeat features that add or cut a shape
  (extrude, revolve, hole, primitive), not fillets, chamfers or shells.
- **M1 Move:** rotations are three angles (X, then Y, then Z), so the gizmo can
  jump near a 90° turn about Y (gimbal lock); the gizmo works in world axes
  only. Scale is uniform (a body scaled unevenly would turn circles into
  ellipses), and components can't be scaled.

## Screws (`doc/fasteners.go`, `app/fasteners_ui.go`; M20)

- **FS1 Threads** (M20: drawn on drawings; modelled on request). A
  cosmetic thread (the default) is a plain shank at the nominal diameter or
  a hole drilled at the tap size, drawn as ISO 6410's thin lines (a tapped
  hole's at the nominal diameter, a screw's at the minor, 1.22687 × pitch
  under it). A modelled one (Thread: Modelled on a screw, nut or tapped
  hole) is ISO 68-1's basic profile as a solid of flat facets, 48 a turn —
  no helical surfaces, so thousands of faces: a screw takes about a second
  to build, a through tapped hole about as long, and booleans on them are
  slower than on plain parts. Coarse pitch, right-handed only; no thread
  runout, no chamfer at the start (the thread is cut off flat); a bolt's
  crests stand a hundredth of the pitch under the nominal diameter; a
  modelled tapped hole is drilled just under the thread's crests (not at
  the tap drill) and threaded a pitch short of a blind hole's depth. A
  modelled screw in a modelled nut or hole isn't screwed in: their threads
  overlap unless it is turned to line up (the joint's Angle), so clash
  checks find them. On drawings a modelled thread is drawn as a cosmetic
  one with its outline (its facets' edges left out), and a side view has
  no centre line down a modelled threaded hole. A tapped hole is threaded all the
  way down its drill (no thread depth of its own), a socket or countersunk
  head screw for 2d + 12 up from its tip (button and hex heads all the
  way); a screw's thread isn't drawn where it is hidden, and a screw in a
  section is cut like any body (drawings usually leave screws uncut).
- ~~**FS2 Placed, not jointed:**~~ (M20: a screw put in a selected hole is
  jointed there and follows it.) A screw put in a hole is seated on its
  rim (or a counterbore's floor) at the face, never deeper; one placed with
  nothing selected isn't jointed (join it with the Joint tool).
- **FS3 Sizes and shapes:** ISO metric coarse M2 to M12 only (button and
  countersunk heads from M3); heads are simplified — a hex head without its
  chamfer or washer face, a button head a spherical cap, a socket's bottom
  flat — and lengths are the standard ones. Counterbores are DIN 974-1's
  diameter and the head's height plus 0.4 mm deep; countersinks the
  countersunk head's diameter plus 0.2 mm, 90°.
- **FS4 Few kinds** (partly fixed, M20: washers and nuts): ISO 7089 and
  7093-1 washers and ISO 4032 and 4035 hex nuts, as plain shapes — a nut
  with no chamfers or washer face, bored at the nominal diameter (so a
  screw through it touches it, no thread), its thread not drawn. No spring
  or lock washers, lock nuts, inserts, inch sizes or other standards. A
  stack is built on one rim at a time (a washer and nut go on the rim the
  screw comes out of, or on the washer there); a washer can't be slipped
  in under a screw already in the hole.

## Measure, mass properties, section

- **I1 Measure:** distances involving curved faces or edges are approximate
  (sampled points, shown with "~"); exact only for two vertices, a vertex
  and a flat face, and parallel flat faces. Angles only between flat faces
  and straight edges. No edge–edge minimum distance.
- **I2 Mass properties** come from a fine tessellation (a part in 10⁴–10⁵ on
  curved bodies: a sphere's volume is 1.5 parts in 10⁴ low, where OpenCASCADE
  gets it exactly) and one density for the whole design.
- **I3 Section view:** X, Y or Z planes only (not a face or any angle); the cut
  is shown by hatching the inside faces seen through it, not real cap faces,
  so it looks wrong for open (non-solid) geometry.
- **I4 Rulers** keep the points they were put at: they don't follow the
  model when a size changes or a body moves (measure again). A point on a
  curved face is where the cursor's depth puts it, a hair off the surface
  before it is pulled onto it; points on flat faces, vertices, edges and
  centres are exact. No angle ruler.

## Sketcher (`sketch/`)

- **SK1 Few tools:** no ellipses, slots, polygons, trim, extend or sketch
  fillets (offset: M12). Splines (M9)
  are single Bézier curves (quadratic or cubic) chained with tangency: no
  fit-point splines, no point-on-spline constraint, no dimensions on a
  spline's length or curvature.
- ~~SK3 No transform box~~ (M9: drag inside a selection to move it, a side
  handle to stretch it, a corner to scale it). Still: no rotate handle, and
  a circle in a stretched selection keeps its roundness (its radius by the
  mean of the two stretches).

- **SK2 Solver:** numerical Jacobian, one cluster; big sketches will slow down.
- **SK4 Text:** fonts are read from the system's font folders and
  `assets/fonts` (TrueType, OpenType, the first face of a collection);
  kerning only from a font's old `kern` table (not OpenType GPOS), no
  ligatures or right-to-left shaping, no text on a path, no bold / italic
  but by picking that font's file. Each letter extrudes as a body of its
  own, and the edges between a letter's curve segments are drawn dark
  (U3).
- **SK5 Projection:** edges only (no silhouettes of curved faces); a curve
  that isn't a line or a circle square to the sketch comes in as 24 lines;
  a projected circle that later becomes another kind of curve stops
  following (reported on the sketch).
- **SK7 Sketches on curved faces** lie on the plane touching the face at
  one point: what is drawn on them is flat (text on a cylinder or cone
  can be wrapped round it by Emboss's Wrap: EM1).
- **SK6 Offset:** the copy is locked geometry worked out after each solve,
  not solved with the sketch (constraints can be put on it, but it can't
  be dragged); where an offset wider than a short piece swallows it the
  corner is joined by a chord, so the copy can cross itself; a copy whose
  make-up changes (a mitre turning into an arc, a piece vanishing) is made
  anew and loses the constraints on its old curves; no offsetting a text
  (texts have Grow) or a mix of a circle and other curves.

## Design history and references (`doc/`)

- **D1 Edge references** are the names of the faces either side plus a point
  near the edge; if an upstream change splits or moves edges a lot, a fillet
  can land on a different edge between the same two faces, or report it
  gone.
- **D2 Split faces share a name:** after a boolean splits a face, the pieces
  keep one name, so a sketch on "top" takes the first piece.

## App and UI (`app/`)

- ~~U1 No native file dialogs~~ (Windows' own Open / Save As windows now, `app/native_dialog.go`; captures still type paths). On macOS they are the system's own (through osascript), on Linux zenity's or kdialog's, which must be installed; off Windows a dialog isn't tied to Forma's window, so it can fall behind it.
- **U9 macOS and Linux builds are new** (0.2.0). They are built and their tests run on GitHub's runners — macOS on an Intel Mac (`macos-15-intel`: the Apple-silicon runners were too short to get), so the app's arm64 half is cross-built and untested — and the Linux build was run under WSLg; the macOS app hasn't been opened on a real Mac yet. It isn't notarised (right-click → Open the first time). Linux builds are X11 only (Wayland desktops run them through XWayland) and x86-64 only.
- **U10 The updater** (`update/`, `app/updater.go`) was tried end to end on
  Windows only (a 0.7.1 build updating itself from a local stand-in for
  GitHub); the Linux and macOS paths are covered by tests, not yet run on
  those systems. An installed Forma keeps its folder's name
  (`forma-0.7.1-windows-x64` holds 0.7.2 after an update). It can't update a
  copy in a folder it can't write to (Program Files, a translocated macOS
  app: it says so and offers the release page), a build from source, or
  across a change of system (no Linux arm64 build). Files the new release
  no longer has are left where they are. Releases aren't signed: the
  download is checked against the SHA256SUMS.txt of the same release, so
  it guards against a damaged download, not against someone able to
  change the release itself.
- **U11 The installers** (`tools/release/forma.iss`, the macOS disk image,
  `install.sh`) aren't signed: Windows SmartScreen warns about the setup
  program until it has a reputation or a code-signing certificate, and
  macOS asks for right-click → Open (no Developer ID, not notarised). The
  Windows installer is per user only (no install for every user of the PC in
  Program Files: Forma couldn't update itself there). The disk image has no
  background picture. Linux has no .deb, .rpm, Flatpak or AppImage.
- **U2 Not tried with a real mouse yet:** everything was checked by scripted
  captures; the feel of orbiting, picking, sketching and the gizmo needs a
  real session.
- **U3 Tangent edges** (where a round meets the face beside it) are drawn as
  dark lines like sharp edges; Fusion draws them lighter or hides them.
- **U4 Old capture scripts** that click toolbar buttons now inside drop-downs
  (`btn:create.box`, `btn:sketch.xy`, …) no longer find them; they'd need to
  open the menu first or call the command.
- **U5 Section panel's radio buttons** look odd (empty circles beside X / Z).
- **U8 X-ray** bodies aren't sorted by depth among themselves (two
  overlapping see-through bodies can blend in the wrong order), and their
  faces can't be picked while see-through (only what is behind).
- **U6 Box selection** picks what the view shows (the nearest faces and
  their edges, not what is behind), sharp edges only, and has no window /
  crossing distinction.
- **U7 Several steps edited together** share only their number and
  expression values; choices (Operation, Direction, Type) are set one
  step at a time. Rounding every edge of a body fails at corners where
  three rounds meet (F2, M19).

## Assemblies (`doc/assembly.go`, `app/assembly_ui.go`)

- **A1 Components are copies:** a component keeps the design as it was when
  inserted (inside this design); changes to its file come in only with
  Update from file, and its own history can't be edited in place (open its
  file, change it, save, Update).
- **A2 Joints** are rigid, revolute, slider and cylindrical only (no ball,
  planar or pin-in-slot); limits (M13) only hold the motion input within
  a range, they don't stop parts meeting (contact is in motion studies
  only, M17).
  Each joint moves its second component once, in timeline order: there is
  no solver, so loops (a four-bar linkage) can't be closed, and a component
  moved by two joints ends up where the later one puts it.
- **A3 Joint snap points:** a flat face's area centre, a round face's axis at
  the middle of the face, a circle's centre, a line's middle or a vertex;
  no picking other snap points (a face's edge midpoints, an end of an axis)
  and no offsets but the joint's own angle and distance.
- **A4 Features act on components' bodies** like any others: a cut through
  two components cuts both, and they stop being components (STEP then
  writes them as plain bodies).
- **A5 Interference** intersects the bodies pairwise: slow with many
  components, and a pin exactly the size of its hole (round faces lying on
  each other) may come back as "couldn't be checked" (K4).
- ~~A6 No BOM, exploded views or grounding~~ (M13). Still: no rigid
  groups, no nested-component editing; the BOM counts parts by their file
  and design, so a part changed in one copy only is a separate line, and
  it has no part numbers, materials or descriptions of its own (one
  density for all).
- **A7 Exploded views** are drawn only: one spread for the whole
  assembly, each part along its joint's axis (or out from the middle), no
  steps, trails or saved views, and measuring, the section view and
  exports see the parts assembled.

## Stress analysis (`fea/`, `app/simulate_ui.go`)

- **FE1 Linear and static only:** small displacements, linear elastic
  isotropic materials, no plasticity (stress past the yield is reported,
  not followed), no buckling, contact, thermal, modal or fatigue studies.
- **FE2 One part:** a study takes one body; no assemblies, bolts or contact
  between parts, and no symmetry or remote supports — a face is either
  held fixed in all three directions or free.
- **FE3 Loads:** a force spread evenly over faces by area, or a uniform
  pressure; no point loads, bearing loads, moments, gravity or
  acceleration, and no loads varying over a face.
- **FE4 Mesh:** one element size over the whole part (no refinement near
  holes and fillets), set by hand or a quarter of the thinnest extent;
  the stress at sharp inside corners and at the edges of held faces grows
  without end as the mesh is refined (a real singularity: read stress a
  little away from them). Features much thinner than the element size
  may be lost; the mesher keeps tetrahedra by their centre, so a slot or
  gap narrower than an element can be bridged.
- **FE5 Speed:** the solver is conjugate gradients with a block-Jacobi
  preconditioner (a symmetric Gauss–Seidel one took 60 % fewer
  iterations but its sweeps don't run in parallel, so it was slower):
  5,000 elements take 1–4 s, 20,000 about 15 s. A multigrid or
  incomplete-Cholesky preconditioner, or a direct sparse solver, would
  make big studies practical.
- **FE6 Results:** von Mises and displacement only (no principal stresses,
  components, reaction forces or probes); the plot shows the outside of
  the part (no section through the result), and a study isn't saved
  with the design.

## Electronics (`avr/`, `elec/`, `doc/circuit.go`; M15)

- ~~EL1 Not in the design yet~~ (now a circuit feature in the `.forma`
  file, a motion study and the Electronics window in the app).
- **EL2 The chip:** an ATmega328P only (Uno, Nano). Not emulated: SPI,
  I2C (TWI), the EEPROM, the watchdog, pin-change interrupts, timer input
  capture, the analogue comparator, external clock sources, sleep modes
  other than idle. Timer flags and PWM edges come up to 2 µs late (the
  peripherals run in batches), and a 16-bit timer's compare registers take
  a new value at once rather than at TOP.
- ~~EL3 Not yet run on compiled sketches~~ (now five, compiled by
  arduino-cli with the arduino:avr 1.8.8 core: the core's start-up,
  `millis()`, `micros()`, `delay()`, `Serial`, the Servo library,
  `analogWrite()` on all three timers, `analogRead()`, `INPUT_PULLUP`).
  Still: libraries that talk SPI or I2C (displays, IMUs, drivers on a bus)
  won't run (EL2).
- **EL4 Parts are averages:** a motor sees its PWM's mean over a step (no
  inductance, current limit or driver heating), a servo has no load or
  overshoot, a battery is a voltage behind a resistance with no discharge.
- **EL5 Speed:** about 3.7× real time for a busy sketch.
- ~~EL6 The study is kinematic~~ (M17: the motion study runs the
  circuit with the mechanism — a motor's speed comes from what it turns
  and its torque goes into it, a stop stalls it, a servo is held by its
  stall torque, a car rolls on the floor; see D1–D8). Still: a motor's
  gearbox and rotor are one small inertia and no friction of their own
  (its figures' Inertia and Load aren't used in a motion study), and
  without the motion study (if it can't be built) the kinematic one runs.
- **EL7 A study isn't kept:** no timeline of a run to scrub back through,
  no plot of a part over time, no export of the motion; a study ends when
  the circuit is edited, and the design's undo history sees the joints
  only once something else is committed while one runs.
- **EL9 The code editor** has no completion or Arduino library manager
  (libraries are arduino-cli's own: `arduino-cli lib install`); VS Code is
  linked through the file (a save there is read back, an edit here
  written to it), not as an extension; a board other than the Uno isn't
  compiled for.
- ~~EL8 Wiring is by name~~ (M21: wires are drawn on a wiring sheet, part
  to part as well as to the board, the simulation follows them, and a
  Wokwi `diagram.json` is read; see EL11 for what is left).
- **EL10 Installing arduino-cli** takes Arduino's latest release (no
  version pinned, so a future one could change its output), needs the
  internet the first time, and sets up the AVR core only.
- **EL11 Wiring** (M21): the nets are solved as a DC circuit each step —
  resistors, pots, LEDs (a forward voltage and 15 Ω), switches, batteries
  and the board's pins (25 Ω, pull-ups) — with no capacitors, inductors,
  transistors or diodes but LEDs, and a PWM LED lit by its duty; motors,
  drivers and servos stay the lumped models of EL4, fed by their nets.
  The sheet routes wires square in lanes of their own, but a part moved
  far from the board can put wires across other boxes; a corner is added
  by hand (double-click). A slide switch has one throw. From Wokwi: the
  Uno, LEDs, resistors, push buttons, servos, pots and slide switches;
  other parts are listed and left out, a breadboard's strips and rails
  join wires but a part pushed into the breadboard isn't connected (it
  joins by where it sits), and wire routes and positions aren't kept.
  No KiCad netlist, one board per circuit, an Uno only, and the wires
  aren't cables in the assembly yet (M22).

## Motion studies (`dyn/`, `doc/motion.go`, `app/motion_ui.go`; M17)

- **D1 Contact is sampled:** each part's solid is a distance field on a
  grid (about 400 000 cells, 0.3–3 mm each) and points spread over its
  skin (2 mm apart or more, about 3000 a part). A wall thinner than a
  cell or a feature smaller than the points' spacing can be missed or
  catch; a sharp edge sliding over a face can judder; a part's bodies that
  overlap each other confuse its field.
- **D2 No bounce:** contacts and limits are inelastic, and their overlap is
  worked off a little each step (a part can sit 0.05 mm into another, a
  joint a hundredth of a millimetre or degree past its limit). A joint's
  two parts, and whatever is welded to each, never touch each other (a pin
  welded to a lid turns freely in the base's hole).
- **D3 The joints are a tree:** no loops (a four-bar linkage); a part moved
  by two joints takes the later one; a joint that comes before the joint
  moving the part it is on is left out (a warning says which).
- **D4 Wheels roll on the floor only:** a flat plane under the design's
  lowest point, no ramps, no other parts; one contact at the bottom of the
  tyre's circle with Coulomb grip (no slip curve, no rolling resistance).
- **D5 Loose parts:** a part joined to nothing either stays where it is or
  falls (Loose parts fall, for the whole study); a free part touches
  things by its points like the rest, so piles of loose parts settle
  slowly.
- **D6 Speed:** 1 ms steps, about five times real time on the examples; many
  moving parts or many contacts slow it, and a thin part moving fast can
  pass through another between steps.
- **D7 What a joint can carry:** a spring, damper, friction and drive act on
  its own coordinate (a cylindrical joint's angle); no spring between two
  points of two parts. (Gears, racks and cams linking joints: M23, see
  D9.)
- **D8 Materials:** one density a part (the study's or the component's own,
  not a body's), one friction coefficient a pair (the root of the two
  parts', the floor 0.7); a study isn't kept with its time line (EL7).

## Mechanisms (`ops/gear.go`, `doc/gears.go`, `doc/links.go`, `doc/springs.go`, `dyn/couple.go`, `dyn/teeth.go`, `doc/print_layout.go`; M23)

- **D9 Teeth meet as involutes, not as solids:** in a study two parts'
  gears and racks push each other along their lines of action, only where
  both teeth's involutes reach; a tooth's tip striking another's flank
  outside that stretch isn't felt (place a sector so a tooth meets the
  rack at the pitch point, or it passes into the rack until the involutes
  meet), and the solids of the teeth themselves don't collide. Parallel
  axes only; one friction coefficient (0.15). A link is a constraint: its
  pair moves by the ratio exactly, meshed or not, with no backlash.
- **D10 Gear kinds:** spur gears and straight racks only, external teeth,
  module and pressure angle given (no diametral pitch, profile shift,
  undercut correction, internal ring gears, helical, bevel, worm or
  planetary sets). "auto" ratio needs a gear on each joint's axis
  (a rack lying along the slider for a rack and pinion); otherwise type the
  ratio in.
- **D11 Cams:** the follower is flat and slides along a line through the
  cam's axis (no roller or offset followers, no pivoting arms); the cam's
  outline is sampled at 1° from its solid as last built.
- **D12 Springs:** helical compression springs on slider joints only (no
  extension or torsion springs, none between two points of two parts);
  linear both ways (a squashed-solid spring pushes on without a stop, a
  stretched one pulls); its mass isn't in the study; drawn by stretching
  its free shape, so its wire thins and thickens with it.
- **D13 Links and springs need their joints in the study:** a joint left
  out of it (D3) takes its links and springs with it; a link's follower
  can't also have a drive of its own (the drive is dropped, with a
  warning). In the design, links are applied in timeline order, so a chain
  (A drives B drives C) wants its links in that order, and a loop of links
  isn't refused but fights itself. A follower held at its limit in the
  design leaves the driver free to go on.
- **D14 Export for printing:** a part is laid on a flat face with all of it
  on one side (the least overhang steeper than 45° more than 2 mm off the
  bed, then the biggest face; none flat: as it stands, on its lowest
  point); no supports, brims or turning in the bed's plane, and parts are
  set out in rows on a 250 mm bed without checking it fits. Magnets are
  pockets only: no magnetic force in a study.

## Drawings (`drawing/`, `app/drawing_ui.go`; M16)

- **DW1 Hidden lines come from the tessellation:**
  - Something in front of a line by less than about 0.04 % of the part's
    size doesn't hide it.
  - Where a torus or spline face hides part of its own outline, only from
    2 % of the part's size in front.
  - The split between visible and hidden is found to a hundredth of a
    sample step (about 1/500 of the part's size).
- **DW2 Views:** base, projected and full sections only.
  - No detail views, broken views, auxiliary views at any angle, half,
    offset or aligned sections, or breakout views.
  - No exploded assembly view on a sheet.
  - A section cuts with one straight plane through the whole part.
- **DW3 Dimensions:**
  - Horizontal, vertical, aligned, radius, diameter and angle only. No
    ordinate, baseline or chain dimensions, no arc lengths.
  - Tolerances only as typed text, no GD&T frames or datums.
  - Nothing is dimensioned automatically but hole callouts (Callouts).
  - The text sits on the line (no horizontal text on a vertical
    dimension). No snapping of a dimension's place to others.
- **DW4 Annotations:** hole callouts only for holes made by a Hole step of
  this design (not a component's, nor a hole cut by an extrude); a
  callout's text is the step's sizes, not a thread class or tolerance
  (no "6H"). No balloons or parts list for an assembly, no surface finish or weld symbols, no revision
  table.
- **DW5 One sheet per export:** each sheet is its own PDF, SVG or DXF (no
  multi-page PDF).
- **DW6 Text:**
  - Laid out with Helvetica's metrics, and written in Helvetica (PDF), a
    Helvetica / Arial family (SVG) or the reader's DXF font.
  - On screen it is the UI's font stretched to the same widths.
  - No choice of font, and no bold on screen.
- **DW7 DXF R12:** arcs only where a circle is seen end on. Ellipses and
  everything else are polylines.
- **DW8 Speed:** a view is worked out again from scratch when any of its
  bodies changes (cached otherwise). A big assembly takes seconds, and the
  app waits for it.
- **DW9 Hatching:** one pattern (45°, the direction and spacing alternating
  between bodies), no patterns by material.
- **DW10 Sections go through the booleans:** a plane lying along faces is
  retried a hair beyond it (K4b), and a body that still can't be cut is
  left out with a warning on the view.
- **DW11 Anchors are face names** (as D1): an edit that renames or splits
  the faces either side of an anchored edge loses the dimension, which is
  then listed with why it can't be drawn.
- **DW12 Placement:** new projected views and sections are placed by the
  bodies' extent, and nothing stops views, dimensions or notes from
  overlapping.

## Exchange (`io/`)

- ~~E1 STL only~~ (M6: STEP in and out, OBJ out, STL in as a reference mesh).
- **E2 STEP import reads analytic solids:** faces on planes, cylinders,
  cones, spheres and tori, and (M9) surfaces of revolution and of linear
  extrusion of non-rational B-spline curves. B-spline surfaces, rational
  swept curves and offset surfaces are refused (the solid is left out, with
  the reason); so are open shells and surface models. Lines, circles,
  ellipses and non-rational B-spline edges lying on their faces come in
  exact; other B-spline edges become polylines pulled onto both faces.

- **E3 STEP import flattens assemblies:** placements (`NEXT_ASSEMBLY_USAGE_OCCURRENCE`
  transforms, at any depth, a part used many times) are applied, but the
  solids come in as bodies of one Import feature, not as components;
  `MAPPED_ITEM` instancing, colours, layers and names of faces aren't read.
- **E4 STEP export** writes components as an assembly (a part per distinct
  design, an occurrence per component) but no colours or names of faces.
  Lines, circles and ellipses are written as such; the polyline edges left
  (K2b) as lines or circles when their points lie on one (within 1e-5 mm),
  else as degree-1 B-splines through the points.
- **E5 STL import is a reference mesh only:** shown flat-shaded with its size,
  area and volume, but not pickable in the view, not measurable against other
  things, and never turned into a solid for booleans.
- **E6 OBJ:** export only, no materials.
- **E8 3MF:** import makes each part a solid of flat faces (a mesh, not
  the curved surfaces it came from: a cylinder comes back faceted, its
  facet edges not drawn), up to 60,000 triangles a part and 300,000 a
  file (bigger files are refused: separate them into STL part files
  instead); an open or non-manifold part is left out, saying why. Only
  names, placements, components and base-material colours are read;
  per-triangle colours, textures, slicer settings and other extensions
  are ignored. Export: colours are base materials, a body each, no slicer
  settings, supports or modifiers in the file. The parts go in as
  components of one object, so they keep their places: PrusaSlicer 2.x
  reads the file (checked) but loads the parts as separate objects; Bambu
  Studio, OrcaSlicer and Cura haven't been tried. Edges between flat faces
  meeting at under 10° aren't drawn on any body.
- **E7 Imports keep the whole file in the design** (`.forma` files grow with
  big imports), and there's no "replace with a newer version of the file":
  import again and delete the old feature.
