// build.js cuts the trailer from the recorded segments (record.ps1):
// title card, the clips (trimmed, sped up, cropped in on the viewport,
// captioned), the end card, joined by crossfades over the music, into
// tools/trailer/out/forma_trailer.mp4. The cards and captions are HTML drawn
// by headless Edge (EDGE=<path to msedge.exe or chrome.exe> to use another).
//
//   node tools/trailer/build.js
const fs = require("fs");
const path = require("path");
const { execFileSync } = require("child_process");

const here = __dirname;
const root = path.join(here, "..", "..");
const out = path.join(here, "out");
const cut = path.join(out, "cut");
fs.mkdirSync(cut, { recursive: true });
const url = (p) => "file:///" + p.split(path.sep).join("/");

const FPS = 30;
const FADE = 0.5; // crossfade between clips, s
const music = path.join(here, "music", "ruskerdax_-_scaling_up.flac");
const VERSION = process.env.FORMA_VERSION || "0.6.1";
// the start-up time record.ps1 measured (a release build's "ready in")
const BOOT_MS = parseInt(fs.readFileSync(path.join(out, "boot_ms.txt"), "utf8"), 10);
const bootS = (BOOT_MS / 1000).toFixed(2);

// the viewport's middle in the 1920 × 1080 recordings; "crop" clips show
// 1440 × 810 round it, scaled up, so the model reads on a small screen
const crop = "1440:810:212:129";
const scaled = (c) => `crop=${c === true ? crop : c},scale=1920:1080:flags=lanczos`;

// seg: the recording; from / to: seconds of it (< 0: from its end);
// speed; crop (true: round the viewport, or w:h:x:y); cap: the caption
const clips = [
  { seg: "boot", boot: true, from: 0.1, to: 2.4, cap: `Opens in ${bootS} s, ready to model` },
  { seg: "sketch", from: 0.4, to: -0.2, speed: 2.2, crop: true, cap: "Sketch with constraints and dimensions, solved as you draw" },
  { seg: "part", from: 0.4, to: -12.3, speed: 3, crop: true, cap: "Extrude, fillet, holes, patterns and chamfers" },
  { seg: "part", from: -10.2, to: -0.1, speed: 1.35, crop: true, cap: "On a geometry kernel of its own, written in Go" },
  { seg: "edit", from: 1.3, to: -0.3, speed: 1.8, cap: "Change any step of the history and the rest follows" },
{ seg: "drag", from: 1.0, to: -0.2, speed: 1.6, crop: true, cap: "Drag the arrows to resize, the sizes follow" },
  { seg: "section", from: 1.3, to: -0.2, speed: 2.2, cap: "Shells, section views and mass properties" },
{ seg: "stress", from: 1.3, to: -0.2, speed: 1.8, cap: "Stress analysis: hold it, load it, see how it bends" },
  { seg: "drawing", from: 1.35, to: -0.1, speed: 1, cap: "Drawings with sections, dimensions and a title block" },
  { seg: "step", from: 0.2, to: -0.1, speed: 1, cap: "STEP in and out" },
{ seg: "print", from: 1.3, to: -0.2, speed: 2.2, crop: true, cap: "Split it for the printer, colour the parts, export 3MF" },
  { seg: "assembly", from: 0.3, to: -0.1, speed: 1.3, cap: "Assemblies with joints and clash checks" },
{ seg: "screws", from: 1.3, to: -0.2, speed: 2.2, crop: true, cap: "ISO screws go into their holes and stay with them" },
  { seg: "code", from: 0.6, to: -0.1, speed: 1.25, crop: "1280:720:40:95", cap: "Write the Arduino code in Forma, compile it and load it" },
  { seg: "motion", from: 0.5, to: -0.1, speed: 1, cap: "Arduino sketches run on an emulated Uno and drive the joints" },
  { seg: "wiring", from: 0.8, to: -0.1, speed: 1, crop: "1320:742:580:110", cap: "Circuits wired pin to pin, simulated as they run" },
  { seg: "examples", from: 0.3, to: -0.1, speed: 1.25, crop: true, cap: "Made in Forma" },
  { seg: "rename", from: 1.3, to: -0.3, speed: 1.15, crop: "1400:788:520:120", cap: "Retype the text and the emboss follows, live" },
];

const ff = (args) => execFileSync("ffmpeg", ["-hide_banner", "-loglevel", "error", "-y", ...args], { stdio: "inherit" });
const dur = (f) =>
  parseFloat(execFileSync("ffprobe", ["-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", f]).toString());

// --- cards and captions, drawn by Edge ---
const edge =
  process.env.EDGE ||
  [
    "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe",
    "C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe",
  ].find((p) => fs.existsSync(p));
if (!edge) throw new Error("no Edge: set EDGE to a Chromium browser");

const font = url(path.join(root, "assets", "fonts", "Inter-Medium.ttf"));
const mark = url(path.join(root, "docs", "logo", "forma_mark.svg"));
const style = `
@font-face { font-family: Inter; src: url("${font}"); }
html, body { margin: 0; width: 1920px; height: 1080px; overflow: hidden; }
body { font-family: Inter, "Segoe UI", sans-serif; color: #e8ebf0; }
.card { width: 1920px; height: 1080px; display: flex; flex-direction: column; align-items: center; justify-content: center;
  background: radial-gradient(ellipse at 50% 42%, #232934 0%, #13161b 62%, #0d0f13 100%); }
.word { display: flex; align-items: center; gap: 44px; }
.word img { width: 300px; height: 300px; }
.name { font-size: 196px; font-weight: 700; letter-spacing: -6px; color: #e09e47; line-height: 1; }
.sub { font-size: 40px; letter-spacing: 6px; color: #8a94a6; margin-top: 10px; }
.tag { font-size: 44px; color: #c9cfd8; margin-top: 70px; }
.small { font-size: 30px; color: #8a94a6; margin-top: 18px; }
.links { font-size: 40px; color: #e8ebf0; margin-top: 64px; line-height: 1.6; text-align: center; }
.credit { position: absolute; bottom: 44px; font-size: 22px; color: #6b7484; }
.cap { position: absolute; left: 0; right: 0; bottom: 92px; display: flex; justify-content: center; }
.cap span { background: rgba(14, 16, 20, 0.86); border: 1px solid rgba(224, 158, 71, 0.55); border-radius: 18px;
  padding: 20px 40px; font-size: 40px; color: #f2f4f7; box-shadow: 0 10px 40px rgba(0,0,0,.35); }
.desk { width: 1920px; height: 1080px; background: radial-gradient(ellipse at 50% 45%, #1d2430 0%, #10141a 70%); }
.icon { position: absolute; left: 50%; top: 50%; width: 190px; margin: -130px 0 0 -95px; padding: 18px 0 14px;
  border-radius: 16px; text-align: center; font-size: 26px; color: #e8ebf0; border: 2px solid transparent; }
.icon img { width: 128px; height: 128px; display: block; margin: 0 auto 12px; }
.icon.on { background: rgba(120, 160, 230, 0.22); border-color: rgba(140, 180, 240, 0.55); }
.arrow { position: absolute; left: 1000px; top: 560px; width: 34px; }
.watch span { font-variant-numeric: tabular-nums; }
.cap b { color: #e09e47; font-weight: 500; }
`;
const wordmark = `<div class="word"><img src="${mark}"><div><div class="name">Forma</div><div class="sub">PARAMETRIC CAD</div></div></div>`;

const shoot = (name, body, transparent) => {
  const html = path.join(cut, name + ".html");
  const png = path.join(cut, name + ".png");
  fs.writeFileSync(html, `<!doctype html><meta charset="utf-8"><style>${style}</style><body>${body}</body>`);
  fs.rmSync(png, { force: true });
  // a profile of its own, so it never hands the page to an Edge already
  // running; now and then it still draws nothing, so try again
  for (let i = 0; i < 4 && !fs.existsSync(png); i++) {
    try {
      execFileSync(edge, [
        "--headless=new", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
        "--user-data-dir=" + path.join(cut, "edge-profile"), "--no-first-run",
        ...(transparent ? ["--default-background-color=00000000"] : []),
        "--window-size=1920,1080", "--screenshot=" + png, url(html),
      ], { stdio: "ignore", timeout: 30000 });
    } catch (e) {}
    // msedge.exe can return before the browser it started has written the file
    for (let w = 0; w < 60 && !fs.existsSync(png); w++) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 250);
  }
  if (!fs.existsSync(png)) throw new Error("Edge drew no " + png);
  return png;
};

const title = shoot("title", `<div class="card">${wordmark}
  <div class="tag">A parametric 3D CAD with its own geometry kernel, written in Go</div></div>`);
const end = shoot("end", `<div class="card">${wordmark}
  <div class="tag">Free and open source &nbsp;·&nbsp; Windows, macOS and Linux</div>
  <div class="links">forma.xyz.br<br>github.com/pietromezzadri/Forma</div>
  <div class="small">Version ${VERSION}</div>
  <div class="credit">Music: “Scaling Up” by Ruskerdax (CC0)</div></div>`);
const caps = clips.map((c, i) => shoot(`cap_${i}`, `<div class="cap"><span>${c.cap}</span></div>`, true));

// --- the clips ---
const parts = [];

// the boot clip: a desktop with Forma's icon, double-clicked; a stopwatch
// runs for the measured start-up time, frame by frame, then the window's
// own first frames (the recording starts at the app's first frame) under
// the caption
const icon = url(path.join(root, "app", "icons", "forma_256.png"));
const arrow = `<svg class="arrow" viewBox="0 0 24 36"><path d="M1 1 L1 29 L8 22 L13 34 L18 32 L13 20 L23 20 Z" fill="#fff" stroke="#111" stroke-width="1.6" stroke-linejoin="round"/></svg>`;
const watch = (t) => `<div class="cap watch"><span><b>Starting</b>&nbsp; ${t.toFixed(2)} s</span></div>`;
const desk = (t, on) => `<div class="desk"><div class="icon${on ? " on" : ""}"><img src="${icon}">Forma</div>${arrow}${watch(t)}</div>`;
const bootClip = (c, cap) => {
  const seq = path.join(cut, "boot_seq");
  fs.rmSync(seq, { recursive: true, force: true });
  fs.mkdirSync(seq);
  const frames = [];
  const idle = shoot("boot_idle", desk(0, false));
  for (let k = 0; k < 24; k++) frames.push(idle);
  const n = Math.max(1, Math.round((BOOT_MS / 1000) * FPS));
  for (let k = 0; k < n; k++) frames.push(shoot(`boot_${k}`, desk((k / n) * BOOT_MS / 1000, true)));
  frames.forEach((p, k) => fs.copyFileSync(p, path.join(seq, `f_${String(k).padStart(3, "0")}.png`)));
  const src = path.join(out, "seg", c.seg + ".mp4");
  const app = c.to - c.from;
  const f = path.join(cut, "01_boot.mp4");
  const co = frames.length / FPS + app - FADE - 0.45;
  ff(["-framerate", String(FPS), "-i", path.join(seq, "f_%03d.png"), "-i", src, "-loop", "1", "-i", cap,
    "-filter_complex",
    `[0:v]format=yuv420p,setsar=1[d];[1:v]trim=start=${c.from}:end=${c.to},setpts=PTS-STARTPTS,fps=${FPS},format=yuv420p,setsar=1[a];` +
    `[d][a]concat=n=2:v=1[j];` +
    // the caption takes the stopwatch's place at the cut
    `[2:v]format=rgba,fade=t=in:st=${(frames.length / FPS).toFixed(3)}:d=0.03:alpha=1,fade=t=out:st=${co.toFixed(3)}:d=0.35:alpha=1[c];` +
    `[j][c]overlay=0:0:shortest=1,format=yuv420p[o]`,
    "-map", "[o]", "-t", (frames.length / FPS + app).toFixed(3), "-c:v", "libx264", "-crf", "8", "-r", String(FPS), f]);
  console.log(`${path.basename(f)}  ${(frames.length / FPS + app).toFixed(1)} s`);
  return f;
};
const still = (png, secs, name) => {
  const f = path.join(cut, name + ".mp4");
  ff(["-loop", "1", "-framerate", String(FPS), "-t", String(secs), "-i", png,
    "-vf", "format=yuv420p", "-c:v", "libx264", "-crf", "8", "-r", String(FPS), f]);
  return f;
};
parts.push(still(title, 4.2, "00_title"));
clips.forEach((c, i) => {
  if (c.boot) return parts.push(bootClip(c, caps[i]));
  const src = path.join(out, "seg", c.seg + ".mp4");
  const len = dur(src);
  const at = (x) => (x < 0 ? len + x : x);
  const from = at(c.from), to = at(c.to);
  const d = (to - from) / c.speed;
  const f = path.join(cut, `${String(i + 1).padStart(2, "0")}_${c.seg}.mp4`);
  const v = [`trim=start=${from}:end=${to}`, "setpts=(PTS-STARTPTS)/" + c.speed, ...(c.crop ? [scaled(c.crop)] : []), `fps=${FPS}`];
  // the caption fades in after the crossfade and out before the next
  const ci = FADE + 0.15, co = Math.max(ci + 1, d - FADE - 0.45);
  ff(["-i", src, "-loop", "1", "-i", caps[i], "-filter_complex",
    `[0:v]${v.join(",")}[v];[1:v]format=rgba,fade=t=in:st=${ci}:d=0.35:alpha=1,fade=t=out:st=${co}:d=0.35:alpha=1[c];` +
    `[v][c]overlay=0:0:shortest=1,format=yuv420p[o]`,
    "-map", "[o]", "-t", d.toFixed(3), "-c:v", "libx264", "-crf", "8", "-r", String(FPS), f]);
  parts.push(f);
  console.log(`${path.basename(f)}  ${d.toFixed(1)} s`);
});
parts.push(still(end, 6, "99_end"));

// --- joined by crossfades, over the music ---
const lens = parts.map(dur);
let chain = "", last = "[0:v]", t = 0;
for (let i = 1; i < parts.length; i++) {
  t += lens[i - 1] - FADE;
  const o = i === parts.length - 1 ? "[vx]" : `[x${i}]`;
  chain += `${last}[${i}:v]xfade=transition=fade:duration=${FADE}:offset=${t.toFixed(3)}${o};`;
  last = o;
}
const total = t + lens[lens.length - 1];
const fadeIn = "fade=t=in:st=0:d=0.8", fadeOut = `fade=t=out:st=${(total - 1.2).toFixed(2)}:d=1.2`;
const a = parts.length;
// joined once into a near-lossless master, then encoded twice: a 1080p
// file to share, and one for YouTube — scaled to 1440p (YouTube streams
// 1440p uploads with a better codec and more bits, so even the 1080p
// stream of it is sharper), at a high bitrate, 48 kHz audio, BT.709 tags
const master = path.join(cut, "master.mkv");
ff([
  ...parts.flatMap((p) => ["-i", p]), "-i", music,
  "-filter_complex",
  chain + `[vx]${fadeIn},${fadeOut}[v];` +
    `[${a}:a]atrim=0:${total.toFixed(3)},afade=t=in:st=0:d=1,afade=t=out:st=${(total - 3.5).toFixed(2)}:d=3.5,loudnorm=I=-14:TP=-1:LRA=11,aresample=48000[a]`,
  "-map", "[v]", "-map", "[a]", "-c:v", "libx264", "-preset", "medium", "-qp", "0", "-pix_fmt", "yuv420p",
  "-c:a", "flac", master,
]);
const tags = ["-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", "-color_range", "tv"];
const trailer = path.join(out, "forma_trailer.mp4");
ff(["-i", master, "-c:v", "libx264", "-preset", "slow", "-crf", "18", "-pix_fmt", "yuv420p", ...tags,
  "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", trailer]);
const youtube = path.join(out, "forma_trailer_youtube.mp4");
ff(["-i", master, "-vf", "scale=2560:1440:flags=lanczos", "-c:v", "libx264", "-preset", "slow", "-crf", "14",
  "-profile:v", "high", "-bf", "2", "-g", String(FPS / 2), "-pix_fmt", "yuv420p", ...tags,
  "-c:a", "aac", "-b:a", "384k", "-ar", "48000", "-movflags", "+faststart", youtube]);
console.log(`wrote ${trailer} and ${youtube}: ${total.toFixed(1)} s`);
