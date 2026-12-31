#!/usr/bin/env node
// Turns the working folder of a bot into the folder src/ that "pac solution pack" reads.
// Needs only Node 18+.
//
// Usage: node build-solution.js <bot>-solution [--version 1.0.0.2]
// Exit code 0 = written, 1 = something in the folder is wrong, 2 = bad usage.
//
// Read: solution.json and the files it names (flows/<key>.cloud.json, flows/<key>.robin,
// flows/<key>.elements.json). Written: src/, made new each time, and solution.json when an id was
// missing or --version was given. Nothing is written when an error is found.
//
// In the flow files:
//   {{flow:<key>}}          becomes the id of that flow
//   {{env:<key>}}           becomes the schema name of that environment variable
//   @parameters('<key>')    cloud flow: value of that environment variable (not for the type secret)
//   "connectionName"        cloud flow: a key of "connectionReferences" in solution.json
//
// The same input gives the same files, except for the save id of each desktop flow, which is new in
// every build and equal in all files of that flow.

const fs = require('fs');
const path = require('path');
const crypto = require('crypto');

const MARKER = '.made-by-build-solution';
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const CONNECTION_ACTION = /^OpenApiConnection/i;
const TOKEN = /\{\{(flow|env):([^{}]*)\}\}/g;
const VALUE_TYPES = ['text', 'number', 'boolean'];
const VARIABLE_TYPES = [...VALUE_TYPES, 'json', 'secret'];
const KEY_VAULT = /^\/subscriptions\/[^/\s]+\/resourceGroups\/[^/\s]+\/providers\/Microsoft\.KeyVault\/vaults\/[^/\s]+\/secrets\/[^/\s]+$/i;

// https://learn.microsoft.com/en-us/power-automate/desktop-flows/reserved-keywords
const RESERVED = new Set('action and as block call case default disable else end error exit false for foreach from function global goto if import in input label loop main mod next no not on or output repeat set step switch then throw times to true wait while xor yes'.split(' '));

const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const list = (v) => (Array.isArray(v) ? v : []);
const lower = (v) => String(v).toLowerCase();
const isEmpty = (v) => v === undefined || v === null || v === '';

function readText(file) {
  return fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, '');
}

function readJson(file) {
  try { return JSON.parse(readText(file)); }
  catch (e) { throw new Error(`${file} cannot be read as JSON: ${e.message}`); }
}

// ---------------------------------------------------------------------------------------------
// solution.json

const FIELDS = {
  solution: ['uniqueName', 'displayName', 'description', 'version', 'publisher', 'flows', 'connectionReferences', 'environmentVariables'],
  publisher: ['uniqueName', 'displayName', 'prefix', 'optionValuePrefix'],
  cloud: ['key', 'type', 'name', 'id', 'file', 'description'],
  desktop: ['key', 'type', 'name', 'id', 'file', 'description', 'elements', 'inputs', 'outputs', 'sensitiveVariables'],
  input: ['name', 'type', 'description', 'default', 'optional', 'sensitive'],
  output: ['name', 'type', 'description', 'sensitive'],
  reference: ['key', 'connector', 'displayName', 'description'],
  variable: ['key', 'type', 'displayName', 'description', 'default'],
};

// Why a default does not fit its type, or undefined.
function wrongDefault(type, value) {
  if (isEmpty(value)) return undefined;
  if (type === 'number') return typeof value !== 'object' && typeof value !== 'boolean' && String(value).trim() !== '' && Number.isFinite(Number(value)) ? undefined : 'is not a number';
  if (type === 'boolean') return /^(true|false)$/i.test(String(value)) ? undefined : 'is not true or false';
  if (type === 'text') return typeof value === 'string' ? undefined : 'is not a text';
  if (type === 'json' && typeof value === 'string') {
    try { return typeof JSON.parse(value) === 'object' ? undefined : 'is not a JSON object or list'; } catch { return 'is not valid JSON'; }
  }
  if (type === 'json') return typeof value === 'object' ? undefined : 'is not a JSON object or list';
  if (type === 'secret') return typeof value === 'string' && KEY_VAULT.test(value) ? undefined
    : 'is not a reference to Azure Key Vault. A secret is never written here: leave the default out, or give /subscriptions/<id>/resourceGroups/<group>/providers/Microsoft.KeyVault/vaults/<vault>/secrets/<name>';
  return undefined;
}

// The mistakes in solution.json, as texts that name the place. Values are not repeated for secrets.
function validateSolution(solution, folder) {
  const errors = [];
  const add = (place, text) => errors.push(`solution.json, ${place}: ${text}`);
  if (!isObject(solution)) return ['solution.json: it has to be an object'];

  const unknown = (object, fields, at) => Object.keys(object).filter((k) => !fields.includes(k)).forEach((k) => add(`${at}${k}`, `unknown field; possible are ${fields.join(', ')}`));
  const text = (object, field, at, { required = true, oneLine = true, max } = {}) => {
    const value = object[field];
    if (value === undefined && !required) return;
    if (typeof value !== 'string' || (required && !value.trim())) add(`${at}${field}`, required ? 'a text is needed' : 'has to be a text');
    else if (oneLine && /[\r\n\t]/.test(value)) add(`${at}${field}`, 'has to be one line');
    else if (max && value.length > max) add(`${at}${field}`, `is longer than ${max} characters`);
  };
  const match = (value, pattern, place, message) => { if (typeof value !== 'string' || !pattern.test(value)) add(place, message); };
  const unique = (seen, value, place, what) => {
    if (typeof value !== 'string') return;
    if (seen.has(lower(value))) add(place, `${what} "${value}" is used twice`);
    seen.add(lower(value));
  };
  const entries = (name) => {
    if (solution[name] !== undefined && !Array.isArray(solution[name])) add(name, 'has to be a list');
    return list(solution[name]).filter((e, i) => isObject(e) || add(`${name}[${i}]`, 'has to be an object'));
  };
  const characters = (value, at) => {
    if (typeof value === 'string') { if (/[\u0000-\u0008\u000B\u000C\u000E-\u001F\uFFFE\uFFFF]/.test(value) || !value.isWellFormed()) add(at, 'has a character that a solution file cannot hold'); }
    else if (value && typeof value === 'object') for (const [k, v] of Object.entries(value)) characters(v, Array.isArray(value) ? `${at}[${k}]` : at ? `${at}.${k}` : k);
  };
  const file = (value, place) => {
    if (typeof value !== 'string' || !value) return add(place, 'a file name is needed');
    const full = path.resolve(folder, value);
    if (path.isAbsolute(value) || path.relative(folder, full).startsWith('..')) return add(place, `"${value}" is outside the solution folder`);
    if (lower(path.relative(folder, full)).split(path.sep)[0] === 'src') return add(place, `"${value}" is inside src/, which is generated`);
    if (!fs.existsSync(full) || !fs.statSync(full).isFile()) add(place, `the file "${value}" does not exist`);
  };
  const NAME = /^[A-Za-z][A-Za-z0-9_]*$/;

  unknown(solution, FIELDS.solution, '');
  characters(solution, '');
  match(solution.uniqueName, NAME, 'uniqueName', 'needs letters, digits and _ only, and starts with a letter');
  text(solution, 'uniqueName', '', { max: 65 });
  text(solution, 'displayName', '', { max: 256 });
  text(solution, 'description', '', { required: false, oneLine: false });
  match(solution.version, /^\d{1,9}(\.\d{1,9}){3}$/, 'version', 'needs four numbers, such as 1.0.0.1');

  const publisher = solution.publisher;
  if (!isObject(publisher)) add('publisher', 'is needed, with uniqueName, displayName, prefix and optionValuePrefix');
  else {
    unknown(publisher, FIELDS.publisher, 'publisher.');
    match(publisher.uniqueName, NAME, 'publisher.uniqueName', 'needs letters, digits and _ only, and starts with a letter');
    text(publisher, 'displayName', 'publisher.');
    match(publisher.prefix, /^(?!mscrm)[a-z][a-z0-9]{1,7}$/, 'publisher.prefix', 'needs 2 to 8 small letters or digits, starts with a letter and not with mscrm');
    if (!Number.isInteger(publisher.optionValuePrefix) || publisher.optionValuePrefix < 10000 || publisher.optionValuePrefix > 99999) add('publisher.optionValuePrefix', 'needs a whole number from 10000 to 99999');
  }

  const flows = entries('flows');
  if (!flows.length) add('flows', 'at least one flow is needed');
  const seen = { key: new Set(), name: new Set(), id: new Set(), file: new Set() };
  list(solution.flows).forEach((flow, i) => {
    if (!isObject(flow)) return;
    const at = `flows[${i}].`;
    if (flow.type !== 'cloud' && flow.type !== 'desktop') { add(`${at}type`, 'has to be "cloud" or "desktop"'); return; }
    unknown(flow, FIELDS[flow.type], at);
    match(flow.key, /^[A-Za-z][A-Za-z0-9_-]*$/, `${at}key`, 'needs letters, digits, _ and - only, and starts with a letter');
    text(flow, 'name', at, { max: 100 });
    text(flow, 'description', at, { required: false, oneLine: false });
    if (flow.id !== undefined) match(flow.id, GUID, `${at}id`, 'is not an id. Leave it out and it is created');
    for (const field of ['key', 'name', 'id', 'file']) unique(seen[field], flow[field], `${at}${field}`, `the ${field}`);
    file(flow.file, `${at}file`);
    if (flow.type === 'cloud') return;

    if (flow.elements !== undefined) file(flow.elements, `${at}elements`);
    const names = new Set();
    for (const kind of ['inputs', 'outputs']) {
      if (flow[kind] !== undefined && !Array.isArray(flow[kind])) add(`${at}${kind}`, 'has to be a list');
      list(flow[kind]).forEach((value, n) => {
        const place = `${at}${kind}[${n}]`;
        if (!isObject(value)) return add(place, 'has to be an object');
        unknown(value, kind === 'inputs' ? FIELDS.input : FIELDS.output, `${place}.`);
        match(value.name, NAME, `${place}.name`, 'needs letters, digits and _ only, and starts with a letter');
        unique(names, value.name, `${place}.name`, 'the name');
        if (RESERVED.has(lower(value.name))) add(`${place}.name`, `"${value.name}" is a word of the script language and cannot be a name`);
        text(value, 'description', `${place}.`, { required: false, oneLine: false });
        for (const flag of ['sensitive', 'optional']) if (value[flag] !== undefined && typeof value[flag] !== 'boolean') add(`${place}.${flag}`, 'has to be true or false');
        if (!VALUE_TYPES.includes(value.type)) add(`${place}.type`, `has to be one of ${VALUE_TYPES.join(', ')}`);
        else if (kind === 'inputs') {
          const why = wrongDefault(value.type, value.default);
          if (value.sensitive && !isEmpty(value.default)) add(`${place}.default`, 'a sensitive input has no default, because it can be read in the flow');
          else if (why) add(`${place}.default`, why);
        }
      });
    }
    if (flow.sensitiveVariables !== undefined && !Array.isArray(flow.sensitiveVariables)) add(`${at}sensitiveVariables`, 'has to be a list');
    list(flow.sensitiveVariables).forEach((name, n) => match(name, NAME, `${at}sensitiveVariables[${n}]`, 'is not the name of a variable'));
  });

  const references = new Set();
  entries('connectionReferences');
  list(solution.connectionReferences).forEach((reference, i) => {
    if (!isObject(reference)) return;
    const at = `connectionReferences[${i}].`;
    unknown(reference, FIELDS.reference, at);
    match(reference.key, /^[A-Za-z][A-Za-z0-9_]*$/, `${at}key`, 'needs letters, digits and _ only, and starts with a letter');
    unique(references, reference.key, `${at}key`, 'the key');
    match(reference.connector, /^shared_[a-z0-9_-]+$/i, `${at}connector`, 'needs the technical name of a connector, such as shared_sharepointonline');
    text(reference, 'displayName', at, { required: false, max: 100 });
    text(reference, 'description', at, { required: false, oneLine: false });
  });

  const variables = new Set();
  entries('environmentVariables');
  list(solution.environmentVariables).forEach((variable, i) => {
    if (!isObject(variable)) return;
    const at = `environmentVariables[${i}].`;
    unknown(variable, FIELDS.variable, at);
    match(variable.key, /^[A-Za-z][A-Za-z0-9_]*$/, `${at}key`, 'needs letters, digits and _ only, and starts with a letter');
    unique(variables, variable.key, `${at}key`, 'the key');
    text(variable, 'displayName', at, { required: false, max: 100 });
    text(variable, 'description', at, { required: false, oneLine: false });
    if (!VARIABLE_TYPES.includes(variable.type)) add(`${at}type`, `has to be one of ${VARIABLE_TYPES.join(', ')}`);
    else {
      const why = wrongDefault(variable.type, variable.default);
      if (why) add(`${at}default`, why);
    }
  });
  if (!errors.length) for (const [name, part] of [['connectionReferences', 'key'], ['environmentVariables', 'key']]) {
    list(solution[name]).forEach((e, i) => { if (schemaName(solution, e[part]).length > 100) add(`${name}[${i}].${part}`, 'is too long together with the prefix and the name of the solution (100 characters)'); });
  }
  return errors;
}

// The name of a connection reference or an environment variable in the environment. The name of the
// solution is part of it, so that two solutions of one publisher never share (and overwrite) one.
function schemaName(solution, key) {
  return `${solution.publisher.prefix}_${solution.uniqueName}_${key}`;
}

const parameterName = (solution, variable) => `${variable.displayName || variable.key} (${schemaName(solution, variable.key)})`;

// ---------------------------------------------------------------------------------------------
// Expressions of cloud flows

// The expressions in a text of a cloud flow: [{ start, end, text }], without the @ or @{ }.
// "open" is true when an @{ is never closed.
function expressionsIn(value) {
  if (value.startsWith('@') && !value.startsWith('@@') && !value.startsWith('@{')) return [{ start: 1, end: value.length, text: value.slice(1) }];
  const found = [];
  for (let i = 0; i < value.length; i++) {
    if (value.startsWith('@@', i)) { i++; continue; }
    if (!value.startsWith('@{', i)) continue;
    let depth = 1;
    let quoted = false;
    let end = i + 2;
    for (; end < value.length; end++) {
      const c = value[end];
      if (c === "'") quoted = !quoted;
      else if (!quoted && c === '{') depth++;
      else if (!quoted && c === '}' && --depth === 0) break;
    }
    found.push({ start: i + 2, end, text: value.slice(i + 2, end), open: end >= value.length });
    i = end;
  }
  return found;
}

// The parts of an expression: { type: 'text' | 'name' | 'number' | 'sign', value, start, end }.
// A text that is not closed has "open".
function tokensOf(expression) {
  const tokens = [];
  const pattern = /'((?:[^']|'')*)('?)|[A-Za-z_$][\w$]*|\d+(?:\.\d+)?(?:[eE][+-]?\d+)?|[^\s]/g;
  let m;
  while ((m = pattern.exec(expression))) {
    const base = { start: m.index, end: m.index + m[0].length };
    if (m[0][0] === "'") tokens.push({ ...base, type: 'text', value: m[1].replace(/''/g, "'"), ...(m[2] ? {} : { open: true }) });
    else tokens.push({ ...base, type: /^[A-Za-z_$]/.test(m[0]) ? 'name' : /^\d/.test(m[0]) ? 'number' : 'sign', value: m[0] });
  }
  return tokens;
}

// The calls in an expression: [{ name, written, value, start, end }]; "name" is in small letters. The last three are those of the first argument
// when it is a text.
function callsOf(expression) {
  const t = tokensOf(expression);
  const calls = [];
  for (let i = 0; i + 1 < t.length; i++) {
    if (t[i].type !== 'name' || t[i + 1].value !== '(' || t[i + 1].type !== 'sign' || (i && t[i - 1].value === '.' && t[i - 1].type === 'sign')) continue;
    const argument = t[i + 2];
    calls.push(argument?.type === 'text' && [')', ','].includes(t[i + 3]?.value)
      ? { name: lower(t[i].value), written: t[i].value, value: argument.value, start: argument.start, end: argument.end }
      : { name: lower(t[i].value), written: t[i].value });
  }
  return calls;
}

function replaceTokens(value, solution, place) {
  return value.replace(TOKEN, (whole, kind, key) => {
    const wanted = lower(key);
    if (kind === 'flow') {
      const flow = solution.flows.find((f) => lower(f.key) === wanted);
      if (!flow) throw new Error(`${place}: ${whole} names no flow of solution.json`);
      return lower(flow.id);
    }
    const variable = list(solution.environmentVariables).find((v) => lower(v.key) === wanted);
    if (!variable) throw new Error(`${place}: ${whole} names no environment variable of solution.json`);
    return schemaName(solution, variable.key);
  });
}

// ---------------------------------------------------------------------------------------------
// XML

function xml(value) {
  return String(value).replace(/[&<>"\r\n\t]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c] || `&#x${c.charCodeAt(0).toString(16).toUpperCase()};`));
}
// Inside an element a line break stays as it is.
const xmlText = (value) => String(value).replace(/\r\n?/g, '\n').replace(/[&<>]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;' }[c]));
// JSON inside an element: characters that XML does not allow are written as \uXXXX.
const jsonText = (value) => JSON.stringify(value).replace(/[\uFFFE\uFFFF]/g, (c) => `\\u${c.charCodeAt(0).toString(16)}`);
const HEAD = '<?xml version="1.0" encoding="utf-8"?>\n';

function solutionXml(solution) {
  const empty = (names) => names.map((n) => `          <${n} xsi:nil="true"></${n}>\n`).join('');
  const address = (n) => `        <Address>
          <AddressNumber>${n}</AddressNumber>
          <AddressTypeCode>1</AddressTypeCode>
${empty(['City', 'County', 'Country', 'Fax', 'FreightTermsCode', 'ImportSequenceNumber', 'Latitude', 'Line1', 'Line2', 'Line3', 'Longitude', 'Name', 'PostalCode', 'PostOfficeBox', 'PrimaryContactName'])}          <ShippingMethodCode>1</ShippingMethodCode>
${empty(['StateOrProvince', 'Telephone1', 'Telephone2', 'Telephone3', 'TimeZoneRuleVersionNumber', 'UPSZone', 'UTCOffset', 'UTCConversionTimeZoneCode'])}        </Address>
`;
  const p = solution.publisher;
  const description = solution.description
    ? `<Descriptions>\n      <Description description="${xml(solution.description)}" languagecode="1033" />\n    </Descriptions>` : '<Descriptions />';
  return `${HEAD}<ImportExportXml version="9.1.0.643" SolutionPackageVersion="9.1" languagecode="1033" generatedBy="CrmLive" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <SolutionManifest>
    <UniqueName>${solution.uniqueName}</UniqueName>
    <LocalizedNames>
      <LocalizedName description="${xml(solution.displayName)}" languagecode="1033" />
    </LocalizedNames>
    ${description}
    <Version>${solution.version}</Version>
    <Managed>2</Managed>
    <Publisher>
      <UniqueName>${p.uniqueName}</UniqueName>
      <LocalizedNames>
        <LocalizedName description="${xml(p.displayName)}" languagecode="1033" />
      </LocalizedNames>
      <Descriptions />
      <EMailAddress xsi:nil="true"></EMailAddress>
      <SupportingWebsiteUrl xsi:nil="true"></SupportingWebsiteUrl>
      <CustomizationPrefix>${p.prefix}</CustomizationPrefix>
      <CustomizationOptionValuePrefix>${p.optionValuePrefix}</CustomizationOptionValuePrefix>
      <Addresses>
${address(1)}${address(2)}      </Addresses>
    </Publisher>
    <RootComponents>
${solution.flows.map((f) => lower(f.id)).sort().map((id) => `      <RootComponent type="29" id="{${id}}" behavior="0" />\n`).join('')}    </RootComponents>
    <MissingDependencies />
  </SolutionManifest>
</ImportExportXml>
`;
}

function customizationsXml(solution) {
  const references = list(solution.connectionReferences);
  const block = references.length ? `  <connectionreferences>
${references.map((r) => `    <connectionreference connectionreferencelogicalname="${schemaName(solution, r.key)}">
      <connectionreferencedisplayname>${xmlText(r.displayName || r.key)}</connectionreferencedisplayname>
      <connectorid>/providers/Microsoft.PowerApps/apis/${lower(r.connector)}</connectorid>
${r.description ? `      <description>${xmlText(r.description)}</description>\n` : ''}      <iscustomizable>1</iscustomizable>
      <promptingbehavior>0</promptingbehavior>
      <statecode>0</statecode>
      <statuscode>1</statuscode>
    </connectionreference>
`).join('')}  </connectionreferences>
` : '';
  return `${HEAD}<ImportExportXml xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <Entities />
  <Roles />
  <Workflows />
  <FieldSecurityProfiles />
  <Templates />
  <EntityMaps />
  <EntityRelationships />
  <OrganizationSettings />
  <optionsets />
  <CustomControls />
  <SolutionPluginAssemblies />
  <EntityDataProviders />
${block}  <Languages>
    <Language>1033</Language>
  </Languages>
</ImportExportXml>
`;
}

// Dataverse keeps the default of a boolean variable as yes or no.
function storedDefault(variable) {
  const value = variable.default;
  if (isEmpty(value)) return undefined;
  if (variable.type === 'boolean') return lower(value) === 'true' ? 'yes' : 'no';
  if (variable.type === 'json' && typeof value !== 'string') return JSON.stringify(value);
  return String(value).trim() === '' ? String(value) : variable.type === 'number' ? String(value).trim() : String(value);
}

function variableXml(solution, variable) {
  const label = (tag, value) => `  <${tag} default="${xml(value)}">\n    <label description="${xml(value)}" languagecode="1033" />\n  </${tag}>\n`;
  const stored = storedDefault(variable);
  return `<environmentvariabledefinition schemaname="${schemaName(solution, variable.key)}">
${stored === undefined ? '' : `  <defaultvalue>${xmlText(stored)}</defaultvalue>\n`}${variable.description ? label('description', variable.description) : ''}${label('displayname', variable.displayName || variable.key)}  <introducedversion>1.0.0.0</introducedversion>
  <iscustomizable>1</iscustomizable>
  <isrequired>0</isrequired>
  <secretstore>0</secretstore>
  <type>10000000${{ text: 0, number: 1, boolean: 2, json: 3, secret: 5 }[variable.type]}</type>
</environmentvariabledefinition>
`;
}

function workflowXml(flow, fileName, { attributes = '', category, introduced, middle = '', tail = '' }) {
  const descriptions = flow.description
    ? `  <Descriptions>\n    <Description languagecode="1033" description="${xml(flow.description)}" />\n  </Descriptions>\n` : '';
  return `${HEAD}<Workflow WorkflowId="{${lower(flow.id)}}" Name="${xml(flow.name)}"${flow.description ? ` Description="${xml(flow.description)}"` : ''}${attributes}>
  <JsonFileName>/Workflows/${fileName}</JsonFileName>
  <Type>1</Type>
  <Subprocess>0</Subprocess>
  <Category>${category}</Category>
  <Mode>0</Mode>
  <Scope>4</Scope>
  <OnDemand>0</OnDemand>
  <TriggerOnCreate>0</TriggerOnCreate>
  <TriggerOnDelete>0</TriggerOnDelete>
  <AsyncAutodelete>0</AsyncAutodelete>
  <SyncWorkflowLogOnFailure>0</SyncWorkflowLogOnFailure>
  <StateCode>1</StateCode>
  <StatusCode>2</StatusCode>
  <RunAs>1</RunAs>
  <IsTransacted>1</IsTransacted>
  <IntroducedVersion>${introduced}</IntroducedVersion>
  <IsCustomizable>1</IsCustomizable>
  <BusinessProcessType>0</BusinessProcessType>
${middle}  <PrimaryEntity>none</PrimaryEntity>
  <LocalizedNames>
    <LocalizedName languagecode="1033" description="${xml(flow.name)}" />
  </LocalizedNames>
${descriptions}</Workflow>
`;
}

// ---------------------------------------------------------------------------------------------
// Cloud flow

function cloudFlow(solution, flow, content) {
  const place = flow.file;
  if (!isObject(content) || !isObject(content.triggers) || !isObject(content.actions)) throw new Error(`${place}: it needs "triggers" and "actions"`);
  const extra = Object.keys(content).filter((k) => k !== 'triggers' && k !== 'actions');
  if (extra.length) throw new Error(`${place}: only "triggers" and "actions" belong here, not ${extra.join(', ')}. Connections and parameters are added by this script`);

  const variables = list(solution.environmentVariables);
  const usedVariables = new Map();
  const usedReferences = new Map();

  const text = (value, at) => {
    let result = replaceTokens(value, solution, `${place}, ${at}`);
    for (const e of expressionsIn(result).reverse()) {
      for (const call of callsOf(e.text).filter((c) => c.name === 'parameters' && c.value !== undefined && !c.value.startsWith('$')).reverse()) {
        const variable = variables.find((v) => lower(v.key) === lower(call.value));
        if (!variable) throw new Error(`${place}, ${at}: parameters('${call.value}') names no environment variable of solution.json`);
        if (variable.type === 'secret') throw new Error(`${place}, ${at}: the secret "${variable.key}" cannot be read with parameters(). Use the Dataverse action PerformUnboundAction with RetrieveEnvironmentVariableSecretValue and {{env:${variable.key}}}`);
        usedVariables.set(variable.key, variable);
        const name = parameterName(solution, variable).replace(/'/g, "''");
        result = `${result.slice(0, e.start + call.start)}'${name}'${result.slice(e.start + call.end)}`;
      }
    }
    return result;
  };
  const change = (value, at) => {
    if (typeof value === 'string') return text(value, at);
    if (Array.isArray(value)) return value.map((v, i) => change(v, `${at}[${i}]`));
    if (!isObject(value)) return value;
    const result = Object.fromEntries(Object.entries(value).map(([k, v]) => [text(k, at), change(v, at ? `${at}.${k}` : k)]));
    if (CONNECTION_ACTION.test(value.type) && isObject(value.inputs)) {
      const host = value.inputs.host;
      const reference = list(solution.connectionReferences).find((r) => r.key === host?.connectionName);
      if (!reference) throw new Error(`${place}, ${at}: "connectionName" ${JSON.stringify(host?.connectionName)} is no key of "connectionReferences" in solution.json`);
      const apiId = `/providers/Microsoft.PowerApps/apis/${lower(reference.connector)}`;
      if (host.apiId !== undefined && lower(host.apiId) !== lower(apiId)) throw new Error(`${place}, ${at}: "apiId" is ${host.apiId}, but the connection reference "${reference.key}" is for ${reference.connector}`);
      usedReferences.set(reference.key, reference);
      result.inputs = { ...result.inputs, host: { ...result.inputs.host, apiId } };
      if (result.inputs.authentication === undefined) result.inputs.authentication = "@parameters('$authentication')";
    }
    return result;
  };
  const triggers = change(content.triggers, 'triggers');
  const actions = change(content.actions, 'actions');

  const parameters = {
    $connections: { defaultValue: {}, type: 'Object' },
    $authentication: { defaultValue: {}, type: 'SecureObject' },
  };
  for (const variable of variables.filter((v) => usedVariables.has(v.key))) {
    const parameter = { type: 'String', metadata: { schemaName: schemaName(solution, variable.key), description: variable.description || '' } };
    let value = isEmpty(variable.default) ? undefined : variable.default;
    if (variable.type === 'number') { if (value !== undefined) value = Number(value); parameter.type = Number.isInteger(value) ? 'Int' : 'Float'; }
    if (variable.type === 'boolean') { if (value !== undefined) value = lower(value) === 'true'; parameter.type = 'Bool'; }
    if (variable.type === 'json') { if (typeof value === 'string') value = JSON.parse(value); parameter.type = Array.isArray(value) ? 'Array' : 'Object'; }
    parameters[parameterName(solution, variable)] = value === undefined ? parameter : { defaultValue: value, ...parameter };
  }
  const references = {};
  for (const reference of list(solution.connectionReferences).filter((r) => usedReferences.has(r.key))) {
    references[reference.key] = {
      runtimeSource: 'embedded',
      connection: { connectionReferenceLogicalName: schemaName(solution, reference.key) },
      api: { name: lower(reference.connector) },
    };
  }
  return {
    properties: {
      connectionReferences: references,
      definition: {
        $schema: 'https://schema.management.azure.com/providers/Microsoft.Logic/schemas/2016-06-01/workflowdefinition.json#',
        contentVersion: '1.0.0.0',
        parameters,
        triggers,
        actions,
      },
    },
    schemaVersion: '1.0.0.0',
  };
}

// ---------------------------------------------------------------------------------------------
// Desktop flow

const ROBIN_TYPE = { text: 'String', number: 'Numeric', boolean: 'Bool' };
const SCHEMA_TYPE = { text: 'string', number: 'number', boolean: 'boolean' };

function robinText(value) {
  const escaped = value.replace(/\r\n?/g, '\n').replace(/\\/g, '\\\\').replace(/'/g, "\\'").replace(/"/g, '\\"').replace(/\n/g, '\r\n');
  return /\n/.test(value) || /\r/.test(value) ? `'''${escaped}'''` : `'${escaped}'`;
}

function robinDefault(input) {
  if (isEmpty(input.default) && input.type !== 'text') return undefined;
  if (input.type === 'number') return String(Number(input.default));
  if (input.type === 'boolean') return lower(input.default) === 'true' ? 'True' : 'False';
  return robinText(input.default ?? '');
}

function schemaProperty(value, isInput) {
  const text = robinDefault(value);
  return {
    ...(isInput ? { isOptional: isOptional(value) } : {}),
    default: '',
    description: (value.description || '').replace(/\r\n?|\n/g, '\r\n'),
    format: value.sensitive ? 'password' : null,
    title: value.name,
    type: SCHEMA_TYPE[value.type],
    value: !isInput || value.sensitive || text === undefined ? null : value.type === 'text' ? (value.default ?? '') : text,
  };
}

// An input with a default may be left out by the caller, unless "optional" says otherwise.
const isOptional = (input) => input.optional ?? !isEmpty(input.default);

function robinHeader(flow) {
  const inputs = list(flow.inputs);
  const outputs = list(flow.outputs);
  const sensitive = [...new Set([...[...inputs, ...outputs].filter((v) => v.sensitive).map((v) => v.name), ...list(flow.sensitiveVariables)])];
  const common = (v) => `'Description': ${robinText(v.description || '')}, 'FriendlyName': '${v.name}', 'Type': '${ROBIN_TYPE[v.type]}'`;
  return [
    "@@ConnectionString: ''",
    "@@Type: 'Local'",
    "@@DesktopType: 'local'",
    "@@DisplayName: 'Local computer'",
    "IMPORT 'controlRepo.appmask' AS appmask",
    "IMPORT 'imageRepo.imgrepo' AS imgrepo",
    `@SENSITIVE: [${sensitive.join(', ')}]`,
    ...inputs.map((v) => {
      const value = robinDefault(v);
      return `@INPUT ${v.name} : { ${common(v)}, 'IsOptional': ${isOptional(v) ? 'True' : 'False'}${value === undefined ? '' : `, 'DefaultValue': ${value}`} }`;
    }),
    ...outputs.map((v) => `@OUTPUT ${v.name} : { ${common(v)} }`),
  ];
}

// An id that is always the same for the same flow and purpose.
function derivedId(flow, purpose) {
  const hash = crypto.createHash('sha256').update(`${lower(flow.id)}/${purpose}`).digest('hex');
  return `${hash.slice(0, 8)}-${hash.slice(8, 12)}-5${hash.slice(13, 16)}-${((parseInt(hash[16], 16) & 3) | 8).toString(16)}${hash.slice(17, 20)}-${hash.slice(20, 32)}`;
}

const ENGINE = {
  CreatedEngineVersion: { Major: 2, Minor: 24, Build: 152, Revision: 26342, MajorRevision: 0, MinorRevision: 26342 },
  ModuleReferences: [],
  ConnectorReferences: [],
  PowerFxEnabled: false,
  EngineVersion: { Major: 2, Minor: 0, Build: 152, Revision: 26342, MajorRevision: 0, MinorRevision: 26342 },
  PowerFxVersion: { Major: 1, Minor: 11, Build: 0, Revision: 2, MajorRevision: 0, MinorRevision: 2 },
};

function desktopFlow(solution, flow, script, elements, saveId) {
  const id = lower(flow.id);
  const flows = new Map();
  const variables = new Map();
  for (const [, kind, key] of script.matchAll(TOKEN)) {
    const target = list(kind === 'flow' ? solution.flows : solution.environmentVariables).find((e) => lower(e.key) === lower(key));
    if (target && kind === 'flow' && target.type !== 'desktop') throw new Error(`${flow.file}: {{flow:${key}}} is a cloud flow; a desktop flow can only call a desktop flow`);
    if (target) (kind === 'flow' ? flows : variables).set(target.key, target);
  }
  const lines = replaceTokens(script, solution, flow.file).replace(/\r\n?/g, '\n').replace(/\s+$/, '').split('\n');
  if (!lines.some((l) => l.trim())) throw new Error(`${flow.file}: the script is empty`);
  const definition = `${[...robinHeader(flow), ...lines].join('\n').replace(/\r?\n/g, '\r\n')}\r\n`;
  const variableNames = [...variables.values()].map((v) => schemaName(solution, v.key));

  if (elements !== undefined && (!isObject(elements) || !Array.isArray(elements.Screens))) throw new Error(`${flow.elements}: it needs a list "Screens"`);
  const binaries = [
    { type: 'ManifestFile', name: 'Desktop flow manifest file', reference: 'flow.manifest', content: ENGINE },
    { type: 'ControlRepository', name: 'Desktop flow ui elements', reference: 'controlRepo.appmask', content: { Version: 1, ...(elements || { Screens: [] }) } },
    { type: 'ImageRepository', name: 'Desktop flow images', reference: 'imageRepo.imgrepo', content: { Folders: [], Images: [], Version: 1 } },
    { type: 'DependenciesFile', name: 'Desktop flow dependencies file', reference: 'flow.dependencies', content: { EnvironmentVariables: [], Credentials: [] } },
  ].map((b) => ({ ...b, id: derivedId(flow, b.type), fileId: b.type === 'ManifestFile' ? derivedId(flow, b.type) : derivedId(flow, `${b.type}/data`) }));

  const files = {};
  for (const b of binaries) {
    const dataFile = `${b.type}_${b.fileId}.json`;
    files[`desktopflowbinaries/${b.id}/data/${dataFile}`] = JSON.stringify({ ...b.content, saveId });
    files[`desktopflowbinaries/${b.id}/desktopflowbinary.xml`] = `<desktopflowbinary desktopflowbinaryid="${b.id}">
  <data mimetype="application/json">${dataFile}</data>
  <iscustomizable>1</iscustomizable>
  <metadata>{}</metadata>
  <mimetype>application/json</mimetype>
  <name>${b.name}</name>
  <process>
    <workflowid>${id}</workflowid>
  </process>
  <reference>${b.reference}</reference>
  <statecode>0</statecode>
  <statuscode>1</statuscode>
  <type>${b.type}</type>
</desktopflowbinary>
`;
  }

  const schema = (values, isInput) => (values.length ? {
    ...(isInput ? { required: values.filter((v) => !isOptional(v)).map((v) => v.name) } : {}),
    properties: Object.fromEntries(values.map((v) => [v.name, schemaProperty(v, isInput)])),
    type: 'object',
  } : null);
  const metadata = {
    clientversion: '2.75.00152.26342', isvalid: true,
    $schema: 'https://schema.management.azure.com/providers/Microsoft.Logic/schemas/2016-06-01/workflowdefinition.json#',
    schemaVersion: 'ROBIN_20211012',
    containsActiveConnections: false, containsGptPredictActions: false, containsActiveCopilotActions: false,
    containsActiveWorkQueuesActions: false, containsActiveLogMessageActions: false, containsActiveRepairWithAIActions: false,
    containsActiveCredentialsActions: false, multipleRequestsState: 0, scriptType: 0,
    disableScreenshotCaptureOnError: true,
    missingUiElementRepairType: null, repairDiagnosticsEnabled: null, flowTimeout: null, screenResolution: null,
    flowLogsVerbosity: null, flowGeneratedBy: 'PADDesigner', saveId,
  };
  const dependencies = {
    childFlows: [...flows.values()].map((f) => lower(f.id)), workQueues: [], environmentVariableSchemaNames: variableNames,
    aiModels: [], requiredBinaries: binaries.map((b) => b.id), canvasApps: [],
  };
  const element = (tag, value) => `  <${tag}>${xmlText(jsonText(value))}</${tag}>\n`;
  const outputs = list(flow.outputs);
  return {
    files,
    json: JSON.stringify({
      properties: {
        definition: { package: '' },
        inputs: { schema: { required: null, properties: {}, type: 'object' } },
        outputs: { schema: { properties: {}, type: 'object' } },
      },
      schemaversion: 'ROBIN_202208_DVRS',
    }),
    parts: {
      attributes: ' xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"',
      category: 6,
      introduced: '1.0',
      middle: `  <UIFlowType>2</UIFlowType>
  <IsCustomProcessingStepAllowedForOtherPublishers>1</IsCustomProcessingStepAllowedForOtherPublishers>
  <ModernFlowType>0</ModernFlowType>
${element('Metadata', metadata)}${element('Inputs', { schema: schema(list(flow.inputs), true) })}${element('Outputs', { schema: schema(outputs, false) ?? { properties: {}, type: 'object' } })}${element('Dependencies', dependencies)}${element('ConnectionReferences', [])}${element('Definition', definition)}  <SchemaVersion>2022.07</SchemaVersion>
${element('Claims', [])}${element('DesktopFlowModules', [])}${element('Credentials', [])}`,
    },
  };
}

// ---------------------------------------------------------------------------------------------

// The files of src/ as { path: text }. Throws when a flow file is wrong.
function buildFiles(solution, folder, newSaveId = () => crypto.randomUUID()) {
  const files = {
    'Other/Solution.xml': solutionXml(solution),
    'Other/Customizations.xml': customizationsXml(solution),
    'Other/Relationships.xml': `${HEAD}<EntityRelationships xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" />\n`,
  };
  for (const variable of list(solution.environmentVariables)) {
    files[`environmentvariabledefinitions/${schemaName(solution, variable.key)}/environmentvariabledefinition.xml`] = variableXml(solution, variable);
  }
  for (const flow of solution.flows) {
    const fileName = `${flow.name.replace(/[^A-Za-z0-9]/g, '') || 'Flow'}-${flow.id.toUpperCase()}.json`;
    let parts;
    if (flow.type === 'cloud') {
      files[`Workflows/${fileName}`] = `${JSON.stringify(cloudFlow(solution, flow, readJson(path.join(folder, flow.file))), null, 2)}\n`;
      parts = { category: 5, introduced: '1.0.0.0', middle: '  <IsCustomProcessingStepAllowedForOtherPublishers>1</IsCustomProcessingStepAllowedForOtherPublishers>\n' };
    } else {
      const elements = flow.elements === undefined ? undefined : readJson(path.join(folder, flow.elements));
      const built = desktopFlow(solution, flow, readText(path.join(folder, flow.file)), elements, newSaveId());
      Object.assign(files, built.files);
      files[`Workflows/${fileName}`] = built.json;
      parts = built.parts;
    }
    files[`Workflows/${fileName}.data.xml`] = workflowXml(flow, fileName, parts);
  }
  return files;
}

// Gives every flow an id. Returns whether one was missing.
function fillIds(solution) {
  let created = false;
  solution.flows = solution.flows.map((flow) => {
    if (flow.id !== undefined) return flow;
    created = true;
    const { key, type, name, ...rest } = flow;
    return { key, type, name, id: crypto.randomUUID(), ...rest };
  });
  return created;
}

// src/ may be replaced when this script made it, or when it is empty.
function checkTarget(target) {
  const stat = fs.lstatSync(target, { throwIfNoEntry: false });
  if (!stat) return;
  if (!stat.isDirectory()) throw new Error(`${target} is not a folder; it is not replaced`);
  if (fs.readdirSync(target).length && !fs.existsSync(path.join(target, MARKER))) throw new Error(`${target} was not made by this script; it is not replaced. Move it away first`);
}

function build(folder, { version, newSaveId } = {}) {
  const file = path.join(folder, 'solution.json');
  const solution = readJson(file);
  if (version !== undefined && isObject(solution)) solution.version = version;
  const errors = validateSolution(solution, folder);
  if (errors.length) throw new Error(errors.join('\n'));
  const before = readJson(file);
  const created = fillIds(solution);
  const files = buildFiles(solution, folder, newSaveId);

  const target = path.join(folder, 'src');
  checkTarget(target);
  // The ids are kept first: a build that stops later must not create others next time.
  if (created || before.version !== solution.version) fs.writeFileSync(file, `${JSON.stringify(solution, null, 2)}\n`);
  fs.rmSync(target, { recursive: true, force: true });
  fs.mkdirSync(target, { recursive: true });
  fs.writeFileSync(path.join(target, MARKER), 'This folder is generated from solution.json and flows/. It is replaced by the next build.\n');
  for (const [name, text] of Object.entries(files)) {
    const full = path.join(target, name);
    fs.mkdirSync(path.dirname(full), { recursive: true });
    fs.writeFileSync(full, text);
  }
  return { solution, files: Object.keys(files), created };
}

function main(argv) {
  let folder;
  let version;
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--version' && argv[i + 1]) version = argv[++i];
    else if (argv[i].startsWith('--') || folder) { folder = undefined; break; }
    else folder = argv[i];
  }
  if (!folder) { console.error('Usage: node build-solution.js <bot>-solution [--version 1.0.0.2]'); return 2; }
  if (!fs.existsSync(path.join(folder, 'solution.json'))) { console.error(`${path.join(folder, 'solution.json')} does not exist`); return 2; }
  try {
    const { solution, files, created } = build(folder, { version });
    const count = (type) => solution.flows.filter((f) => f.type === type).length;
    console.log(`${solution.uniqueName} ${solution.version}: ${count('cloud')} cloud flow(s), ${count('desktop')} desktop flow(s), ${list(solution.connectionReferences).length} connection reference(s), ${list(solution.environmentVariables).length} environment variable(s).`);
    console.log(`${files.length} files written to ${path.join(folder, 'src')}.${created ? ' New ids are written to solution.json.' : ''}`);
    const open = list(solution.environmentVariables).filter((v) => isEmpty(v.default)).map((v) => `${v.key} (${schemaName(solution, v.key)})`);
    if (open.length) console.log(`Without a default, a value is needed at the import: ${open.join(', ')}`);
    return 0;
  } catch (e) {
    for (const line of e.message.split('\n')) console.error(`ERROR  ${line}`);
    return 1;
  }
}

module.exports = { RESERVED, build, buildFiles, validateSolution, schemaName, expressionsIn, tokensOf, callsOf, readJson, readText, MARKER, TOKEN, GUID, CONNECTION_ACTION };

if (require.main === module) process.exitCode = main(process.argv.slice(2));
