// prep.js writes tools/trailer/out/prep.json: a capture (not recorded) that
// builds the trailer's example models from the tutorial and feature
// captures' own steps and saves each to tools/trailer/out/models/. Run it,
// then run the capture from PowerShell (see README.md here).
const fs = require("fs");
const path = require("path");

const root = path.join(__dirname, "..", "..");
const out = path.join(__dirname, "out");
const slash = (p) => p.split(path.sep).join("/");
const models = slash(path.join(out, "models"));
fs.mkdirSync(models, { recursive: true });

const steps = (file, shots) => {
  const s = JSON.parse(fs.readFileSync(path.join(root, "captures", file + ".json"), "utf8"));
  return s.shots.filter((x) => !shots || shots.includes(x.name)).flatMap((x) => x.do)
    .filter((d) => !d.startsWith("say:") && d !== "log");
};
// the tutorial's bowls carry names: neutral ones for the trailer
const rename = (list, from, to) => list.map((d) => (d === "text.set:" + from ? "text.set:" + to : d));

const models_ = [
  ["bowl_cone", rename(steps("tutorial_bowls", ["g1_profile", "g2_copy", "g3_wave", "g4_combine", "g5_holes", "g6_name", "g7_done"]), "GUTA", "OTTO")],
  ["bowl_bulb", rename(steps("tutorial_bowls", ["a1_bulb", "a2_name", "a3_rib", "a4_pattern", "a5_done"]), "ARA", "PIP")],
  ["cone_text", ["file.new", ...steps("cone_emboss")]],
  ["wrapped", ["file.new", ...steps("wrap", ["a_wrapped"])]],
  ["ring_bowl", ["file.new", ...steps("bowl")]],
];

const shots = models_.map(([name, list]) => ({
  name,
  frames: 4,
  do: ["key:escape", ...list, "key:escape", "edit.clear", "file.save:" + models + "/" + name + ".forma", "wait:4"],
}));
fs.writeFileSync(path.join(out, "prep.json"), JSON.stringify({ width: 1600, height: 900, out: slash(out) + "/prep", shots }, null, 1));
console.log("wrote", path.join(out, "prep.json"), shots.map((s) => s.name + " " + s.do.length).join(", "));
