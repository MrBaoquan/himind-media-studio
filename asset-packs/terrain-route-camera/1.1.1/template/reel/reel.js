import {WIDTH, HEIGHT, FPS, DURATION, cameraAt, lerp, projectWorld, smooth, validate} from "./route.js";

let gold = "#edc78a";
let light = "#f6efe0";
let rust = "#e6a38d";
let muted = "#c5cfc3";
let ink = "#162925";
const serif = '"Noto Serif SC", SimSun, serif';
let sans = '"Microsoft YaHei", sans-serif';
let projectLayout;
let titleWeight = 700;
const canvas = document.querySelector("#labels");
const ctx = canvas.getContext("2d");
const plane = document.querySelector("#plane");
const image = document.querySelector("#terrain");

async function json(name) {
  const response = await fetch("../" + name);
  if (!response.ok) throw new Error("Missing " + name + " (HTTP " + response.status + ")");
  return response.json();
}

function line(from, to, color, width, dash = []) {
  ctx.beginPath();
  ctx.setLineDash(dash);
  ctx.lineWidth = width;
  ctx.strokeStyle = color;
  ctx.lineCap = "round";
  ctx.moveTo(...from);
  ctx.lineTo(...to);
  ctx.stroke();
  ctx.setLineDash([]);
}

function ring([x, y], radius, color, dash = []) {
  ctx.beginPath();
  ctx.setLineDash(dash);
  ctx.strokeStyle = color;
  ctx.lineWidth = 1.7;
  ctx.arc(x, y, radius, 0, Math.PI * 2);
  ctx.stroke();
  ctx.setLineDash([]);
}

function dot([x, y], radius, color) {
  ctx.beginPath();
  ctx.fillStyle = color;
  ctx.arc(x, y, radius, 0, Math.PI * 2);
  ctx.fill();
}

function write(content, x, baseline, font, color, maxWidth = Infinity) {
  ctx.font = font;
  const size = Number(font.match(/(\d+)px/)[1]);
  if (ctx.measureText(content).width > maxWidth) {
    ctx.font = font.replace(size + "px", Math.floor(size * maxWidth / ctx.measureText(content).width) + "px");
  }
  ctx.fillStyle = color;
  ctx.shadowColor = "#101e1d";
  ctx.shadowBlur = 12;
  ctx.fillText(content, x, baseline);
  ctx.shadowBlur = 0;
}

function overlaps(a, b) {
  return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y;
}

function mapLabels(points, occupied) {
  const labels = [];
  for (const marker of [...points].reverse()) {
    const {site, point: [x, y], alpha, key} = marker;
    if (alpha <= .02 || x < 56 || x > WIDTH - 56 || y < 110 || y > HEIGHT - 110) continue;
    const fontSize = key ? 42 : 34;
    const font = "bold " + fontSize + "px " + sans;
    ctx.font = font;
    const width = Math.ceil(ctx.measureText(site.label).width);
    const labelBox = {w: width + 14, h: fontSize * 1.18 + 14};
    const candidates = [
      [x + 26, y - 42], [x - width - 26, y - 42], [x + 26, y + 18],
      [x - width - 26, y + 18], [x - width / 2, y - 90], [x - width / 2, y + 52],
    ];
    const layout = candidates.map(([left, top]) => ({x: left - 7, y: top - 7, ...labelBox}))
      .find(box => box.x >= 62 && box.x + box.w <= WIDTH - 86 &&
        box.y >= 367 && box.y + box.h <= 1630 && occupied.every(other => !overlaps(box, other)));
    if (!layout) continue;
    occupied.push(layout);
    labels.push({site, x: layout.x + 7, y: layout.y + 7 + fontSize * .9, alpha, key, font});
  }
  return labels;
}

let scene, terrain, anchors;

function renderAt(seconds) {
  const time = Math.min(DURATION - 1 / FPS, Math.max(0, seconds));
  const camera = cameraAt(time, scene.camera, terrain);
  const scale = camera.scale / terrain.unit;
  plane.style.transform = camera.css;
  image.style.left = camera.left + "px";
  image.style.top = camera.top + "px";
  image.style.width = terrain.width * scale + "px";
  image.style.height = terrain.height * scale + "px";

  ctx.clearRect(0, 0, WIDTH, HEIGHT);
  const points = scene.sites.map((site, index) => ({
    site,
    point: camera.project(anchors[index]),
    alpha: (index === 0 ? 1 : smooth(time, site.arrive - .12, site.arrive + .24)) *
      (site.hide === undefined ? 1 : 1 - smooth(time, site.hide, site.hide + .32)),
    key: index === 0 || index === scene.sites.length - 1,
  }));
  for (let index = 1; index < points.length; index++) {
    const {site} = points[index];
    const progress = smooth(time, site.depart, site.arrive);
    if (progress <= 0) continue;
    const start = anchors[index - 1];
    const end = anchors[index];
    const head = camera.project(start.map((value, axis) => lerp(value, end[axis], progress)));
    const from = points[index - 1].point;
    ctx.globalAlpha = site.hide !== undefined ? .76 : 1;
    line(from, head, "#142322", 8, [9, 13]);
    line(from, head, rust, 4, [9, 13]);
    if (progress < 1) dot(head, 5, rust);
  }
  for (const {site, point, alpha, key} of points) {
    ctx.globalAlpha = alpha;
    if (site.approximate) ring(point, key ? 27 : 20, gold, [3, 6]);
    else if (key) ring(point, 20, gold);
    dot(point, key ? 10 : 8, ink);
    dot(point, key ? 7.5 : 5.5, key ? gold : rust);
  }

  const occupied = points.filter(({alpha}) => alpha > .08).map(({point: [x, y]}) => ({x: x - 19, y: y - 19, w: 38, h: 38}));
  if (scene.hold) occupied.push({x: 90, y: 1350, w: 806, h: 242});
  const labels = mapLabels(points, occupied);
  for (const {site, x, y, alpha, key, font} of labels) {
    ctx.globalAlpha = alpha;
    write(site.label, x, y, font, key ? gold : light);
  }

  ctx.globalAlpha = 1;
  const align = projectLayout?.title_align === "center" ? "center" : "left";
  ctx.textAlign = align;
  const headingX = align === "center" ? WIDTH / 2 : 102;
  write(scene.era, headingX, 240, "75px Georgia, " + serif, gold, 850);
  write(scene.title, headingX, 320, titleWeight + " 54px " + (projectLayout ? sans : serif), light, 850);
  ctx.textAlign = "left";
  line([103, 343], [178, 343], "#c7a577", 2);
  if (scene.hold) {
    const hold = scene.hold;
    ctx.globalAlpha = smooth(time, hold.at, hold.at + .26);
    line([102, 1370], [169, 1370], gold, 2);
    write([hold.prefix, hold.value, hold.unit].filter(Boolean).join(" "), 102, 1486, "88px Georgia, " + serif, gold, 785);
    write(hold.detail, 106, 1553, "32px " + sans, light, 775);
  }
  ctx.globalAlpha = 1;
  line([103, 1664], [159, 1664], "#c5cfc399", 1.5);
  const margin = (projectLayout?.label_margin_percent ?? 9.45) * WIDTH / 100;
  write(scene.note, margin, 1706, "24px " + sans, muted, WIDTH - 2 * margin);
  return labels.map(({site}) => site.id);
}

try {
  [scene, terrain] = await Promise.all([json("scene.json"), json("terrain.json")]);
  const styleResponse = await fetch("../creation-style.json");
  if (styleResponse.ok) {
    const {palette = {}, typography = {}, layout} = await styleResponse.json();
    gold = palette.accent ?? gold;
    light = palette.text ?? light;
    rust = palette.accent_secondary ?? rust;
    muted = palette.muted ?? muted;
    ink = palette.background ?? ink;
    sans = typography.font_family ? JSON.stringify(typography.font_family) + ", " + sans : sans;
    titleWeight = typography.title_weight ?? titleWeight;
    projectLayout = layout;
    document.documentElement.style.backgroundColor = ink;
  }
  validate(scene, terrain);
  if (!["terrain.jpg", "terrain.png", "terrain.svg"].includes(terrain.image)) {
    throw new Error("terrain.image must name a local terrain.jpg, terrain.png, or terrain.svg");
  }
  image.src = "../" + terrain.image;
  await Promise.all([image.decode(), document.fonts.ready]);
  if (image.naturalWidth !== terrain.width || image.naturalHeight !== terrain.height) {
    throw new Error("Terrain dimensions differ from terrain.json");
  }
  anchors = scene.sites.map(site => projectWorld(site, terrain.side));
  const pixelScale = window.devicePixelRatio;
  canvas.width = WIDTH * pixelScale;
  canvas.height = HEIGHT * pixelScale;
  canvas.style.width = WIDTH + "px";
  canvas.style.height = HEIGHT + "px";
  ctx.scale(pixelScale, pixelScale);
  const displayScale = window.innerWidth / WIDTH;
  document.querySelector("#frame").style.transform = "scale(" + displayScale + ")";
  window.renderAt = renderAt;
  window.__AUDIT_META__ = () => ({title: scene.title});
  renderAt(0);
  window.__READY__ = true;
} catch (error) {
  window.__RENDER_ERROR__ = error.message;
  const failure = document.querySelector("#failure");
  failure.textContent = error.message;
  failure.hidden = false;
  throw error;
}
