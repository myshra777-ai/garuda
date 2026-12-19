// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0
'use strict';

const cp = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { pathToFileURL } = require('node:url');

function mode(binary, args, interactive) {
  if (binary !== 'garuda' || args[0] !== 'demo') return null;
  const flags = args.slice(1);
  const known = ['--web', '--no-open', '--offline'];
  if (flags.some(f => !known.includes(f))) {
    if (flags.some(f => known.includes(f))) throw Error('Use demo [--web] [--offline] [--no-open] separately from terminal flags.');
    return null;
  }
  if (!interactive && !flags.length) return null;
  return { offline: flags.includes('--offline'), open: !flags.includes('--no-open') && interactive };
}

// The native demo creates its own directory. Always give it a fresh child path.
function measure(exe, scratch) {
  const r = cp.spawnSync(exe, ['demo', '--json', '--dir', path.join(scratch, 'sample')], {
    cwd: scratch, encoding: 'utf8', timeout: 60000, windowsHide: true
  });
  if (r.error || r.status !== 0) throw Error('Sample analysis failed. Use demo --terminal for diagnostics.');
  const report = JSON.parse(r.stdout);
  const fields = ['ast_entities', 'ast_edges', 'analysis_ms'];
  if (report.analysis_ran !== true || !fields.every(k => Number.isSafeInteger(report[k]) && report[k] >= 0))
    throw Error('Engine returned no usable measurements.');
  return Object.fromEntries(fields.map(k => [k, report[k]]));
}

function launch(url) {
  const [cmd, ...args] = process.platform === 'darwin' ? ['open', url]
    : process.platform === 'win32' ? ['rundll32.exe', 'url.dll,FileProtocolHandler', url]
    : ['xdg-open', url];
  const child = cp.spawn(cmd, args, { stdio: 'ignore', detached: true, windowsHide: true });
  const fallback = () => console.error('Open the file link above in a browser.');
  child.once('error', fallback);
  child.once('exit', code => { if (code) fallback(); });
  child.unref();
}

function dashboard(options, exe) {
  const template = fs.readFileSync(path.join(__dirname, 'demo.html'), 'utf8');
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'garuda-tour-'));
  let metrics = null;
  if (exe) {
    try { metrics = measure(exe, dir); }
    catch (err) { console.error('garuda: ' + (err instanceof SyntaxError ? 'Invalid demo JSON.' : err.message)); }
  }
  // Only validated numbers cross from the CLI report into the static page.
  const file = path.join(dir, 'index.html');
  fs.writeFileSync(file, template.replace('/* local measurements */ null', () => JSON.stringify(metrics)), {
    mode: 0o600, flag: 'wx'
  });
  const url = pathToFileURL(file).href;
  console.log(metrics ? 'Garuda · Engine measurements + guided exercise' : 'Garuda · guided sample only (no Engine measurements)');
  console.log(url);
  console.log('Temporary local HTML. No server to stop. Delete the tour directory when finished.');
  if (options.open) launch(url);
}

module.exports = { mode, dashboard };
