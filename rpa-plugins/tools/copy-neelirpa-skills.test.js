'use strict';

const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');
const { SKILLS, SOURCE, TARGET, copy, differences } = require('./copy-neelirpa-skills.js');

function temp(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'neelirpa-skills-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function filesUnder(dir) {
  return fs.readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((e) => e.isFile())
    .map((e) => path.join(e.parentPath || e.path, e.name));
}

test('the copies in the plugin match the originals', () => {
  assert.deepStrictEqual(differences(), []);
});

test('a fresh copy has no differences and keeps other skills', (t) => {
  const target = temp(t);
  fs.mkdirSync(path.join(target, 'v-to-neelirpa'));
  fs.writeFileSync(path.join(target, 'v-to-neelirpa', 'SKILL.md'), 'own');
  copy(SOURCE, target);
  assert.deepStrictEqual(differences(SOURCE, target), []);
  assert.strictEqual(fs.readFileSync(path.join(target, 'v-to-neelirpa', 'SKILL.md'), 'utf8'), 'own');
});

test('changed, missing and extra files are reported', (t) => {
  const target = temp(t);
  copy(SOURCE, target);
  fs.appendFileSync(path.join(target, 'tracto-sap-rpa', 'SKILL.md'), 'x');
  fs.rmSync(path.join(target, 'tracto-terminal-rpa', 'scripts', 'validate.js'));
  fs.writeFileSync(path.join(target, 'tracto-browser-rpa', 'note.md'), 'x');
  assert.deepStrictEqual(differences(SOURCE, target).sort(), [
    'differs: tracto-sap-rpa/SKILL.md',
    'extra: tracto-browser-rpa/note.md',
    'missing: tracto-terminal-rpa/scripts/validate.js',
  ]);
});

test('an original that lost a text to change stops the copy', (t) => {
  const source = temp(t);
  for (const skill of SKILLS) fs.cpSync(path.join(SOURCE, skill), path.join(source, skill), { recursive: true });
  fs.writeFileSync(path.join(source, 'tracto-solution-design', 'references', 'services.md'), 'changed\n');
  assert.throws(() => differences(source, TARGET), /not there any more/);
});

test('a .env file in an original stops the copy', (t) => {
  const source = temp(t);
  for (const skill of SKILLS) fs.cpSync(path.join(SOURCE, skill), path.join(source, skill), { recursive: true });
  fs.writeFileSync(path.join(source, 'tracto-sap-rpa', '.env'), 'A=1\n');
  assert.throws(() => copy(source, temp(t)), /not a file to put into a plugin/);
});

test('nothing in the plugin names a skill folder of the repository', () => {
  for (const file of filesUnder(TARGET)) {
    assert.doesNotMatch(fs.readFileSync(file, 'utf8'), /\.claude[\\/]/, file);
  }
});

test('the validators run from a copy that has no repository around it', (t) => {
  const target = temp(t);
  copy(SOURCE, target);
  for (const [skill, template] of [
    ['tracto-desktop-rpa', 'create-text-file.json'],
    ['tracto-browser-rpa', 'search-and-read.json'],
    ['tracto-terminal-rpa', 'robocopy-move.json'],
  ]) {
    const result = spawnSync(process.execPath, [
      path.join(target, skill, 'scripts', 'validate.js'),
      path.join(target, skill, 'references', 'templates', template),
    ], { encoding: 'utf8' });
    assert.strictEqual(result.status, 0, `${skill}: ${result.stdout}${result.stderr}`);
  }
});
