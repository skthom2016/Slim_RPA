const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');
const { checkSolution } = require('./check-solution');
const { build, MARKER } = require('./build-solution');

const act = (id, extra = {}) => ({ id, kind: 'action', intent: `do ${id}`, ...extra });
const bot = (steps, more = {}) => ({ vVersion: '0.1', process: { name: 'x' }, flows: [{ id: 'Main', entry: true, steps }], ...more });
const V = bot([act('a'), { id: 'b', kind: 'forEach', steps: [act('c')] }, act('d'), act('e'), act('f')]);

const terminate = (message) => ({ type: 'Terminate', description: 'added: report the error', runAfter: { Failed: ['Succeeded'] }, inputs: { runStatus: 'Failed', runError: { code: 'x', message } } });
// A clean folder: every rule below starts from it and breaks one thing.
const clean = () => ({
  v: structuredClone(V),
  solution: {
    uniqueName: 'Sample', displayName: 'Sample', version: '1.0.0.1',
    publisher: { uniqueName: 'VExport', displayName: 'V Export', prefix: 'vexp', optionValuePrefix: 72100 },
    flows: [
      { key: 'main', type: 'cloud', name: 'Main', file: 'flows/main.cloud.json', description: 'main' },
      { key: 'child', type: 'cloud', name: 'Child', file: 'flows/child.cloud.json', description: 'child' },
      { key: 'desk', type: 'desktop', name: 'Desk', file: 'flows/desk.robin', description: 'desk', elements: 'flows/desk.elements.json',
        inputs: [{ name: 'Folder', type: 'text', description: 'x' }, { name: 'Password', type: 'text', description: 'x', sensitive: true }],
        outputs: [{ name: 'Result', type: 'text', description: 'x' }] },
      { key: 'sub', type: 'desktop', name: 'Sub', file: 'flows/sub.robin', description: 'sub',
        inputs: [{ name: 'Source', type: 'text', description: 'x' }], outputs: [{ name: 'Out', type: 'text', description: 'x' }] },
    ],
    connectionReferences: [{ key: 'sharepoint', connector: 'shared_sharepointonline' }, { key: 'desktop', connector: 'shared_uiflow' }, { key: 'dataverse', connector: 'shared_commondataserviceforapps' }],
    environmentVariables: [{ key: 'Site', type: 'text', description: 'x', default: 'https://contoso.sharepoint.com/sites/x' }, { key: 'Login', type: 'secret', description: 'x' }],
  },
  main: {
    triggers: { Recurrence: { type: 'Recurrence', description: 'added: start', recurrence: { frequency: 'Day', interval: 1 } } },
    actions: {
      Init: { type: 'InitializeVariable', description: 'added: counter', runAfter: {}, inputs: { variables: [{ name: 'n', type: 'integer', value: 0 }] } },
      Main: { type: 'Scope', description: 'added: all work', runAfter: { Init: ['Succeeded'] }, actions: {
        Rows: { type: 'OpenApiConnection', description: 'a: read the rows', runAfter: {}, inputs: { host: { connectionName: 'sharepoint', operationId: 'GetItems', apiId: '/providers/Microsoft.PowerApps/apis/shared_sharepointonline' }, parameters: { dataset: "@parameters('Site')" } } },
        Loop: { type: 'Foreach', description: 'b: each row', runAfter: { Rows: ['Succeeded'] }, foreach: "@outputs('Rows')?['body/value']", actions: {
          One: { type: 'Compose', description: 'c: one row', runAfter: {}, inputs: "@{items('Loop')?['Title']} @@{x}" },
          Count: { type: 'IncrementVariable', description: 'added: count', runAfter: { One: ['Succeeded'] }, inputs: { name: 'n', value: 1 } },
        } },
        Secret: { type: 'OpenApiConnection', description: 'added: login', runAfter: { Loop: ['Succeeded'] }, inputs: { host: { connectionName: 'dataverse', operationId: 'PerformUnboundAction', apiId: '/providers/Microsoft.PowerApps/apis/shared_commondataserviceforapps' }, parameters: { actionName: 'RetrieveEnvironmentVariableSecretValue', 'item/EnvironmentVariableName': '{{env:Login}}' } }, runtimeConfiguration: { secureData: { properties: ['outputs'] } } },
        Desk: { type: 'OpenApiConnection', description: 'added: desktop flow', runAfter: { Secret: ['Succeeded'] }, inputs: { host: { connectionName: 'desktop', operationId: 'RunUIFlow_V2', apiId: '/providers/Microsoft.PowerApps/apis/shared_uiflow' }, parameters: { uiFlowId: '{{flow:desk}}', runMode: 'attended', 'item/Password': "@body('Secret')?['EnvironmentVariableSecretValue']" } }, runtimeConfiguration: { secureData: { properties: ['inputs'] } } },
        Until: { type: 'Until', description: 'added: wait', runAfter: { Desk: ['Succeeded'] }, expression: "@or(equals(body('Tick'), 1), greater(iterationIndexes('Until'), 3))", limit: { count: 5 }, actions: { Tick: { type: 'Compose', description: 'added: tick', runAfter: {}, inputs: 1 } } },
        Check: { type: 'If', description: 'added: more than one', runAfter: { Until: ['Succeeded'] }, expression: { and: [{ greater: ["@variables('n')", 1] }] },
          actions: { Yes: { type: 'Compose', description: 'added: yes', runAfter: {}, inputs: "@outputs('One')" } }, else: { actions: { No: { type: 'Compose', description: 'added: no', runAfter: {}, inputs: 'no' } } } },
        Which: { type: 'Switch', description: 'added: which', runAfter: { Check: ['Succeeded'] }, expression: "@string(variables('n'))", cases: { Case: { case: '1', actions: { C1: { type: 'Compose', description: 'added: case', runAfter: {}, inputs: 1 } } } }, default: { actions: {} } },
        Child: { type: 'Workflow', description: 'added: child', runAfter: { Which: ['Succeeded'] }, inputs: { host: { workflowReferenceName: '{{flow:child}}' }, body: {} } },
      } },
      Failed: { type: 'Query', description: 'added: failed actions', runAfter: { Main: ['Failed', 'TimedOut'] }, inputs: { from: "@result('Main')", where: "@equals(item()?['status'], 'Failed')" } },
      Report: terminate("@{first(body('Failed'))?['error']?['message']}"),
    },
  },
  child: {
    triggers: { manual: { type: 'Request', kind: 'Button', description: 'added: start', inputs: { schema: {} } } },
    actions: {
      Work: { type: 'Compose', description: 'added: work', runAfter: {}, inputs: "@triggerBody()?['x']" },
      Answer: { type: 'Response', description: 'added: answer', runAfter: { Work: ['Succeeded'] }, inputs: { statusCode: 200 } },
      Failed: { type: 'Compose', description: 'added: error', runAfter: { Work: ['Failed'] }, inputs: 'failed' },
      Report: terminate('failed'),
    },
  },
  desk: `/# A comment
in two lines #/
**REGION Start
# d: read all files
Folder.GetFiles Folder: Folder FileFilter: $'''*''' Files=> Files
ON ERROR REPEAT 3 TIMES WAIT 3
ON ERROR FileNotFoundError
    GOTO Failed
ON ERROR
    GOTO Failed
END
**ENDREGION
# An ordinary comment
LOOP FOREACH File IN Files
    IF File.Size > 0 AND IsNotEmpty(File) THEN
        CALL Handle
        NEXT LOOP
    ELSE IF File.Size = 0 THEN
        EXIT LOOP
    ELSE
        SET Result TO $'''%File.Name% is 100%% \\'empty\\' & %Folder%'''
    END
END
# added: sign in
WebAutomation.LaunchEdge.LaunchEdge Url: $'''https://example.com''' BrowserInstance=> Browser
WebAutomation.PopulateTextField.PopulateTextField BrowserInstance: Browser Control: appmask['Page \\'Login\\'']['Field'] Text: Password Mode: WebAutomation.PopulateTextMode.Replace
LOOP Index FROM 1 TO 3 STEP 1
    WAIT Index
END
LOOP WHILE (Index) < (5)
    SET Index TO Index + 1
END
SWITCH Index
    CASE = 5
        SET Data TO { 'x': Index }
        SET Data['x'] TO $'''%Data['x']%'''
    DEFAULT
        EXIT Code: 1
END
BLOCK Try
ON BLOCK ERROR all
    ERROR => LastError Reset: True
    THROW ERROR
END
    External.RunFlow FlowId: '{{flow:sub}}' WaitToComplete: True @Source: LastError @Out=> Result
END
LABEL Failed
SET Result TO $'''failed'''
# e: one file
FUNCTION Handle GLOBAL
    SET Result TO File
    IF Result = '' THEN
        EXIT FUNCTION
    END
END FUNCTION
`,
  elements: { Screens: [{ Name: "Page 'Login'", Controls: [{ Name: 'Field' }] }], Version: 1 },
  sub: '# f: the rest\nSET Out TO Source\n',
  files: {},
});

function write(t, c) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'check-solution-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  fs.mkdirSync(path.join(dir, 'flows'));
  const files = { 'solution.json': c.solution, 'flows/main.cloud.json': c.main, 'flows/child.cloud.json': c.child, 'flows/desk.robin': c.desk, 'flows/desk.elements.json': c.elements, 'flows/sub.robin': c.sub, ...c.files };
  for (const [name, value] of Object.entries(files)) if (value !== undefined) {
    fs.mkdirSync(path.dirname(path.join(dir, name)), { recursive: true });
    fs.writeFileSync(path.join(dir, name), typeof value === 'string' || Buffer.isBuffer(value) ? value : JSON.stringify(value));
  }
  return dir;
}

// Each case: a change of the clean folder, and the errors or warnings that it has to give.
function run(t, cases, kind = 'errors') {
  for (const [change, ...messages] of cases) {
    const c = clean();
    change(c);
    const result = checkSolution(c.v, write(t, c), c.redesign);
    for (const message of messages) assert.ok(result[kind].some((e) => message.test(e)), `${message} not in ${JSON.stringify(result, null, 1)}`);
    if (kind === 'warnings') assert.deepStrictEqual(result.errors, [], String(messages[0]));
  }
}
const inMain = (c) => c.main.actions.Main.actions;
const desk = (from, to) => (c) => { assert.ok(c.desk.includes(from), from); c.desk = c.desk.replace(from, () => to); };
const append = (text) => (c) => { c.sub += text; };
const input = (text) => (c) => { inMain(c).Loop.actions.One.inputs = text; };

test('the clean folder has no errors and no warnings, and it can be built', (t) => {
  const c = clean();
  const dir = write(t, c);
  const first = checkSolution(c.v, dir);
  assert.deepStrictEqual([first.errors, first.warnings], [[], []]);
  assert.deepStrictEqual({ built: first.counts.built, leftOut: first.counts.leftOut, needsRedesign: first.counts.needsRedesign }, { built: 6, leftOut: 0, needsRedesign: 0 });
  build(dir);
  assert.deepStrictEqual(checkSolution(c.v, dir).errors, []);
});

test('coverage: missing, unknown, removed and proposed steps', (t) => {
  run(t, [
    [(c) => { delete inMain(c).Loop.actions.One.description; }, /actions\.One: the description is missing/, /V step c \(do c\): not built/],
    [(c) => { inMain(c).Loop.actions.One.description = 'write it'; }, /the description names no V step/],
    [(c) => { inMain(c).Loop.actions.One.description = 'c, zz: write it'; }, /flows\/main\.cloud\.json, actions\.Main\.actions\.Loop\.actions\.One: "zz" is not a step/],
    [(c) => { delete c.main.triggers.Recurrence.description; }, /triggers\.Recurrence: the description is missing/],
    [(c) => { c.sub = c.sub.replace('f:', 'added:'); }, /V step f \(do f\): not built/],
    [(c) => { c.sub = c.sub.replace('f:', 'g:'); }, /flows\/sub\.robin:1: "g" is not a step/],
    [(c) => { c.sub = 'SET Out TO Source\n# f: the rest\n'; }, /sub\.robin:1: no comment above/, /sub\.robin:2: no action follows this comment/, /V step f .*not built/],
    [(c) => { c.sub = '# added: x\nSET Out TO Source\n# f: the rest\n# added: y\nSET Out TO Source'; }, /sub\.robin:3: no action follows/],
    [desk('# e: one file\n', ''), /V step e .*not built/],
    [(c) => { c.v.flows[0].steps[1].agreed = { questions: ['q'], remove: true }; }, /"b" is left out by an agreed change/, /"c" is left out/],
    [(c) => { c.v.flows[0].steps[1].agreed = { questions: ['q'], steps: [act('new')] }; }, /V step new .*not built/, /"c" is left out/],
    [(c) => { c.v.questions = [{ id: 'q', proposed: act('p') }]; c.sub = c.sub.replace('f:', 'f, p:'); }, /"p" is only proposed/],
    [(c) => { c.v.flows[0].steps.push({ kind: 'action' }); }, /V step flows\[0\]\.steps\[5\]: it has no id/],
    [(c) => { c.redesign = ['zz', 'a']; }, /--needs-redesign: "zz" is not a step/, /--needs-redesign: "a" is also built/],
  ]);
});

test('coverage: needs redesign covers what it holds and what only it calls', (t) => {
  const c = clean();
  c.v.flows[0].steps.push({ id: 'g', kind: 'if', then: [act('h'), { id: 'i', kind: 'call', flow: 'Sub' }] });
  c.v.flows.push({ id: 'Sub', steps: [act('s')] });
  const { errors, counts } = checkSolution(c.v, write(t, c), ['g']);
  assert.deepStrictEqual(errors, []);
  assert.deepStrictEqual([counts.needsRedesign, counts.coveredByParent], [1, 3]);
});

test('files that cannot be read, and solution.json', (t) => {
  run(t, [
    [(c) => { c.files['solution.json'] = '{'; }, /solution\.json: .*JSON/],
    [(c) => { c.solution.flows = 'x'; }, /flows: has to be a list/],
    [(c) => { c.solution.version = '1'; }, /version: needs four numbers/],
    [(c) => { c.main = '{'; }, /flows\/main\.cloud\.json: /],
    [(c) => { c.main = {}; }, /main\.cloud\.json: it needs "triggers" and "actions"/],
    [(c) => { c.main = undefined; }, /flows\[0\]\.file: the file .* does not exist/],
    [(c) => { c.elements = '{'; }, /desk\.elements\.json: /],
    [(c) => { c.elements = []; }, /it needs a list "Screens"/],
    [(c) => { c.main.extra = 1; }, /build: .*only "triggers" and "actions" belong here/],
  ]);
});

test('cloud flow: names, order and structure', (t) => {
  run(t, [
    [(c) => { c.main = JSON.stringify(c.main).replace('"One":{', '"Count":{"type":"Compose"},"One":{'); }, /actions\.Main\.actions\.Loop\.actions: the name "Count" stands twice in the same object/],
    [(c) => { inMain(c).one = { type: 'Compose', description: 'added: x', runAfter: { Rows: ['Succeeded'] } }; }, /the name "(one|One)" is used twice in the flow/],
    [(c) => { inMain(c).Loop.runAfter = { Nope: ['Succeeded'] }; }, /actions\.Main\.actions\.Loop: "runAfter" names "Nope", which does not exist/],
    [(c) => { inMain(c).Loop.runAfter = { Init: ['Succeeded'] }; }, /"Init", which is not in the same scope/],
    [(c) => { inMain(c).Loop.runAfter = { Rows: ['Success'] }; }, /the state "Success"; possible are/],
    [(c) => { inMain(c).Loop.runAfter = { Rows: [] }; }, /gives no state for "Rows"/],
    [(c) => { inMain(c).Loop.runAfter = 'Rows'; }, /"runAfter" has to be an object/],
    [(c) => { inMain(c).Loop.runAfter = { Loop: ['Succeeded'] }; }, /names the action itself/],
    [(c) => { inMain(c).Rows.runAfter = { Child: ['Succeeded'] }; }, /actions\.Rows: its "runAfter" leads back to itself/],
    [(c) => { c.main.triggers.Second = c.main.triggers.Recurrence; }, /triggers: a cloud flow has one trigger, here are 2/],
    [(c) => { c.main.triggers = {}; }, /triggers: a trigger is missing/],
    [(c) => { c.main.triggers.Recurrence = 1; }, /triggers\.Recurrence: has to be an object/],
    [(c) => { c.child.actions = {}; }, /child\.cloud\.json, actions: the flow has no actions/],
    [(c) => { c.child.actions.Work = 1; }, /actions\.Work: has to be an object/],
    [(c) => { delete c.child.actions.Work.type; }, /actions\.Work: "type" is missing/],
    [(c) => { c.child.actions['a'.repeat(81)] = c.child.actions.Work; }, /longer than 80 characters/],
    [(c) => { c.child.actions['a/b'] = c.child.actions.Work; }, /a character that is not allowed/],
    [(c) => { c.child.actions.Work.description = `added: ${'x'.repeat(250)}`; }, /description is longer than 256/],
    [(c) => { let a = c.child.actions; for (let i = 0; i < 9; i++) { a[`S${i}`] = { type: 'Scope', description: 'added: x', runAfter: {}, actions: {} }; a = a[`S${i}`].actions; } a.Deep = { type: 'Compose', description: 'added: x', runAfter: {} }; }, /nested deeper than 8 levels/],
    [(c) => { for (let i = 0; i < 500; i++) c.child.actions[`X${i}`] = { type: 'Compose', description: 'added: x', runAfter: {} }; }, /at most 500 actions/],
    [(c) => { delete inMain(c).Loop.foreach; }, /the loop has no "foreach"/],
    [(c) => { delete inMain(c).Check.expression; }, /actions\.Check: "expression" is missing/],
    [(c) => { delete inMain(c).Which.cases; }, /"cases" is missing/],
    [(c) => { inMain(c).Which.cases = Object.fromEntries([...Array(26)].map((_, i) => [`K${i}`, { case: i, actions: {} }])); }, /at most 25 cases/],
    [(c) => { inMain(c).Loop.actions.Stop = { type: 'Terminate', description: 'added: x', runAfter: { Count: ['Succeeded'] }, inputs: { runStatus: 'Succeeded' } }; }, /Terminate is not possible inside a loop/],
    [(c) => { delete c.main.actions.Report; }, /main\.cloud\.json, actions: there is no error report/],
    [(c) => { c.main.actions.Failed.runAfter = { Main: ['Succeeded'] }; }, /there is no error report/],
    [(c) => { delete c.main.actions.Report.inputs.runError; }, /there is no error report/],
  ]);
});

test('cloud flow: expressions', (t) => {
  run(t, [
    [input("@concat('a', 'b'"), /actions\.One\.inputs: the brackets in .* do not match/],
    [input("@concat(['a')]"), /the brackets in/],
    [input("@concat('a, 'b')"), /a text in the expression is not closed/],
    [input("@{concat('a')"), /an "@\{" is not closed/],
    [input('@{}'), /the expression is empty/],
    [input('@concat("a")'), /single quotes, not in double quotes/],
    [input(`@concat('${'x'.repeat(8200)}')`), /longer than 8192/],
    [input("@body('Nope')"), /body\('Nope'\) names no action of the flow/],
    [input("@{outputs('Which')}"), /outputs\('Which'\) is used, but "Which" does not run before "One"/],
    [(c) => { inMain(c).Check.else.actions.No.inputs = "@outputs('Yes')"; }, /"Yes" does not run before "No"/],
    [(c) => { c.main.actions.Failed.inputs.from = "@result('Init')"; }, /result\('Init'\) needs a scope/],
    [(c) => { c.main.triggers.Recurrence.conditions = [{ expression: "@equals(body('Rows'), 1)" }]; }, /the trigger cannot use the action "Rows"/],
    [input("@items('Main')"), /items\('Main'\) names no Foreach loop/],
    [(c) => { inMain(c).Check.actions.Yes.inputs = "@items('Loop')"; }, /items\('Loop'\) is used outside that loop/],
    [(c) => { inMain(c).Check.actions.Yes.inputs = "@iterationIndexes('Until')"; }, /iterationIndexes\('Until'\) is used outside/],
    [input("@variables('m')"), /the variable "m" is not initialised/],
    [input("@parameters('Nope')"), /parameters\('Nope'\) names no environment variable/],
    [input("@parameters('Login')"), /the secret "Login" cannot be read with parameters/],
    [input('{{flow:nope}}'), /\{\{flow:nope\}\} names no flow/],
    [input('{{env:nope}}'), /\{\{env:nope\}\} names no environment variable/],
    [(c) => { inMain(c).Which.cases.Case.case = "@variables('m')"; }, /cases\.Case\.case: the variable "m"/],
    [(c) => { inMain(c).Loop.actions.One.inputs = { "@{body('Nope')}": 1 }; }, /body\('Nope'\)/],
  ]);
});

test('cloud flow: variables', (t) => {
  const second = (extra) => ({ type: 'InitializeVariable', description: 'added: x', runAfter: { Init: ['Succeeded'] }, inputs: { variables: [{ name: 'm', type: 'string', ...extra }] } });
  run(t, [
    [(c) => { inMain(c).Inner = { ...second(), runAfter: { Rows: ['Succeeded'] } }; }, /can only be initialised at the top level/],
    [(c) => { c.main.actions.Again = second({ name: 'N' }); }, /the variable "N" is initialised twice/],
    [(c) => { c.main.actions.Again = second({ type: 'text' }); }, /the variable "m" needs a type/],
    [(c) => { c.main.actions.Again = second({ name: undefined }); }, /the variable has no name/],
    [(c) => { c.main.actions.Again = { ...second(), inputs: {} }; }, /it initialises no variable/],
    [(c) => { c.main.actions.Again = second(); inMain(c).Loop.actions.One.inputs = "@variables('m')"; }, /the variable "m" is used before "Again" initialises it/],
    [(c) => { inMain(c).Loop.actions.Count.inputs.name = 'm'; }, /actions\.Count: the variable "m" is not initialised/],
    [(c) => { delete inMain(c).Loop.actions.Count.inputs.name; }, /it names no variable/],
    [(c) => { inMain(c).Loop.actions.Count.type = 'SetVariable'; inMain(c).Loop.actions.Count.inputs.value = "@add(variables('n'), 1)"; }, /the new value of "n" uses "n" itself/],
    [(c) => { c.main.actions.Init.inputs.variables = [...Array(251)].map((_, i) => ({ name: `n${i || ''}`, type: 'integer' })); }, /at most 250 variables/],
  ]);
});

test('cloud flow: connections, secrets and other flows', (t) => {
  run(t, [
    [(c) => { inMain(c).Rows.inputs.host.connectionName = 'mail'; }, /actions\.Rows: "connectionName" "mail" is no key/],
    [(c) => { delete inMain(c).Rows.inputs.host.operationId; }, /"operationId" is missing/],
    [(c) => { inMain(c).Rows.inputs.host.apiId = '/providers/Microsoft.PowerApps/apis/shared_office365'; }, /"apiId" has to be .*shared_sharepointonline/],
    [(c) => { delete inMain(c).Secret.runtimeConfiguration; }, /its outputs have to be hidden/],
    [(c) => { delete inMain(c).Desk.runtimeConfiguration; }, /its inputs have to be hidden/],
    [(c) => { inMain(c).Child.inputs.host.workflowReferenceName = '7e711e57-da69-472e-acd6-d826dc74c775'; }, /"workflowReferenceName" has to be \{\{flow:<key>\}\}/],
    [(c) => { inMain(c).Child.inputs.host.workflowReferenceName = '{{flow:desk}}'; }, /names the desktop flow "desk", but a cloud flow is needed/],
    [(c) => { inMain(c).Desk.inputs.parameters.uiFlowId = '{{flow:child}}'; }, /names the cloud flow "child", but a desktop flow is needed/],
    [(c) => { delete c.child.actions.Answer; }, /the called flow "child" has no Response/],
    [(c) => { c.child.triggers = c.main.triggers; }, /the called flow "child" needs a trigger of type Request/],
  ]);
});

test('desktop flow: blocks', (t) => {
  run(t, [
    [append('END\n'), /sub\.robin:3: END closes nothing/],
    [append("IF Source = '' THEN\n"), /sub\.robin:3: IF is not closed with END/],
    [append("IF Source = ''\nEND\n"), /IF has to end with THEN/],
    [append('ELSE\n'), /ELSE stands outside an IF/],
    [append("IF Source = '' THEN\nELSE\nELSE\nEND\n"), /sub\.robin:5: ELSE follows an ELSE/],
    [append("IF Source = '' THEN\nELSE IF Source = 'a'\nEND\n"), /ELSE IF has to end with THEN/],
    [append('LOOP 3\nEND\n'), /LOOP needs FOREACH/],
    [append('CASE = 1\n'), /CASE stands outside a SWITCH/],
    [append('ON BLOCK ERROR all\nEND\n'), /ON BLOCK ERROR stands outside a BLOCK/],
    [(c) => { c.sub = '# f: x\nON ERROR\nEND\nSET Out TO Source'; }, /sub\.robin:2: ON ERROR has to follow an action/],
    [append('NEXT LOOP\n'), /NEXT LOOP stands outside a LOOP/],
    [append('EXIT FUNCTION\n'), /EXIT FUNCTION stands outside a subflow/],
    [append('**REGION a\n'), /\*\*REGION is not closed/],
    [append('**ENDREGION\n'), /\*\*ENDREGION closes nothing/],
    [append("**REGION a\nEND\n**ENDREGION\n"), /END does not fit: \*\*REGION of line 3 is still open/],
    [append('Set Out\n'), /SET needs the form/],
    [append('Something else\n'), /"Something else" is no known statement/],
    [append('SET Out TO (Source\n'), /the brackets \( \) do not match/],
    [append("SET Out TO $'''open\n"), /sub\.robin:3: a text that starts with ''' is not closed/],
    [append("SET Out TO 'open\n"), /sub\.robin:3: a text that starts with ' is not closed/],
    [append('/# open\n'), /comment "\/#" is not closed/],
    [(c) => { c.sub = '# only a comment'; }, /sub\.robin: the script has no actions/],
  ]);
});

test('desktop flow: subflows and labels', (t) => {
  run(t, [
    [desk('CALL Handle', 'CALL Nope'), /the subflow "Nope" does not exist/],
    [desk('END FUNCTION\n', ''), /the subflow is not closed with END FUNCTION/],
    [desk('END FUNCTION\n', 'END FUNCTION\n# added: x\nFUNCTION handle GLOBAL\nEXIT FUNCTION\nEND FUNCTION\n'), /the subflow "handle" is defined twice/],
    [desk('FUNCTION Handle GLOBAL', 'FUNCTION Handle'), /starts with FUNCTION <name> GLOBAL/],
    [desk('LABEL Failed\n', 'LABEL Failed\nIF Index = 1 THEN\n'), /a subflow starts here, but IF of line \d+ is still open/],
    [desk('        EXIT FUNCTION\n    END\n', '        EXIT FUNCTION\n'), /IF is not closed with END/],
    [desk('GOTO Failed', 'GOTO Nope'), /the label "Nope" is not in the same subflow/],
    [desk('EXIT FUNCTION', 'GOTO Failed'), /the label "Failed" is not in the same subflow/],
    [desk('LABEL Failed\n', 'LABEL Failed\nLABEL failed\n'), /the label "failed" stands twice/],
    [desk('GOTO Failed', 'GOTO'), /GOTO needs a name/],
  ]);
});

test('desktop flow: variables, inputs, outputs and header', (t) => {
  run(t, [
    [append('SET Out TO Nope\n'), /sub\.robin:3: the variable "Nope" gets a value nowhere/],
    [append("SET Out TO $'''a %Nope.x% b'''\n"), /the variable "Nope"/],
    [(c) => { c.sub = '# f: x\nSET Other TO Source'; }, /flow "sub": the output "Out" gets no value in flows\/sub\.robin/],
    [append('SET Error TO 1\n'), /sub\.robin:3: "Error" is a word of the script language/],
    [append('SET Out TO %Source%\n'), /% stands only inside a text/],
    [append('SET Out TO "a"\n'), /not in double quotes/],
    [append("SET Out TO $'''C:\\Temp'''\n"), /A single \\ is not accepted/],
    [append("SET Out TO $'''10%'''\n"), /a % in a text has no partner/],
    ...["@@Type: 'Local'", "IMPORT 'controlRepo.appmask' AS appmask", '@SENSITIVE: []', "@INPUT X : { 'Type': 'String' }", "@OUTPUT X : { 'Type': 'String' }"].map((l) => [append(`${l}\n`), /sub\.robin:3: header lines/]),
    [desk('@Source: LastError ', ''), /the input "Source" of the flow "sub" is not given/],
    [desk('@Source: LastError', '@Source: LastError @Nope: 1'), /the flow "sub" has no input "nope"/],
    [desk('@Out=> Result', '@Nope=> Result'), /the flow "sub" has no output "nope"/],
    [desk('{{flow:sub}}', '7e711e57-da69-472e-acd6-d826dc74c775'), /FlowId has to be/],
    [desk('{{flow:sub}}', '{{flow:child}}'), /"child" is a cloud flow/],
    [desk('{{flow:sub}}', '{{flow:nope}}'), /\{\{flow:nope\}\} names no flow/],
    [append("SET Out TO $'''{{env:nope}}'''\n"), /names no environment variable/],
    [append('External.InvokeCloudConnector Connection: Source\n'), /cloud connector inside a desktop flow/],
  ]);
});

test('desktop flow: UI elements', (t) => {
  run(t, [
    [desk("['Field']", "['Other']"), /the UI element "Other" is not in the screen "Page 'Login'" of flows\/desk\.elements\.json/],
    [(c) => { c.elements.Screens = []; }, /screen "Page 'Login'" is not in/],
    [(c) => { delete c.solution.flows[2].elements; }, /is not in "elements", which solution\.json does not name/],
    [(c) => { c.elements.Screens.push(c.elements.Screens[0]); }, /the screen .* stands there twice/],
    [(c) => { c.elements.Screens[0].Controls.push({ Name: 'Field' }); }, /the element "Field" stands twice/],
    [append("UIAutomation.Click Image: imgrepo['a']\n"), /images \(imgrepo\) are not supported/],
  ]);
  run(t, [
    [(c) => { c.elements.Screens.push({ Name: 'Unused', Controls: [] }); }, /the screen "Unused" is not used/],
    [(c) => { c.elements.Screens[0].Controls.push({ Name: 'Unused' }); }, /the element "Unused" of .* is not used/],
  ], 'warnings');
});

test('warnings', (t) => {
  run(t, [
    [(c) => { delete c.solution.flows[0].description; }, /flow "main" has no description/],
    [(c) => { delete c.solution.flows[3].inputs[0].description; }, /the input "Source" has no description/],
    [(c) => { delete c.solution.environmentVariables[0].description; }, /environment variable "Site" has no description/],
    [(c) => { c.solution.connectionReferences.push({ key: 'mail', connector: 'shared_office365' }); }, /connection reference "mail" is not used/],
    [(c) => { c.solution.environmentVariables.push({ key: 'Other', type: 'text', description: 'x' }); }, /environment variable "Other" is not used/],
    [(c) => { c.solution.environmentVariables.push({ key: 'MailPassword', type: 'text', description: 'x' }); }, /"MailPassword" looks like a password, but its type/],
    [(c) => { c.solution.flows[2].inputs[1].sensitive = false; }, /"Password" looks like a password, but it is not "sensitive"/],
    [(c) => { c.solution.flows[3].inputs.push({ name: 'More', type: 'text', description: 'x', default: 'y' }); }, /the input "More" is not used/],
    [(c) => { c.solution.flows[3].sensitiveVariables = ['Gone']; }, /the sensitive variable "Gone" is not in/],
    [append('SET MyPassword TO Source\n'), /the variable "mypassword" looks like a password/],
    [append('DISABLE SET Out TO Source\n'), /sub\.robin:3: the action is disabled/],
    [append('# added: x\nFUNCTION Extra GLOBAL\nSET Out TO Source\nEND FUNCTION\n'), /the subflow "Extra" is never called/],
    [(c) => { delete c.child.actions.Work.runAfter; c.child.actions.Other = { type: 'Compose', description: 'added: x', runAfter: {} }; }, /actions\.Work: "runAfter" is missing/],
    [(c) => { c.child.actions.Work.type = 'Odd'; }, /the type "Odd" is not a known action/],
    [(c) => { c.child.triggers.manual.type = 'Odd'; inMain(c).Which.runAfter = {}; delete inMain(c).Child; inMain(c).Which.runAfter = { Check: ['Succeeded'] }; }, /the type "Odd" is not a known trigger/],
    [(c) => { c.child.actions.Work.inputs = '@toText(1)'; }, /the function "toText" is not known/],
  ], 'warnings');
});

test('passwords, keys and tokens are found and not repeated', (t) => {
  const key = 'Zx9'.repeat(15);
  const cases = [
    [(c) => { inMain(c).Desk.inputs.parameters['item/Password'] = 'Hunter2!'; }, /main\.cloud\.json, .*item\/Password: "item\/Password" has a value written out/],
    [(c) => { c.main.actions.Init.inputs.variables.push({ name: 'ApiKey', type: 'string', value: 'Hunter2!' }); }, /variables\[1\]\.value: "ApiKey" has a value written out/],
    [(c) => { c.solution.environmentVariables[0].key = 'Password'; c.solution.environmentVariables[0].default = 'Hunter2!'; }, /solution\.json, environmentVariables\[0\]\.default: "Password"/],
    [append("SET Password TO $'''Hunter2!'''\n"), /sub\.robin:3: "Password" has a value written out/],
    [append("SET Out TO { 'Password': 'Hunter2!' }\n"), /sub\.robin:3: "Password"/],
    [append("Scripting.RunPowershellScript.RunPowershellScript Script: $'''cls\n$pwd = \\'Hunter2!\\'''' ScriptOutput=> Out\n"), /sub\.robin:3: "\$pwd"/],
    [(c) => { c.files['notes.md'] = 'x\npassword = "Hunter2!"\n'; }, /notes\.md:2: "password"/],
    [(c) => { c.files['power-platform.json'] = { nested: [{ clientSecret: 'Hunter2!' }] }; }, /power-platform\.json, nested\[0\]\.clientSecret/],
    [(c) => { c.files['src/x.txt'] = 'password: "Hunter2!"'; }, /src\/x\.txt:1/],
    [input(`Server=x;Password=Hunter2!;`), /a connection string with a password/],
    [input(`Bearer ${key}`), /a bearer token/],
    [input('https://joe:Hunter2!@example.com/x'), /an address with a password/],
    [input(`https://example.com/x?sig=${key}`), /an address with a signature/],
    [input(`AccountKey=${key}`), /a storage or service key/],
    [input(`eyJ${key}.eyJ${key}.${key}`), /a signed token/],
    [input('-----BEGIN RSA PRIVATE KEY-----'), /a private key/],
    [input(`AKIA${'A1'.repeat(8)}`), /an access key of AWS/],
    [input(`ghp_${key}`), /a GitHub token/],
    [input(`xoxb-${key}`), /a Slack token/],
    [input(`sk-${key}`), /an API key/],
    [input(`AIza${'a'.repeat(35)}`), /a Google API key/],
  ];
  run(t, cases);
  for (const [change] of cases) {
    const c = clean();
    change(c);
    const { errors, warnings } = checkSolution(c.v, write(t, c));
    assert.ok(![...errors, ...warnings].some((m) => m.includes('Hunter2!') || m.includes(key)), JSON.stringify(errors));
  }
  run(t, [
    [(c) => { c.child.actions.Work.inputs = { accessToken: 'Hunter2!' }; }, /"accessToken" has a value written out/],
    [(c) => { c.child.actions.Work.inputs = 'k9XbQ2mVt7LpZr4WcYh8NsDf3GjKa6EuTq1RoPi5BvMx0Sy'; }, /a long random text/],
    [(c) => { c.child.actions.Work.inputs = 'C:\\Users\\joe\\Documents'; }, /below the folder of a Windows user/],
    [(c) => { c.files['picture.png'] = Buffer.from([1, 0, 2]); }, /picture\.png: is not a text file/],
  ], 'warnings');
});

test('mail addresses: real ones are found, made-up ones are fine', (t) => {
  run(t, [
    [input('joe.doe@gmail.com'), /One\.inputs: holds the mail address j\*\*\*@gmail\.com, which looks real/],
    [append("SET Out TO $'''joe@tenant.onmicrosoft.com'''\n"), /sub\.robin:3: holds the mail address/],
    [append('/# ask joe@gmail.com\n#/\n'), /sub\.robin: holds the mail address/],
  ]);
  run(t, [[(c) => { c.child.actions.Work.inputs = 'joe@some-company.com'; }, /If it is a real one/]], 'warnings');
});

test('what only looks like a password or an address is accepted', (t) => {
  const c = clean();
  c.child.actions.Work.inputs = {
    password: "@triggerBody()?['x']", apiKey: '', secret: '<secret>', clientSecret: '{{env:Login}}', pwd: '@{triggerBody()}', token: null,
    mail: ['a@example.com', 'b@contoso.com', 'c@mail.example.org', 'd@x.test', "x@odata.bind", '@@mention'],
    path: ['C:\\Users\\Public\\x', 'C:\\Users\\%USERNAME%\\x'],
    schema: { properties: { password: { type: 'string' } }, required: ['password'] },
    id: '7e711e57-da69-472e-acd6-d826dc74c775', hash: 'a'.repeat(64),
  };
  c.sub += "SET Out TO $'''Password: %Source%'''\nSET Out TO { 'Password': Source }\n";
  c.files['src/x.txt'] = 'password: "Hunter2!"';
  c.files[`src/${MARKER}`] = 'x';
  const { errors, warnings } = checkSolution(c.v, write(t, c));
  assert.deepStrictEqual([errors, warnings], [[], []]);
});

test('command line: exit codes and output', (t) => {
  const c = clean();
  const dir = write(t, c);
  const vFile = path.join(dir, 'x.v.json');
  fs.writeFileSync(vFile, JSON.stringify(c.v));
  const start = (...args) => spawnSync(process.execPath, [path.join(__dirname, 'check-solution.js'), ...args], { encoding: 'utf8' });
  const good = start(vFile, dir);
  assert.strictEqual(good.status, 0, good.stdout + good.stderr);
  assert.match(good.stdout, /V steps: 6 built, 0 need redesign, 0 waiting for an answer/);
  assert.match(good.stdout, /0 error\(s\), 0 warning\(s\)/);
  const bad = start(vFile, dir, '--needs-redesign', 'a, zz');
  assert.strictEqual(bad.status, 1);
  assert.match(bad.stdout, /^ERROR {2}--needs-redesign: "zz"/m);
  assert.match(start(vFile, dir, '--waiting', 'a').stdout, /^ERROR {2}--waiting: "a" is also built/m);
  assert.strictEqual(start(vFile).status, 2);
  assert.strictEqual(start(vFile, dir, '--needs-redesign').status, 2);
  assert.strictEqual(start(path.join(dir, 'none.json'), dir).status, 2);
  assert.strictEqual(start(path.join(dir, 'solution.json'), path.join(dir, 'flows')).status, 2);
});

test('a setting without a value is named, and is no warning', (t) => {
  const c = clean();
  delete c.solution.environmentVariables[0].default;
  const result = checkSolution(c.v, write(t, c));
  assert.deepStrictEqual([result.errors, result.warnings], [[], []]);
  assert.ok(result.infos.some((i) => /has no value/.test(i)), JSON.stringify(result.infos));
});

test('a secret name that only ends a text before a function is no written value', (t) => {
  const c = clean();
  c.child.actions.Work.inputs = "@concat('grant=x&client_secret=', uriComponent(parameters('Key')))";
  const { errors, warnings } = checkSolution(c.v, write(t, c));
  assert.ok(![...errors, ...warnings].some((m) => m.includes('client_secret')), JSON.stringify(errors));
});
