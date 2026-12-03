#!/usr/bin/env node
import {spawn} from 'node:child_process';
import {createHash} from 'node:crypto';
import {existsSync} from 'node:fs';
import {mkdir, readdir, readFile, stat, writeFile} from 'node:fs/promises';
import path from 'node:path';

const FFMPEG = process.env.FFMPEG_PATH || 'ffmpeg';
const FFPROBE = process.env.FFPROBE_PATH || 'ffprobe';

function parseArgs(argv) {
  const out = {_: []};
  for (let i = 0; i < argv.length; i += 1) {
    const token = argv[i];
    if (!token.startsWith('--')) {
      out._.push(token);
      continue;
    }
    const body = token.slice(2);
    const equals = body.indexOf('=');
    if (equals >= 0) {
      out[body.slice(0, equals)] = body.slice(equals + 1);
    } else if (argv[i + 1] && !argv[i + 1].startsWith('--')) {
      out[body] = argv[++i];
    } else {
      out[body] = true;
    }
  }
  return out;
}

function numberOption(value, fallback, name) {
  if (value === undefined || value === null || value === '') return fallback;
  const parsed = Number(value);
  if (!Number.isFinite(parsed)) throw new Error(`--${name} must be a finite number`);
  return parsed;
}

function absolute(value, base = process.cwd()) {
  return path.resolve(base, String(value));
}

function displayPath(file) {
  return path.relative(process.cwd(), file).replaceAll('\\', '/');
}

async function requireFile(file, label) {
  if (!existsSync(file)) throw new Error(`${label} not found: ${file}`);
  const info = await stat(file);
  if (!info.isFile()) throw new Error(`${label} is not a file: ${file}`);
  return info;
}

async function sha256(file) {
  const buffer = await readFile(file);
  return createHash('sha256').update(buffer).digest('hex');
}

function run(command, args, {allowFailure = false, maxBuffer = 64 * 1024 * 1024} = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, {windowsHide: true, stdio: ['ignore', 'pipe', 'pipe']});
    const stdout = [];
    const stderr = [];
    let stdoutBytes = 0;
    let stderrBytes = 0;
    child.stdout.on('data', (chunk) => {
      stdoutBytes += chunk.length;
      if (stdoutBytes <= maxBuffer) stdout.push(chunk);
    });
    child.stderr.on('data', (chunk) => {
      stderrBytes += chunk.length;
      if (stderrBytes <= maxBuffer) stderr.push(chunk);
    });
    child.on('error', reject);
    child.on('close', (code) => {
      const result = {
        code,
        stdout: Buffer.concat(stdout).toString('utf8'),
        stderr: Buffer.concat(stderr).toString('utf8')
      };
      if (code !== 0 && !allowFailure) {
        const error = new Error(`${command} exited ${code}\n${result.stderr || result.stdout}`);
        error.result = result;
        reject(error);
        return;
      }
      resolve(result);
    });
  });
}

async function probe(file) {
  const result = await run(FFPROBE, [
    '-v', 'error',
    '-show_entries', 'format=duration,size,bit_rate:stream=index,codec_name,codec_type,width,height,r_frame_rate,avg_frame_rate,sample_rate,channels,channel_layout,duration,bit_rate',
    '-of', 'json',
    file
  ]);
  return JSON.parse(result.stdout);
}

function frameRate(stream) {
  const source = String(stream?.avg_frame_rate || stream?.r_frame_rate || '0/1');
  const [numerator, denominator = '1'] = source.split('/').map(Number);
  return denominator ? numerator / denominator : 0;
}

function findStream(probed, type) {
  return (probed.streams || []).find((stream) => stream.codec_type === type);
}

async function resolveFrames(framesDir) {
  const names = (await readdir(framesDir)).filter((name) => /^f\d+\.(png|jpg|jpeg)$/i.test(name)).sort();
  if (!names.length) throw new Error(`no rendered frames found in ${framesDir}`);
  const first = names[0];
  const ext = path.extname(first).slice(1).toLowerCase();
  const indexes = names.filter((name) => path.extname(name).slice(1).toLowerCase() === ext)
    .map((name) => Number(name.match(/^f(\d+)/)[1])).sort((a, b) => a - b);
  if (indexes[0] !== 0) throw new Error(`frame sequence must start at f00000; got ${indexes[0]}`);
  for (let i = 0; i < indexes.length; i += 1) {
    if (indexes[i] !== i) throw new Error(`frame sequence gap at index ${i}`);
  }
  return {names: names.filter((name) => path.extname(name).slice(1).toLowerCase() === ext), ext: ext === 'jpeg' ? 'jpg' : ext};
}

function parseLoudnorm(text) {
  const start = text.lastIndexOf('{');
  const end = text.lastIndexOf('}');
  if (start < 0 || end <= start) throw new Error('loudnorm did not emit JSON measurements');
  return JSON.parse(text.slice(start, end + 1));
}

function parseBlackEvents(text) {
  const events = [];
  const pattern = /black_start:([\d.]+) black_end:([\d.]+) black_duration:([\d.]+)/g;
  for (const match of text.matchAll(pattern)) {
    events.push({start: Number(match[1]), end: Number(match[2]), duration: Number(match[3])});
  }
  return events;
}

function parseFreezeEvents(text) {
  const events = [];
  let current = null;
  for (const line of text.split(/\r?\n/)) {
    const start = line.match(/freeze_start:\s*([\d.]+)/);
    if (start) current = {start: Number(start[1]), duration: null, end: null};
    const duration = line.match(/freeze_duration:\s*([\d.]+)/);
    if (duration && current) current.duration = Number(duration[1]);
    const end = line.match(/freeze_end:\s*([\d.]+)/);
    if (end && current) {
      current.end = Number(end[1]);
      events.push(current);
      current = null;
    }
  }
  if (current) events.push(current);
  return events;
}

async function recordAuthorization(args) {
  const audio = absolute(args.audio || '');
  const out = absolute(args.out || '');
  const statement = String(args.statement || '').trim();
  if (!args.audio || !args.out || !statement) throw new Error('authorize requires --audio, --out and --statement');
  await requireFile(audio, 'audio');
  const probed = await probe(audio);
  const audioStream = findStream(probed, 'audio');
  if (!audioStream) throw new Error('authorization target has no audio stream');
  const output = {
    schema: 'himind.audio-user-authorization.v1',
    status: 'user_confirmed',
    recorded_at: new Date().toISOString(),
    recorded_timezone: args.timezone || 'Asia/Shanghai',
    user_statement: statement,
    scope: {
      this_project: true,
      similar_internal_creations: true,
      public_output: 'not_asserted_by_this_record',
      commercial_distribution: 'not_asserted_by_this_record',
      asset_redistribution: 'not_asserted_by_this_record'
    },
    rights_interpretation: 'This record captures the user confirming use of the source audio. It is not a license grant from the underlying rights holder and must not be interpreted as verified public or commercial clearance.',
    audio: {
      path: displayPath(audio),
      sha256: await sha256(audio),
      size_bytes: (await stat(audio)).size,
      duration_seconds: Number(probed.format?.duration || audioStream.duration || 0),
      codec: audioStream.codec_name,
      sample_rate_hz: Number(audioStream.sample_rate || 0),
      channels: Number(audioStream.channels || 0)
    },
    source_manifest: args['source-manifest'] ? displayPath(absolute(args['source-manifest'])) : null,
    delivery_note: 'Publishing still requires project-owner clearance appropriate to the destination platform.'
  };
  if (args['source-manifest']) {
    const manifestPath = absolute(args['source-manifest']);
    await requireFile(manifestPath, 'source manifest');
    const manifest = JSON.parse(await readFile(manifestPath, 'utf8'));
    output.source_manifest_rights = {
      status: manifest.rights?.status || 'unknown',
      license: manifest.rights?.license || 'unknown',
      preserved: true
    };
  }
  await mkdir(path.dirname(out), {recursive: true});
  await writeFile(out, JSON.stringify(output, null, 2) + '\n', 'utf8');
  console.log(out);
}

async function master(args) {
  if (!args['frames-dir'] || !args.audio || !args.out) throw new Error('master requires --frames-dir, --audio and --out');
  const framesDir = absolute(args['frames-dir']);
  const audio = absolute(args.audio);
  const output = absolute(args.out);
  const fps = numberOption(args.fps, 30, 'fps');
  const width = numberOption(args.width, 1080, 'width');
  const height = numberOption(args.height, 1920, 'height');
  const duration = numberOption(args.duration, null, 'duration');
  const fadeIn = numberOption(args['fade-in'], 0.35, 'fade-in');
  const fadeOut = numberOption(args['fade-out'], 0.85, 'fade-out');
  const lufs = numberOption(args.lufs, -14, 'lufs');
  const truePeak = numberOption(args.tp, -1.5, 'tp');
  const lra = numberOption(args.lra, 11, 'lra');
  const crf = numberOption(args.crf, 18, 'crf');
  const audioBitrate = String(args['audio-bitrate'] || '192k');
  if (!existsSync(framesDir)) throw new Error(`frames directory not found: ${framesDir}`);
  await requireFile(audio, 'audio');
  if (existsSync(output) && args.force !== true && args.force !== 'true') {
    throw new Error(`output already exists: ${output}; pass --force=true to replace it`);
  }
  const frames = await resolveFrames(framesDir);
  const probedAudio = await probe(audio);
  const audioStream = findStream(probedAudio, 'audio');
  if (!audioStream) throw new Error('audio input has no audio stream');
  const finalDuration = duration ?? frames.names.length / fps;
  if (finalDuration <= 0) throw new Error('duration must be positive');
  if (frames.names.length < Math.round(finalDuration * fps)) {
    throw new Error(`not enough frames: need ${Math.round(finalDuration * fps)}, found ${frames.names.length}`);
  }
  const audioDuration = Number(probedAudio.format?.duration || audioStream.duration || 0);
  if (audioDuration + 0.05 < finalDuration) {
    throw new Error(`audio is shorter than target video: audio=${audioDuration.toFixed(3)}s target=${finalDuration.toFixed(3)}s`);
  }
  if (args.authorization) {
    const authorizationPath = absolute(args.authorization);
    await requireFile(authorizationPath, 'authorization record');
    const authorization = JSON.parse(await readFile(authorizationPath, 'utf8'));
    const currentHash = await sha256(audio);
    if (authorization.audio?.sha256 !== currentHash) throw new Error('authorization record does not match the supplied audio SHA-256');
  }
  await mkdir(path.dirname(output), {recursive: true});
  const fadeOutStart = Math.max(0, finalDuration - fadeOut);
  const filter = [
    `[0:v]fade=t=in:st=0:d=${fadeIn},fade=t=out:st=${fadeOutStart}:d=${fadeOut},format=yuv420p[v]`,
    `[1:a]atrim=0:${finalDuration},asetpts=PTS-STARTPTS,loudnorm=I=${lufs}:TP=${truePeak}:LRA=${lra},afade=t=in:st=0:d=${fadeIn},afade=t=out:st=${fadeOutStart}:d=${fadeOut}[a]`
  ].join(';');
  await run(FFMPEG, [
    '-y', '-hide_banner', '-loglevel', 'error',
    '-framerate', String(fps), '-start_number', '0', '-i', path.join(framesDir, `f%05d.${frames.ext}`),
    '-i', audio,
    '-filter_complex', filter,
    '-map', '[v]', '-map', '[a]',
    '-t', String(finalDuration), '-r', String(fps),
    '-c:v', 'libx264', '-preset', String(args.preset || 'medium'), '-crf', String(crf), '-pix_fmt', 'yuv420p',
    '-c:a', 'aac', '-b:a', audioBitrate, '-ar', '48000', '-ac', '2',
    '-movflags', '+faststart', output
  ]);
  const outputProbe = await probe(output);
  const outputVideo = findStream(outputProbe, 'video');
  if (!outputVideo) throw new Error('master output has no video stream');
  if (Number(outputVideo.width) !== width || Number(outputVideo.height) !== height) {
    throw new Error(`unexpected output geometry ${outputVideo.width}x${outputVideo.height}`);
  }
  const manifest = {
    schema: 'himind.mv-master.v1',
    generated_at: new Date().toISOString(),
    sources: {
      frames_dir: displayPath(framesDir),
      frame_count: frames.names.length,
      frame_format: frames.ext,
      audio: {
        path: displayPath(audio),
        sha256: await sha256(audio),
        duration_seconds: audioDuration,
        codec: audioStream.codec_name,
        sample_rate_hz: Number(audioStream.sample_rate || 0),
        channels: Number(audioStream.channels || 0)
      },
      authorization: args.authorization ? displayPath(absolute(args.authorization)) : null
    },
    encoding: {
      duration_seconds: finalDuration,
      fps,
      width,
      height,
      fade_in_seconds: fadeIn,
      fade_out_seconds: fadeOut,
      loudness_target_lufs: lufs,
      true_peak_target_dbtp: truePeak,
      lra,
      video_codec: 'h264',
      crf,
      audio_codec: 'aac',
      audio_bitrate: audioBitrate,
      audio_sample_rate_hz: 48000,
      audio_channels: 2
    },
    output: {
      path: displayPath(output),
      sha256: await sha256(output),
      size_bytes: (await stat(output)).size,
      duration_seconds: Number(outputProbe.format?.duration || 0)
    }
  };
  const manifestPath = absolute(args.manifest || `${output}.manifest.json`);
  await writeFile(manifestPath, JSON.stringify(manifest, null, 2) + '\n', 'utf8');
  console.log(JSON.stringify({output, manifest: manifestPath, sha256: manifest.output.sha256}, null, 2));
}

async function qa(args) {
  if (!args.video || !args['out-dir']) throw new Error('qa requires --video and --out-dir');
  const video = absolute(args.video);
  const outDir = absolute(args['out-dir']);
  await requireFile(video, 'video');
  await mkdir(outDir, {recursive: true});
  const width = numberOption(args.width, 1080, 'width');
  const height = numberOption(args.height, 1920, 'height');
  const fps = numberOption(args.fps, 30, 'fps');
  const duration = numberOption(args.duration, null, 'duration');
  const lufs = numberOption(args.lufs, -14, 'lufs');
  const truePeak = numberOption(args.tp, -1.5, 'tp');
  const lra = numberOption(args.lra, 11, 'lra');
  const fadeIn = numberOption(args['fade-in'], 0.35, 'fade-in');
  const fadeOut = numberOption(args['fade-out'], 0.85, 'fade-out');
  const probed = await probe(video);
  const videoStream = findStream(probed, 'video');
  const audioStream = findStream(probed, 'audio');
  const measuredDuration = Number(probed.format?.duration || 0);
  const checks = [];
  const check = (id, passed, actual, expected) => checks.push({id, passed: Boolean(passed), actual, expected});
  check('video-stream', Boolean(videoStream), videoStream?.codec_name || null, 'present');
  check('audio-stream', Boolean(audioStream), audioStream?.codec_name || null, 'present');
  check('duration', duration === null ? true : Math.abs(measuredDuration - duration) <= 0.05, measuredDuration, duration);
  check('geometry', Boolean(videoStream) && Number(videoStream.width) === width && Number(videoStream.height) === height, videoStream ? `${videoStream.width}x${videoStream.height}` : null, `${width}x${height}`);
  check('frame-rate', Boolean(videoStream) && Math.abs(frameRate(videoStream) - fps) <= 0.01, videoStream ? frameRate(videoStream) : null, fps);
  check('audio-sample-rate', Boolean(audioStream) && Number(audioStream.sample_rate) === 48000, audioStream?.sample_rate || null, 48000);
  check('audio-channels', Boolean(audioStream) && Number(audioStream.channels) === 2, audioStream?.channels || null, 2);

  const loudnessRun = await run(FFMPEG, ['-hide_banner', '-nostats', '-i', video, '-map', '0:a:0', '-af', `loudnorm=I=${lufs}:TP=${truePeak}:LRA=${lra}:print_format=json`, '-f', 'null', process.platform === 'win32' ? 'NUL' : '/dev/null']);
  const loudness = parseLoudnorm(loudnessRun.stderr);
  await writeFile(path.join(outDir, 'loudness.json'), JSON.stringify(loudness, null, 2) + '\n', 'utf8');
  const measuredLufs = Number(loudness.input_i);
  const measuredPeak = Number(loudness.input_tp);
  check('integrated-loudness', Math.abs(measuredLufs - lufs) <= 0.5, measuredLufs, lufs);
  check('true-peak', measuredPeak <= truePeak + 0.25, measuredPeak, `<= ${truePeak + 0.25}`);

  const scanRun = await run(FFMPEG, ['-hide_banner', '-nostats', '-i', video, '-vf', 'blackdetect=d=0.1:pix_th=0.10,freezedetect=n=-60dB:d=1.2', '-an', '-f', 'null', process.platform === 'win32' ? 'NUL' : '/dev/null']);
  const blackEvents = parseBlackEvents(scanRun.stderr);
  const freezeEvents = parseFreezeEvents(scanRun.stderr);
  const contentBlack = blackEvents.filter((event) => {
    const nearIntro = event.start <= fadeIn + 0.1;
    const nearOutro = event.end >= measuredDuration - fadeOut - 0.1;
    return !nearIntro && !nearOutro;
  });
  check('no-content-black', contentBlack.length === 0, contentBlack, []);
  check('no-freeze-over-1.2s', freezeEvents.length === 0, freezeEvents, []);
  await writeFile(path.join(outDir, 'black-freeze.json'), JSON.stringify({black_events: blackEvents, content_black_events: contentBlack, freeze_events: freezeEvents}, null, 2) + '\n', 'utf8');

  const sheetEvery = numberOption(args['sheet-every'], 3, 'sheet-every');
  const sheetCols = numberOption(args['sheet-cols'], 4, 'sheet-cols');
  const sheetCount = Math.max(1, Math.ceil(measuredDuration / sheetEvery));
  const sheetRows = Math.ceil(sheetCount / sheetCols);
  await run(FFMPEG, ['-y', '-hide_banner', '-loglevel', 'error', '-i', video, '-vf', `fps=1/${sheetEvery},scale=270:480,tile=${sheetCols}x${sheetRows}`, '-frames:v', '1', path.join(outDir, 'contact-sheet.jpg')]);
  await run(FFMPEG, ['-y', '-hide_banner', '-loglevel', 'error', '-i', video, '-filter_complex', '[0:a:0]showwavespic=s=1200x280:colors=#c9a96a[wave]', '-map', '[wave]', '-c:v', 'png', '-frames:v', '1', path.join(outDir, 'audio-waveform.png')]);
  await run(FFMPEG, ['-y', '-hide_banner', '-loglevel', 'error', '-i', video, '-filter_complex', '[0:a:0]showspectrumpic=s=1200x420:legend=1[spectrum]', '-map', '[spectrum]', '-c:v', 'png', '-frames:v', '1', path.join(outDir, 'audio-spectrum.png')]);

  const result = {
    schema: 'himind.mv-qa.v1',
    generated_at: new Date().toISOString(),
    video: {
      path: displayPath(video),
      sha256: await sha256(video),
      size_bytes: (await stat(video)).size,
      duration_seconds: measuredDuration,
      width: videoStream?.width || null,
      height: videoStream?.height || null,
      fps: videoStream ? frameRate(videoStream) : null,
      video_codec: videoStream?.codec_name || null,
      audio_codec: audioStream?.codec_name || null,
      audio_sample_rate_hz: audioStream?.sample_rate || null,
      audio_channels: audioStream?.channels || null
    },
    loudness: {
      integrated_lufs: measuredLufs,
      true_peak_dbtp: measuredPeak,
      lra: Number(loudness.input_lra)
    },
    black: blackEvents,
    freeze: freezeEvents,
    checks,
    passed: checks.every((item) => item.passed),
    evidence: {
      contact_sheet: displayPath(path.join(outDir, 'contact-sheet.jpg')),
      waveform: displayPath(path.join(outDir, 'audio-waveform.png')),
      spectrum: displayPath(path.join(outDir, 'audio-spectrum.png')),
      loudness: displayPath(path.join(outDir, 'loudness.json')),
      black_freeze: displayPath(path.join(outDir, 'black-freeze.json'))
    }
  };
  await writeFile(path.join(outDir, 'qa.json'), JSON.stringify(result, null, 2) + '\n', 'utf8');
  console.log(JSON.stringify(result, null, 2));
  if (!result.passed) process.exitCode = 1;
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const command = args._[0] || 'help';
  if (command === 'authorize') await recordAuthorization(args);
  else if (command === 'master') await master(args);
  else if (command === 'qa') await qa(args);
  else {
    console.log(`Usage:
  node scripts/mv-master.mjs authorize --audio=<file> --out=<json> --statement=<text> [--source-manifest=<json>]
  node scripts/mv-master.mjs master --frames-dir=<dir> --audio=<file> --out=<mp4> --duration=<seconds> [--authorization=<json>] [--force=true]
  node scripts/mv-master.mjs qa --video=<mp4> --out-dir=<dir> [--duration=<seconds>]`);
  }
}

main().catch((error) => {
  console.error(error.stack || error.message || String(error));
  process.exitCode = 1;
});
