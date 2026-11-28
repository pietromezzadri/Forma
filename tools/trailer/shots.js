// shots.js writes the trailer's segments as recorded capture scripts,
// tools/trailer/out/seg_<name>.json, each recording its frames into
// tools/trailer/out/seg/<name>/frames/. The README capture's steps are
// reused where they show the feature; the example models come from
// prep.js. record.ps1 runs them; build.js cuts the trailer from the frames.
const fs = require("fs");
const path = require("path");

const root = path.join(__dirname, "..", "..");
const out = path.join(__dirname, "out");
const slash = (p) => p.split(path.sep).join("/");
const models = slash(path.join(out, "models"));

const readme = JSON.parse(fs.readFileSync(path.join(root, "captures", "readme.json"), "utf8"));
// a README shot's steps, without parking the cursor in the corner at its end
const rd = (name) =>
  readme.shots.find((s) => s.name === name).do.filter((d) => !d.startsWith("move:vp:0.98"));

// the part built in "part", for the segments after it
const hero = ["file.open:" + models + "/hero.forma", "edit.clear", "camto:135,-30", "wait:30", "view.fit", "wait:4"];

// the cursor parked over the empty Properties panel: nothing in the view is hovered
const park = ["move:ui:1750,1000@1"];

// a turntable: the cursor hidden, the camera turned the given degrees
const turn = (deg, frames, pitch = 0, dist = 1) => ["cursor:off", "edit.clear", ...park, `orbit:${deg},${pitch},${dist}@${frames}`];

// an example model opened and turned
const example = (file, yaw, pitch, deg) => [
  "key:escape", `file.open:${models}/${file}.forma`, "edit.clear", "cursor:off",
  `camto:${yaw},${pitch}`, "wait:30", "view.fit", "wait:2", "move:vp:0.5,0.5@1", "wheel:0.8@2", ...park, "wait:4",
  `orbit:${deg},0,1@105`,
];

const segments = {
  // a constrained sketch, dimensions typed as expressions, turning green
  sketch: ["move:vp:0.5,0.5@1", ...rd("sketch").filter((d) => d !== "key:escape"), "wait:20"],

  // the part: fillets, a sketch on a face, counterbored holes, a boss, a
  // circular pattern, a chamfer; then turned
  part: [
    "move:vp:0.5,0.5@1", ...rd("part_base"), ...rd("part_holes"),
    "edit.clear", ...park, "camto:135,-30", "wait:30", "view.fit", "wait:30",
    "file.save:" + models + "/hero.forma", ...turn(360, 300, 8, 1),
  ],

  // the history: the base's height changed, everything after it follows
  edit: [
    ...hero, "cursor:on",
    "move:step:Fillet 1@14", "click", "wait:12",
    "move:prop:Radius@14", "click", "wait:3", "key:ctrl+a", "type:16", "key:enter", "wait:40",
    "move:step:Pattern 1@14", "click", "wait:12",
    "move:prop:Count@14", "click", "wait:3", "key:ctrl+a", "type:10", "key:enter", "wait:40",
    "move:step:Hole 1@14", "click", "wait:12",
    "move:prop:Diameter@14", "click", "wait:3", "key:ctrl+a", "type:7", "key:enter", "wait:40",
    "edit.clear", ...park, "wait:20",
  ],

  // the drawing sheet, the shelled section, mass properties
  drawing: [...hero, "cursor:off", ...rd("drawing"), "wait:20", "move:vp:0.5,0.45@1", "wheel:2.5@40", "wait:30"],
  section: [
    ...hero, "cursor:on", ...rd("part_section").filter((d) => d !== "drawing.close"), "cursor:off", "orbit:-50,10,1@100", "wait:10",
    ...rd("part_mass"), "wait:30",
  ],

  // example projects
  examples: [
    ...example("bowl_cone", 30, -22, 120),
    ...example("bowl_bulb", 30, -28, 120),
    ...example("wrapped", 160, -10, 160),
  ],

  // the text embossed on the cone renamed in Properties, a letter at a
  // time: the emboss follows each pause in the typing
  rename: [
    "key:escape", `file.open:${models}/cone_text.forma`, "edit.clear", "camto:78,-16", "wait:30", "view.fit", "wait:2",
    "move:vp:0.5,0.62@1", "wheel:2.2@2", "wait:10", "cursor:on",
    "move:item:Sketch 1@16", "click", "wait:14",
    "move:btn:text.edit@16", "click", "wait:6", "key:ctrl+a", "wait:4",
    ..."HELLO".split("").flatMap((ch) => ["type:" + ch, "wait:26"]),
    "wait:10", "key:ctrl+a", "wait:4",
    ..."WORLD".split("").flatMap((ch) => ["type:" + ch, "wait:24"]),
    "key:enter", "wait:20", "edit.clear", ...park, "cursor:off", "orbit:-25,0,1@80", "wait:30",
  ],

  // the start: what the window shows from its first frame
  boot: ["cursor:off", ...park, "wait:70"],

  // STEP in, an assembly with a joint and its clash
  step: ["cursor:on", ...rd("step_import"), "wait:20"],
  assembly: ["cursor:on", ...rd("assembly"), "wait:30", "cursor:off", ...park, "orbit:60,0,1@90"],

  // the sketch's code written in Forma: the servo sweep example, both its
  // delays shortened, compiled and loaded, run: the arm sweeps
  code: [
    "key:escape", "file.open:captures/data/arm_and_wheel_wired.forma", "view.iso:now", "view.fit", "wait:6",
    "cursor:off", ...park, "electronics.code", "electronics.example:Servo sweep", "wait:30", "cursor:on",
    ...[13, 17].flatMap((line) => [
      `move:ui:560,${173 + (line - 1) * 21}@18`, "click", "wait:8", "key:end", "wait:6",
      ..."1234".split("").flatMap(() => ["key:backspace", "wait:3"]), "type:5);", "wait:14",
    ]),
    "move:btn:code.compile@18", "wait:6", "electronics.compile", "wait:30",
    "electronics.run", "move:ui:1750,1000@20", "wait:150",
  ],

  // the arm and wheel: an Arduino sketch drives the servo and motor
  motion: [
    "key:escape", "file.open:captures/data/arm_and_wheel_wired.forma", "view.iso:now", "view.fit", "wait:10",
    "cursor:off", ...park, "electronics.run", "wait:20", "orbit:40,0,0.85@150", "wait:30",
    "electronics.set:speed.Value=1", "wait:60",
  ],
  // its wiring sheet, running: LEDs lit, a terminal's voltage
  wiring: [
    "key:escape", "file.open:captures/data/arm_and_wheel_wired.forma", "view.iso:now", "view.fit", "wait:6",
    "electronics.run", "electronics.open", "electronics.sheet:1", "wait:30", "cursor:on",
    "move:term:uno.A0@20", "wait:50", "move:term:led.K@20", "wait:50",
  ],
};

let n = 0;
for (const [name, list] of Object.entries(segments)) {
  const s = {
    width: 1920, height: 1080, record: true,
    out: slash(path.join(out, "seg", name)),
    shots: [{ name: "end", frames: 2, do: name === "boot" ? list : ["move:vp:0.5,0.5@1", ...list] }],
  };
  fs.writeFileSync(path.join(out, `seg_${name}.json`), JSON.stringify(s, null, 1));
  n++;
}
console.log("wrote", n, "segments:", Object.keys(segments).join(" "));
