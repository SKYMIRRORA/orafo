import { spawnSync } from 'node:child_process';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { sandboxTestConfig } from './sandbox-test-env.mjs';

export function prepareSandboxFixtures() {
  const directory = path.join(sandboxTestConfig.directory, 'fixtures');
  mkdirSync(directory, { recursive: true });
  const definitions = [
    ...['red', 'green', 'blue', 'yellow', 'magenta', 'cyan'].map((color, i) => ({
      name: `shot-${i + 1}.mp4`, mime: 'video/mp4', kind: 'video',
      args: ['-f', 'lavfi', '-i', `color=c=${color}:s=128x96:r=10:d=1`, '-an', '-c:v', 'libx264', '-pix_fmt', 'yuv420p'],
    })),
    ...[220, 440, 660].map((frequency, i) => ({
      name: `line-${i + 1}.wav`, mime: 'audio/wav', kind: 'audio',
      args: ['-f', 'lavfi', '-i', `sine=frequency=${frequency}:sample_rate=24000:duration=0.7`, '-c:a', 'pcm_s16le'],
    })),
  ];
  const files = definitions.map(({ args, ...definition }) => {
    const destination = path.join(directory, definition.name);
    const result = spawnSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', ...args, destination], { encoding: 'utf8', windowsHide: true });
    if (result.status !== 0) throw new Error(`Trusted fixture generation failed: ${definition.name}`);
    const bytes = readFileSync(destination);
    return { ...definition, path: destination, size: bytes.length, sha256: createHash('sha256').update(bytes).digest('hex') };
  });
  writeFileSync(path.join(directory, 'manifest.json'), JSON.stringify({ synthetic: true, paidProviders: false, files }, null, 2));
  return files;
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const files = prepareSandboxFixtures();
  console.log(JSON.stringify({ video: files.filter(f => f.kind === 'video').length, audio: files.filter(f => f.kind === 'audio').length, totalBytes: files.reduce((n, f) => n + f.size, 0) }));
}
