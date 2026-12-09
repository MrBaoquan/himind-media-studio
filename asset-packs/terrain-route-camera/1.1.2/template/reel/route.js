export const WIDTH = 1080;
export const HEIGHT = 1920;
export const FPS = 30;
export const DURATION = 8;
const LATITUDE_LIMIT = 85.05112878;
const radians = Math.PI / 180;
const [cx, cy] = [WIDTH / 2, HEIGHT / 2];
const focal = 3550;
const corners = [[0, 0], [WIDTH, 0], [0, HEIGHT], [WIDTH, HEIGHT]];

function need(condition, message) {
  if (!condition) throw new Error(message);
}

function number(value, min, max, field) {
  need(Number.isFinite(value) && value >= min && value <= max,
    field + " must be a number from " + min + " to " + max);
}

function text(value, max, field) {
  need(typeof value === "string" && value.trim().length > 0 && value.length <= max,
    field + " must contain 1 to " + max + " characters");
}

function location(value, field) {
  number(value?.lon, -180, 180, field + ".lon");
  number(value?.lat, -LATITUDE_LIMIT, LATITUDE_LIMIT, field + ".lat");
}

function timeWindow(value, field) {
  need(Array.isArray(value) && value.length === 2, field + " must contain two times");
  number(value[0], 0, DURATION, field + "[0]");
  number(value[1], 0, DURATION, field + "[1]");
  need(value[0] < value[1], field + " must increase");
}

export function validate(scene, terrain) {
  need(scene?.schema === "himind.video.terrain-route.v1", "Unsupported route schema");
  text(scene.era, 12, "era");
  text(scene.title, 18, "title");
  text(scene.note, 36, "note");
  number(terrain?.width, 256, 8192, "terrain.width");
  number(terrain.height, 256, 8192, "terrain.height");
  number(terrain.side, 256, 1e9, "terrain.side");
  number(terrain.unit, .01, 100, "terrain.unit");
  need(Array.isArray(terrain.origin) && terrain.origin.length === 2, "terrain.origin must contain x and y");
  terrain.origin.forEach((origin, axis) => {
    const extent = (axis === 0 ? terrain.width : terrain.height) / terrain.unit;
    number(origin, 0, terrain.side - extent, "terrain.origin[" + axis + "]");
  });

  const camera = scene.camera;
  for (const name of ["from", "to"]) {
    const position = camera?.[name];
    location(position, "camera." + name);
    number(position.span, 100, terrain.side, "camera." + name + ".span");
  }
  timeWindow(camera.move, "camera.move");
  if (camera.tilt) {
    number(camera.tilt.pitch, 0, 30, "camera.tilt.pitch");
    number(camera.tilt.roll, -6, 6, "camera.tilt.roll");
    timeWindow(camera.tilt.enter, "camera.tilt.enter");
    timeWindow(camera.tilt.exit, "camera.tilt.exit");
    need(camera.tilt.enter[1] <= camera.tilt.exit[0], "camera.tilt windows overlap");
  }

  need(Array.isArray(scene.sites) && scene.sites.length >= 2 && scene.sites.length <= 8,
    "sites must contain 2 to 8 ordered anchors");
  const ids = new Set();
  for (const [i, site] of scene.sites.entries()) {
    const field = "sites[" + i + "]";
    location(site, field);
    text(site.id, 40, field + ".id");
    need(!ids.has(site.id), "Duplicate anchor: " + site.id);
    ids.add(site.id);
    text(site.label, 12, field + ".label");
    number(site.arrive, 0, DURATION - 1, field + ".arrive");
    need(i !== 0 || site.arrive === 0, "The first anchor must arrive at 0 seconds");
    if (i > 0) {
      number(site.depart, scene.sites[i - 1].arrive, site.arrive, field + ".depart");
      need(site.depart < site.arrive, field + " route segment has no travel time");
    }
    if (site.hide !== undefined) {
      number(site.hide, site.arrive + .4, DURATION - .25, field + ".hide");
      need(i !== scene.sites.length - 1, "The destination must remain visible");
    }
    if (site.approximate !== undefined) {
      need(typeof site.approximate === "boolean", field + ".approximate must be a boolean");
    }
    const [x, y] = projectWorld(site, terrain.side);
    number(x, terrain.origin[0], terrain.origin[0] + terrain.width / terrain.unit, field + ".x");
    number(y, terrain.origin[1], terrain.origin[1] + terrain.height / terrain.unit, field + ".y");
  }
  if (scene.hold) {
    const hold = scene.hold;
    text(hold.value, 9, "hold.value");
    text(hold.detail, 24, "hold.detail");
    if (hold.prefix !== undefined) text(hold.prefix, 6, "hold.prefix");
    if (hold.unit !== undefined) text(hold.unit, 6, "hold.unit");
    number(hold.at, scene.sites.at(-1).arrive, DURATION - 1.2, "hold.at");
  }
  for (let frame = 0; frame < DURATION * FPS; frame++) {
    cameraAt(frame / FPS, camera, terrain);
  }
  return scene;
}

export function smooth(time, from, to) {
  const t = Math.max(0, Math.min(1, (time - from) / (to - from)));
  return t * t * (3 - 2 * t);
}

export function lerp(from, to, t) {
  return from + (to - from) * t;
}

export function projectWorld({lon, lat}, side) {
  return [
    (lon + 180) / 360 * side,
    (1 - Math.asinh(Math.tan(lat * radians)) / Math.PI) / 2 * side,
  ];
}

export function cameraAt(time, camera, terrain) {
  const motion = smooth(time, ...camera.move);
  const start = projectWorld(camera.from, terrain.side);
  const end = projectWorld(camera.to, terrain.side);
  const scale = WIDTH / lerp(camera.from.span, camera.to.span, motion);
  const tilt = camera.tilt;
  const amplitude = tilt ? smooth(time, ...tilt.enter) * (1 - smooth(time, ...tilt.exit)) : 0;
  const roll = amplitude * (tilt?.roll ?? 0) * radians;
  const pitch = amplitude * (tilt?.pitch ?? 0) * radians;
  const a = Math.cos(roll);
  const b = Math.sin(roll);
  const c = Math.cos(pitch);
  const k = Math.sin(pitch) / focal;

  // Invert the four screen corners to bound the sampled terrain under the tilted plane.
  const offsets = corners.map(([x, y]) => {
    const sy = y - cy;
    const v = sy / (c + sy * k);
    const u = (x - cx) * (1 - k * v);
    return [(a * u + b * v) / scale, (-b * u + a * v) / scale];
  });
  const aim = terrain.origin.map((origin, axis) => {
    const extent = (axis === 0 ? terrain.width : terrain.height) / terrain.unit;
    const values = offsets.map(point => point[axis]);
    const min = origin - Math.min(...values) + 2;
    const max = origin + extent - Math.max(...values) - 2;
    need(min <= max, "Terrain does not cover the camera at " + time.toFixed(2) + "s");
    return Math.max(min, Math.min(max, lerp(start[axis], end[axis], motion)));
  });
  return {
    scale,
    aim,
    css: "matrix3d(" + [a, b * c, 0, -k * b, -b, a * c, 0, -k * a, 0, 0, 1, 0, 0, 0, 0, 1].join(",") + ")",
    left: cx + (terrain.origin[0] - aim[0]) * scale,
    top: cy + (terrain.origin[1] - aim[1]) * scale,
    project([x, y]) {
      const u = (x - aim[0]) * scale;
      const v = (y - aim[1]) * scale;
      const planeY = b * u + a * v;
      const w = 1 - k * planeY;
      return [cx + (a * u - b * v) / w, cy + c * planeY / w];
    },
  };
}
