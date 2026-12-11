import puppeteer from "puppeteer-core";
import {execFile} from "node:child_process";
import {createServer} from "node:http";
import {access, mkdir, mkdtemp, readFile, rename, rm, writeFile} from "node:fs/promises";
import path from "node:path";
import {fileURLToPath} from "node:url";
import {promisify} from "node:util";
import {DURATION, FPS, WIDTH, HEIGHT, validate} from "./reel/route.js";

const root = path.dirname(fileURLToPath(import.meta.url));
const run = promisify(execFile);
const args = Object.fromEntries(process.argv.slice(2).map((argument) => {
  const [key, ...rest] = argument.slice(2).split("=");
  return [key, rest.length ? rest.join("=") : true];
}));
const files = new Map([
  ["reel/index.html", "text/html; charset=utf-8"],
  ["reel/route.js", "text/javascript; charset=utf-8"],
  ["reel/reel.js", "text/javascript; charset=utf-8"],
  ["scene.json", "application/json"],
  ["terrain.json", "application/json"],
  ["terrain.jpg", "image/jpeg"],
  ["terrain.png", "image/png"],
  ["terrain.svg", "image/svg+xml"],
]);
const ffmpeg = process.env.FFMPEG_PATH || "ffmpeg";
const output = (value, fallback) => path.resolve(root, value || fallback);

const fileNumber = (value, length) => String(value).padStart(length, "0");

function parseSeconds(value) {
  const time = Number(value);
  if (String(value).trim() === "" || !Number.isFinite(time) || time < 0 || time > DURATION + 2) {
    throw new Error("Invalid sample time: " + value);
  }
  return Math.min(time, DURATION - 1 / FPS);
}

function sampleTimes(mode) {
  if (mode === "strip") {
    const [first, last, extra] = String(args.strip).split(":");
    const start = parseSeconds(first);
    const end = parseSeconds(last);
    if (extra !== undefined || end <= start) throw new Error("Expected --strip=start:end");
    return Array.from({length: Math.min(120, 1 + Math.floor((end - start) * FPS))},
      (_, index) => start + index / FPS);
  }
  const value = args[mode] === true ? "0,1.5,3,4.5,6,7.7" : args[mode];
  return String(value).split(",").map(parseSeconds);
}

async function chromePath() {
  if (args.chrome || process.env.CHROME_PATH) return args.chrome || process.env.CHROME_PATH;
  const candidates = process.platform === "win32"
    ? [process.env.ProgramFiles, process.env["ProgramFiles(x86)"], process.env.LOCALAPPDATA]
      .filter(Boolean).flatMap((base) => [
        path.join(base, "Google", "Chrome", "Application", "chrome.exe"),
        path.join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
      ])
    : process.platform === "darwin"
      ? ["/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"]
      : ["/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser"];
  for (const candidate of candidates) {
    if (await access(candidate).then(() => true, () => false)) return candidate;
  }
  throw new Error("Chrome not found. Set CHROME_PATH or pass --chrome.");
}

async function startServer() {
  const server = createServer(async (request, response) => {
    const name = request.url?.split("?")[0].slice(1);
    const contentType = files.get(name);
    if (!contentType) {
      response.writeHead(404).end();
      return;
    }
    try {
      const body = await readFile(path.join(root, name));
      response.writeHead(200, {"content-type": contentType, "cache-control": "no-store"}).end(body);
    } catch {
      response.writeHead(404).end();
    }
  });
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  return server;
}

function frameOptions() {
  const duration = Number(args.duration ?? DURATION);
  if (!Number.isFinite(duration) || duration <= 0 || duration > DURATION) {
    throw new Error("Duration must be at most " + DURATION + " seconds");
  }
  const frameFormat = String(args["frame-format"] || "png").toLowerCase() === "jpg" ? "jpg" : "png";
  return {
    count: Math.max(1, Math.round(duration * FPS)),
    extension: frameFormat,
    directory: output(args["frames-dir"], "out/frames"),
  };
}

async function encode() {
  const frames = frameOptions();
  await Promise.all(Array.from({length: frames.count}, (_, index) =>
    access(path.join(frames.directory, "f" + fileNumber(index, 5) + "." + frames.extension))));
  const file = output(args.out, "out/video.mp4");
  await mkdir(path.dirname(file), {recursive: true});
  const temporary = file + "." + process.pid + ".pending.mp4";
  try {
    const inputArgs = [
      "-y", "-hide_banner", "-loglevel", "error", "-framerate", String(FPS),
      "-i", path.join(frames.directory, "f%05d." + frames.extension),
    ];
    if (args.audio) inputArgs.push("-i", output(args.audio), "-map", "0:v:0", "-map", "1:a:0", "-af", "apad", "-c:a", "aac", "-b:a", "192k");
    await run(ffmpeg, [...inputArgs, "-frames:v", String(frames.count), "-c:v", "libx264", "-preset", "fast",
      "-crf", "16", "-pix_fmt", "yuv420p", "-t", String(frames.count / FPS), "-movflags", "+faststart", temporary]);
    await rename(temporary, file);
  } finally {
    await rm(temporary, {force: true});
  }
  console.log(file);
}

async function screenshot(page, seconds, extension) {
  await page.evaluate((time) => window.renderAt(time), seconds);
  return page.screenshot(extension === "jpg" ? {type: "jpeg", quality: 95} : {type: "png"});
}

async function render(mode) {
  const [scene, terrain] = await Promise.all(["scene.json", "terrain.json"].map(async (name) => {
    return JSON.parse(await readFile(path.join(root, name), "utf8"));
  }));
  validate(scene, terrain);
  if (!["terrain.jpg", "terrain.png", "terrain.svg"].includes(terrain.image)) {
    throw new Error("Expected a local terrain image in terrain.json");
  }
  await access(path.join(root, terrain.image));
  const executablePath = await chromePath();
  const chromeArgs = JSON.parse(process.env.HIMIND_CHROME_ARGS_JSON || "[]");
  const server = await startServer();
  let browser;
  try {
    browser = await puppeteer.launch({
      executablePath,
      headless: true,
      protocolTimeout: 180000,
      args: ["--disable-dev-shm-usage", "--hide-scrollbars", ...chromeArgs],
    });
    const page = await browser.newPage();
    const width = mode === "frames" || mode === "stills" ? WIDTH : Number(args.w || 540);
    if (!Number.isInteger(width) || width < 120 || width > WIDTH) throw new Error("Invalid preview width");
    await page.setViewport({
      width, height: Math.round(width * HEIGHT / WIDTH),
      deviceScaleFactor: mode === "frames" ? 2 : 1,
    });
    await page.goto("http://127.0.0.1:" + server.address().port + "/reel/index.html");
    await page.waitForFunction("window.__READY__ || window.__RENDER_ERROR__", {timeout: 15000});
    const browserError = await page.evaluate(() => window.__RENDER_ERROR__);
    if (browserError) throw new Error(browserError);
    if (mode === "frames") {
      const frames = frameOptions();
      await mkdir(frames.directory, {recursive: true});
      for (let index = 0; index < frames.count; index++) {
        const image = await screenshot(page, index / FPS, frames.extension);
        await writeFile(path.join(frames.directory, "f" + fileNumber(index, 5) + "." + frames.extension), image);
        if ((index + 1) % FPS === 0) console.log((index + 1) + "/" + frames.count + " frames");
      }
    } else if (mode === "stills") {
      const target = output(args.out, "out/stills");
      await mkdir(target, {recursive: true});
      for (const [index, time] of sampleTimes(mode).entries()) {
        await writeFile(path.join(target, "still-" + fileNumber(index + 1, 4) + ".png"),
          await screenshot(page, time, "png"));
      }
    } else {
      const target = output(args.out, mode === "strip" ? "out/check/strip.jpg" : "out/check/sheet.jpg");
      await mkdir(path.dirname(target), {recursive: true});
      const folder = await mkdtemp(path.join(path.dirname(target), ".route-preview-"));
      try {
        const times = sampleTimes(mode);
        const columns = Number(args.cols || 3);
        if (!Number.isInteger(columns) || columns < 1 || columns > 12) throw new Error("Invalid grid column count");
        const rows = Math.ceil(times.length / columns);
        for (const [index, time] of times.entries()) {
          await writeFile(path.join(folder, "f" + fileNumber(index, 3) + ".jpg"), await screenshot(page, time, "jpg"));
        }
        await run(ffmpeg, [
          "-y", "-hide_banner", "-loglevel", "error", "-framerate", "1",
          "-i", path.join(folder, "f%03d.jpg"), "-vf", "tile=" + columns + "x" + rows + ":padding=8:margin=8",
          "-frames:v", "1", "-update", "1", "-q:v", "2", target,
        ]);
      } finally {
        await rm(folder, {recursive: true, force: true});
      }
    }
  } finally {
    try {
      if (browser) await browser.close();
    } finally {
      await new Promise((resolve) => server.close(resolve));
    }
  }
}

const mode = ["frames", "encode", "stills", "sheet", "strip"].filter((name) => Object.hasOwn(args, name));
if (mode.length !== 1) throw new Error("Select one of --frames, --encode, --stills, --sheet or --strip");
if (mode[0] === "encode") await encode();
else await render(mode[0]);
