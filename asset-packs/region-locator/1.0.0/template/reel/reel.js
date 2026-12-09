import {WIDTH, HEIGHT, DURATION, buildMap} from "./locator.js";

const canvas = document.querySelector("#map");
const ctx = canvas.getContext("2d");
const defaultPalette = {
  background: "#162925", background_secondary: "#284539", accent: "#edc78a",
  accent_secondary: "#db9c85", text: "#f6efe0", muted: "#c5cfc3"
};

async function read(name, optional = false) {
  const response = await fetch("../" + name);
  if (optional && response.status === 404) return {};
  if (!response.ok) throw new Error("无法读取 " + name);
  return response.json();
}

function smooth(value) {
  const t = Math.max(0, Math.min(1, value));
  return t * t * (3 - 2 * t);
}

function intersects(a, b) {
  return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y;
}

function circle(x, y, radius, color, width = 0) {
  ctx.beginPath();
  ctx.arc(x, y, radius, 0, 2 * Math.PI);
  if (width) {
    ctx.strokeStyle = color;
    ctx.lineWidth = width;
    ctx.stroke();
  } else {
    ctx.fillStyle = color;
    ctx.fill();
  }
}

function drawMap(model, palette) {
  ctx.save();
  ctx.beginPath();
  ctx.rect(84, 365, 912, 1170);
  ctx.clip();
  for (const shape of model.shapes) {
    ctx.beginPath();
    for (const coordinates of shape.paths) {
      coordinates.forEach((coordinate, i) => {
        const [x, y] = model.project(coordinate);
        if (i === 0) ctx.moveTo(x, y);
        else ctx.lineTo(x, y);
      });
      if (shape.area) ctx.closePath();
    }
    if (shape.area) {
      ctx.fillStyle = shape.role === "region" ? palette.background_secondary : "#315b59";
      ctx.fill("evenodd");
    }
    ctx.strokeStyle = shape.role === "region" ? palette.muted : "#6ba5a0";
    ctx.lineWidth = shape.role === "region" ? 2 : 3;
    ctx.globalAlpha = shape.role === "region" ? .88 : .68;
    ctx.stroke();
    ctx.globalAlpha = 1;
  }
  ctx.restore();
}

function layoutLabels(model, font) {
  const places = [model.target, ...model.references].map((place, i) => ({
    ...place, target: i === 0, point: model.project(place.position)
  }));
  const occupied = places.map(({point: [x, y]}) => ({x: x - 19, y: y - 19, w: 38, h: 38}));
  return places.map(place => {
    const [x, y] = place.point;
    const size = place.target ? 46 : 33;
    ctx.font = `700 ${size}px ${font}`;
    const w = Math.ceil(ctx.measureText(place.label).width) + 24;
    const h = size + 22;
    for (const gap of [24, 56, 96, 158, 240]) {
      const positions = [[x + gap, y - h / 2], [x - gap - w, y - h / 2],
        [x - w / 2, y - gap - h], [x - w / 2, y + gap],
        [x + gap, y - gap - h], [x - gap - w, y + gap]];
      for (const [left, top] of positions) {
        const box = {x: left, y: top, w, h};
        if (left >= 78 && left + w <= 1002 && top >= 365 && top + h <= 1515 &&
            !occupied.some(previous => intersects(previous, box))) {
          occupied.push(box);
          return {...place, box, size};
        }
      }
    }
    throw new Error(place.label + "缺少可读的标注位置，请减少邻近参照");
  });
}

try {
  const [scene, basemap, style] = await Promise.all([
    read("scene.json"), read("base-map.geojson"), read("creation-style.json", true)
  ]);
  const model = buildMap(scene, basemap);
  const palette = {...defaultPalette, ...style.palette};
  const font = style.typography?.font_family
    ? JSON.stringify(style.typography.font_family) + ', "Microsoft YaHei", sans-serif'
    : '"Microsoft YaHei", sans-serif';
  await document.fonts.ready;
  const pixelScale = window.devicePixelRatio;
  canvas.width = WIDTH * pixelScale;
  canvas.height = HEIGHT * pixelScale;
  ctx.scale(pixelScale, pixelScale);
  const labels = layoutLabels(model, font);
  const align = style.layout?.title_align === "left" ? "left" : "center";
  const titleX = align === "center" ? 540 : 90;

  function write(value, x, y, size, color, weight = 600, textAlign = "left", max = 900) {
    ctx.fillStyle = color;
    ctx.textAlign = textAlign;
    ctx.font = `${weight} ${size}px ${font}`;
    const width = ctx.measureText(value).width;
    if (width > max) ctx.font = `${weight} ${Math.floor(size * max / width)}px ${font}`;
    ctx.fillText(value, x, y);
  }

  function renderAt(time) {
    const t = Math.max(0, Math.min(DURATION, time));
    ctx.globalAlpha = 1;
    ctx.clearRect(0, 0, WIDTH, HEIGHT);
    ctx.fillStyle = palette.background;
    ctx.fillRect(0, 0, WIDTH, HEIGHT);
    write(model.region, titleX, 244, 94, palette.text, style.typography?.title_weight ?? 800, align);
    ctx.strokeStyle = palette.accent;
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(90, 312);
    ctx.lineTo(990, 312);
    ctx.stroke();
    drawMap(model, palette);
    for (const {label, target, point: [x, y], box, size} of labels) {
      const reveal = target ? smooth((t - .85) / .65) : smooth((t - .28) / .49);
      if (!reveal) continue;
      ctx.globalAlpha = reveal;
      const color = target ? palette.accent : palette.text;
      if (target) circle(x, y, 21 + 11 * smooth((t - 1.03) / 2.6), color, 2);
      circle(x, y, target ? 12 : 7, color);
      ctx.strokeStyle = color;
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      ctx.moveTo(x, y);
      ctx.lineTo(Math.max(box.x, Math.min(x, box.x + box.w)), box.y + box.h / 2);
      ctx.stroke();
      ctx.fillStyle = palette.background;
      ctx.fillRect(box.x, box.y, box.w, box.h);
      write(label, box.x + 12, box.y + size + 4, size, color, 700);
    }
    ctx.globalAlpha = 1;
    write(model.source, 90, 1700, 28, palette.muted, 500);
  }
  window.renderAt = renderAt;
  window.__AUDIT_META__ = () => ({title: model.region});
  renderAt(0);
  window.__READY__ = true;
} catch (error) {
  window.__RENDER_ERROR__ = error.message;
}
