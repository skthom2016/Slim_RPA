#!/usr/bin/env node
// Validates Tracto scripts that have terminal steps, flat or segmented, offline.
// The checks live in the desktop skill's validator, which checks desktop and terminal steps in
// full and browser steps structurally; this runs it so the terminal skill has its own command.
// Usage: node validate.js <script.json> [more.json ...]
// Exit code 0 = no errors (warnings allowed), 1 = errors, 2 = bad usage.

const path = require('path');
const { spawnSync } = require('child_process');

const shared = path.join(__dirname, '..', '..', 'tracto-desktop-rpa', 'scripts', 'validate.js');
const r = spawnSync(process.execPath, [shared, ...process.argv.slice(2)], { stdio: 'inherit' });
if (r.error) {
  console.error(`Could not run ${shared}: ${r.error.message}`);
  process.exit(2);
}
process.exit(r.status ?? 2);
