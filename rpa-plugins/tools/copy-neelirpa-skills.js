#!/usr/bin/env node
// Copies the NeeliRPA skills of .claude/skills into the plugin rpa-export-neelirpa. The originals
// are the source: change them, then run this. A file in a copied skill folder is never edited.
// Usage: node copy-neelirpa-skills.js          write the copies
//        node copy-neelirpa-skills.js --check  report differences, write nothing
// Exit code 0 = done or no differences, 1 = differences, 2 = the copy cannot be made.

'use strict';

const fs = require('fs');
const path = require('path');

const REPO = path.resolve(__dirname, '..', '..');
const SOURCE = path.join(REPO, '.claude', 'skills');
const TARGET = path.join(REPO, 'rpa-plugins', 'rpa-export-neelirpa', 'skills');

const SKILLS = [
  'tracto-desktop-rpa',
  'tracto-browser-rpa',
  'tracto-terminal-rpa',
  'tracto-sap-rpa',
  'tracto-solution-design',
];

// Files that may hold secrets or are built output; the copy stops at them.
const REFUSED = /^(\.env(?!\.example$).*|.*\.local\..*|.*\.(exe|log|pem|key|pfx)|node_modules)$/i;

const NEEDS = [
  '## Without the NeeliRPA repository',
  '',
  'This skill writes and validates scripts without it. Running them needs a NeeliRPA installation:',
  'the Orchestrator, a worker (runtime) of each kind the script uses, and `sheet-service` or',
  '`integration-service` when the script calls them. None of these is part of the plugin. They come',
  'from the NeeliRPA repository: ask Neelitech for it, or for the addresses of a running',
  'installation.',
  '',
  'A path that starts with `tracto/`, and a source file such as `StepTranslator.cs`, names a file of',
  'that repository. With it, read the file there; without it, rely on this skill.',
  '',
].join('\n');

const SAP_NEEDS = [
  '',
  'The unlock service that keyboard driving needs on a locked robot PC is also part of the NeeliRPA',
  'repository.',
  '',
].join('\n');

// Changes to single files. `find` has to be in the original, so that a changed original is noticed.
const EDITS = {
  'tracto-desktop-rpa/scripts/validate.js': [
    // The check against the runtime's source looks outside the plugin.
    {
      find: /function checkHostDrift\(report\) \{\n[\s\S]*?\n\}\n/,
      replace: 'function checkHostDrift() {}\n',
    },
  ],
  'tracto-solution-design/SKILL.md': [
    {
      find: 'Lists the Go services of the repository and their calls.',
      replace: 'Lists the Go services of the NeeliRPA repository and their calls.',
    },
    {
      find: '## With and without this repository\n',
      replace: '## With and without the NeeliRPA repository\n\n'
        + 'The Orchestrator, the runtimes, `sheet-service` and `integration-service` are not part of the\n'
        + 'plugin. They come from the NeeliRPA repository: ask Neelitech for it, or for the addresses of\n'
        + 'a running installation. A path that starts with `tracto/` names a file of that repository.\n',
    },
    { find: '| Needs this repository (service source) |', replace: '| Needs the NeeliRPA repository (service source) |' },
    { find: 'applies with or without the repository.', replace: 'applies with or without it.' },
  ],
  'tracto-solution-design/references/services.md': [
    {
      find: 'Needs this repository. The list',
      replace: 'Needs the NeeliRPA repository; without it, see "With and without the NeeliRPA repository" in\n'
        + '`SKILL.md`. The list',
    },
  ],
  'tracto-solution-design/references/building-a-service.md': [
    {
      find: 'Otherwise make a service: `tracto/<name>-service/`,',
      replace: 'Otherwise make a service: `tracto/<name>-service/` in the NeeliRPA repository, without it a\n'
        + '   folder the developer names,',
    },
  ],
};

function walk(dir, prefix = '') {
  const files = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const rel = prefix + entry.name;
    if (REFUSED.test(entry.name)) throw new Error(`${path.join(dir, entry.name)}: not a file to put into a plugin`);
    if (entry.isDirectory()) files.push(...walk(path.join(dir, entry.name), `${rel}/`));
    else if (entry.isFile()) files.push(rel);
    else throw new Error(`${path.join(dir, entry.name)}: links are not copied`);
  }
  return files.sort();
}

const read = (file) => fs.readFileSync(file, 'utf8').replace(/\r\n/g, '\n');

function adjust(name, text) {
  for (const { find, replace } of EDITS[name] || []) {
    const found = typeof find === 'string' ? text.includes(find) : find.test(text);
    if (!found) throw new Error(`${name}: the text to change is not there any more: ${find}`);
    text = text.replace(find, () => replace);
  }

  // Commands name the folder of the installed plugin. Claude Code fills in the variable in SKILL.md.
  if (name.endsWith('/SKILL.md')) {
    text = text.replace(/node \.claude\/skills\/([\w./-]+\.js)/g, 'node "${CLAUDE_PLUGIN_ROOT}/skills/$1"');
  }
  text = text.replace(/^cd tracto\\/gm, 'cd <NeeliRPA folder>\\tracto\\');

  const skill = name.split('/')[0];
  if (name === `${skill}/SKILL.md` && skill !== 'tracto-solution-design') {
    text = `${text.replace(/\n*$/, '\n')}\n${NEEDS}${skill === 'tracto-sap-rpa' ? SAP_NEEDS : ''}`;
  }

  if (text.includes('.claude/') || text.includes('.claude\\')) {
    throw new Error(`${name}: still names .claude, which an installed plugin does not have`);
  }
  return text;
}

// The wanted content of the copies: 'skill/path' -> text.
function build(source = SOURCE) {
  const wanted = new Map();
  for (const skill of SKILLS) {
    for (const rel of walk(path.join(source, skill))) {
      const name = `${skill}/${rel}`;
      wanted.set(name, adjust(name, read(path.join(source, skill, rel))));
    }
  }
  for (const name of Object.keys(EDITS)) {
    if (!wanted.has(name)) throw new Error(`${name}: the file to change is not there any more`);
  }
  return wanted;
}

function differences(source = SOURCE, target = TARGET) {
  const wanted = build(source);
  const found = [];
  for (const [name, text] of wanted) {
    const file = path.join(target, name);
    if (!fs.existsSync(file)) found.push(`missing: ${name}`);
    else if (read(file) !== text) found.push(`differs: ${name}`);
  }
  for (const skill of SKILLS) {
    const dir = path.join(target, skill);
    if (!fs.existsSync(dir)) continue;
    for (const rel of walk(dir)) if (!wanted.has(`${skill}/${rel}`)) found.push(`extra: ${skill}/${rel}`);
  }
  return found;
}

// Replaces the five copied folders; other skills of the plugin are left alone.
function copy(source = SOURCE, target = TARGET) {
  const wanted = build(source);
  for (const skill of SKILLS) fs.rmSync(path.join(target, skill), { recursive: true, force: true });
  for (const [name, text] of wanted) {
    const file = path.join(target, name);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, text);
  }
  return wanted.size;
}

function main(args) {
  if (args.length > 1 || (args.length === 1 && args[0] !== '--check')) {
    console.error('Usage: node copy-neelirpa-skills.js [--check]');
    return 2;
  }
  try {
    if (args[0] !== '--check') {
      console.log(`${copy()} files written to ${TARGET}`);
      return 0;
    }
    const found = differences();
    for (const line of found) console.log(line);
    console.log(found.length ? 'The copies differ from .claude/skills. Run this script without --check.' : 'No differences.');
    return found.length ? 1 : 0;
  } catch (error) {
    console.error(error.message);
    return 2;
  }
}

module.exports = { SKILLS, SOURCE, TARGET, build, copy, differences };

if (require.main === module) process.exitCode = main(process.argv.slice(2));
