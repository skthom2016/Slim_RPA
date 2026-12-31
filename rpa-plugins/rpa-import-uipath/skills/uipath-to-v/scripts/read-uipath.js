#!/usr/bin/env node
// Lists everything a UiPath project contains, as JSON. Needs only Node. The project is untrusted
// input: it is read, never run, and nothing is written next to it. --extract writes only documents,
// data files, pictures and workflow sources, into a folder that is new or empty.
// Usage:
//   node read-uipath.js <package.nupkg | project.zip | project folder> [--out file.json]
//   node read-uipath.js --extract <new folder> <package.nupkg | project.zip | project folder>
//   node read-uipath.js --check <v.json> <package.nupkg | project.zip | project folder> [--out file.json]
// Exit code 0 = done, 1 = a workflow could not be read or --check found something,
// 2 = bad usage or an input that cannot be used (the reason is on stderr).
//
// Numbers: activities are counted per file in document order, the root being 1. Flow Decision,
// Flow Switch, State, Transition and Pick Branch are not activities for .NET, but Studio shows
// them with a name and they hold logic, so they are counted too, with "kind": "node".
//
// Values: { kind: "text" | "expression" | "null", text, language, type, direction, key }.
// An expression is given without its square brackets. Other kinds: "list" (items), "object" (type,
// properties), "delegate", "catch", "reference" and "node" (to), "activity" (no).

const fs = require('fs');
const path = require('path');
const zlib = require('zlib');

const LIMITS = { packageBytes: 1024 ** 3, fileBytes: 64 * 1024 ** 2, totalBytes: 512 * 1024 ** 2, entries: 50000, depth: 20000 };
const IGNORED_DIRS = new Set(['.publish', '.local', '.project', '.tmh', '.git', 'node_modules']);

class InputError extends Error {}
const words = (s) => s.trim().split(/\s+/);

// ---- names -----------------------------------------------------------------

const WF_URI = 'http://schemas.microsoft.com/netfx/2009/xaml/activities';
const X_URI = 'http://schemas.microsoft.com/winfx/2006/xaml';
const UIPATH_URI = 'http://schemas.uipath.com/workflow/activities';
const isWf = (ns) => ns === WF_URI || /^clr-namespace:System\.Activities(\.Statements|\.Expressions)?(;|$)/.test(ns);
const isExpressionNs = (ns) => /^clr-namespace:Microsoft\.(VisualBasic|CSharp)\.Activities(;|$)/.test(ns);
const isUiPath = (ns) => /^http:\/\/schemas\.uipath\.com\//.test(ns) || /^clr-namespace:UiPath\./.test(ns);
// Collections, strings and other .NET data, but no library of activities.
const isData = (ns) => /^clr-namespace:(System|Microsoft)(\.|;|$)/.test(ns) && !/^clr-namespace:[^;]*\.Activities/.test(ns);
// View state, annotations, debugger symbols: they concern the designer only.
const isDesignerNs = (ns) => /\/xaml\/activities\/(presentation|debugger)$/.test(ns) || /^clr-namespace:System\.Activities\.(Presentation|Debugger)/.test(ns);

const WF_ACTIVITIES = new Set(words(`AddToCollection Assign CancellationScope ClearCollection CompensableActivity Compensate
  Confirm Delay DoWhile DynamicActivity ExistsInCollection Flowchart ForEach If Interop InvokeAction InvokeDelegate InvokeFunc
  InvokeMethod NoPersistScope Parallel ParallelForEach Persist Pick RemoveFromCollection Rethrow Sequence StateMachine Switch
  TerminateWorkflow Throw TransactionScope TryCatch While WriteLine`));
const WF_NODES = new Set(['FlowDecision', 'FlowSwitch', 'State', 'Transition', 'PickBranch']);
const FLOW_NODES = new Set(['FlowStep', 'FlowDecision', 'FlowSwitch', 'State']);
const ARGUMENTS = { InArgument: 'In', OutArgument: 'Out', InOutArgument: 'InOut' };
const DELEGATES = new Set(['ActivityAction', 'ActivityFunc']);
const WF_VALUES = new Set(words(`Variable InArgument OutArgument InOutArgument DelegateInArgument DelegateOutArgument ActivityAction
  ActivityFunc Literal Catch AssemblyReference VisualBasicValue VisualBasicReference CSharpValue CSharpReference
  Add And AndAlso ArgumentReference ArgumentValue ArrayItemReference ArrayItemValue As Cast DelegateArgumentReference
  DelegateArgumentValue Divide Equal FieldReference FieldValue GreaterThan GreaterThanOrEqual IndexerReference LambdaReference
  LambdaValue LessThan LessThanOrEqual Multiply MultidimensionalArrayItemReference New NewArray Not NotEqual Or OrElse
  PropertyReference PropertyValue Subtract ValueTypeFieldReference ValueTypeIndexerReference ValueTypePropertyReference
  VariableReference VariableValue`));
// Places that take an activity and nothing else.
const WF_CONTENT_SLOTS = new Set(words(`Activity Sequence Parallel While DoWhile Switch Pick PickBranch FlowStep Flowchart StateMachine
  CancellationScope CompensableActivity NoPersistScope TransactionScope`));
const WF_PROPERTY_SLOTS = new Set(words(`Activity.Implementation If.Then If.Else TryCatch.Try TryCatch.Finally Switch.Default While.Body DoWhile.Body
  Sequence.Activities Parallel.Branches PickBranch.Trigger PickBranch.Action FlowStep.Action State.Entry State.Exit Transition.Trigger
  Transition.Action CancellationScope.Body CancellationScope.CancellationHandler CompensableActivity.Body
  CompensableActivity.CompensationHandler CompensableActivity.ConfirmationHandler CompensableActivity.CancellationHandler
  NoPersistScope.Body TransactionScope.Body ActivityAction.Handler ActivityFunc.Handler`));
// Property names that hold steps in most packages; an unknown element there is listed, with a warning.
const LIKELY_SLOTS = new Set(['Then', 'Else', 'Try', 'Finally', 'Body', 'Activities']);
const CONTENT_BRANCH = { ForEach: 'Body', ParallelForEach: 'Body', While: 'Body', DoWhile: 'Body', CancellationScope: 'Body',
  CompensableActivity: 'Body', NoPersistScope: 'Body', TransactionScope: 'Body', Parallel: 'Branch', Pick: 'Branch', PickBranch: 'Action',
  Switch: 'Case', FlowSwitch: 'Case', FlowStep: 'Node', Flowchart: 'Node', StateMachine: 'State' };

// UiPath elements that are settings of an activity.
const UIPATH_VALUES = new Set(words(`Target TargetAnchorable TargetApp Anchor AssignOperation FilterOperationArgument IfElseIfBlock
  Region CursorPosition ImageTarget Image BrowserNavigation LogField SortOptions VerifyExecutionOptions
  VerifyExecutionTypeIntoOptions SelectorTarget`));

const PACKAGES = {
  'UiPath.System.Activities': `AddDataColumn AddDataRow AddLogFields AddQueueItem AddTransactionItem AppendLine Break
    BuildDataTable BulkAddQueueItems ClearDataTable Comment CommentOut CompressFiles Continue CopyFile CopyFolderX CreateDirectory
    CreateFile CustomInput Delete DeleteQueueItems DownloadFileFromUrl ExtractFiles FilterDataTable ForEach ForEachFileX ForEachFolderX
    ForEachRow GenerateDataTable GetEnvironmentFolder GetEnvironmentVariable GetProcesses GetQueueItem GetQueueItems GetRobotAsset
    GetRobotCredential GetRowItem IfElseIf IfElseIfV2 InputDialog InterruptibleDoWhile InterruptibleWhile InvokeCode InvokeComMethod
    InvokePowerShell InvokeProcess InvokeVBScript InvokeWorkflowFile InvokeWorkflowInteractive IsMatch JoinDataTables KillProcess
    LogMessage LookupDataTable Matches MergeDataTable MessageBox MoveFile MultipleAssign OrchestratorHttpRequest OutputDataTable
    ParallelForEach PathExists PostponeTransactionItem RaiseAlert ReadTextFile RemoveDataColumn RemoveDataRow RemoveDuplicateRows
    RemoveLogFields Replace RetryScope RunJob SetAsset SetCredential SetEnvironmentVariable SetTransactionProgress
    SetTransactionStatus ShouldStop SortDataTable StartProcess StopJob TimeoutScope UpdateRowItem WaitForDownload WaitQueueItem
    WriteTextFile`,
  'UiPath.Excel.Activities': `AppendCsvFile AppendRange AutoFillRange CloseWorkbook CopyPasteRange CreatePivotTable CreateTable
    DeleteColumn DeleteRange ExcelApplicationCard ExcelApplicationScope ExcelAppendRange ExcelCloseWorkbook ExcelProcessScopeX
    ExcelReadCell ExcelReadRange ExcelWriteCell ExcelWriteRange ExecuteMacro FilterTable GetCellColor GetTableRange GetWorkbookSheet
    GetWorkbookSheets InsertColumn InvokeVBA ReadCell ReadCellFormula ReadColumn ReadCsvFile ReadRange ReadRow RefreshPivotTable
    SaveWorkbook SelectRange SetRangeColor SortTable WriteCell WriteCsvFile WriteRange`,
  'UiPath.UIAutomation.Activities': `ActivateElement AnchorBase AttachBrowser AttachWindow BlockUserInput BrowserScope Check Click
    ClickImage ClickOCRText ClickText CloseApplication CloseTab CloseWindow ContextAware CopySelectedText ElementAttributeChange
    ElementExists ElementScope ExtractData ExtractStructuredData FindChildren FindElement FindImage FindOCRText FindRelative
    FindRelativeElement GetActiveWindow GetAncestor GetAttribute GetFromClipboard GetFullText GetOCRText GetPassword GetPosition GetText
    GetValue GetVisibleText GetWindowPosition GoBack GoForward GoHome GoogleOCR HideWindow Highlight HotkeyTrigger Hover HoverImage
    HoverOCRText HoverText ImageExists ImageFound InjectJsScript LoadImage MaximizeWindow MinimizeWindow MonitorEvents MoveWindow
    NavigateTo OnElementAppear OnElementVanish OnImageAppear OnImageVanish OpenApplication OpenBrowser RefreshBrowser RestoreWindow
    SaveImage SelectItem SelectMultipleItems SendHotkey SetClippingRegion SetFocus SetText SetToClipboard SetWebAttribute ShowWindow
    TakeScreenshot TextExists TypeInto TypeSecureText UiElementExists WaitAttribute WaitElementVanish WaitImageVanish WaitUiElementVanish
    WindowScope`,
  'UiPath.Mail.Activities': `DeleteOutlookMailMessage GetExchangeMailMessages GetIMAPMailMessages GetMail GetOutlookMailMessages
    GetPOP3MailMessages MoveIMAPMessageToFolder MoveMessageToFolder MoveOutlookMessage ReplyToOutlookMailMessage SaveMail
    SaveMailAttachments SendCalendarInvite SendExchangeMail SendMail SendOutlookMail SetOutlookMailCategories`,
  'UiPath.WebAPI.Activities': 'DeserializeJson DeserializeJsonArray DeserializeXml ExecuteXPath GetNodes GetXMLNodeAttributes HttpClient SoapClient',
  'UiPath.Database.Activities': 'BulkInsert BulkUpdate DatabaseConnect DatabaseDisconnect ExecuteNonQuery ExecuteQuery InsertDataTable',
  'UiPath.PDF.Activities': 'ExportPDFPageAsImage ExtractImagesFromPDF ExtractPDFPageRange GetPDFPageCount JoinPDF ManagePDFPassword ReadPDFText ReadPDFWithOCR ReadXPSText',
  'UiPath.Word.Activities': 'WordAddPicture WordAppendText WordApplicationScope WordExportToPdf WordReadText WordReplaceText WordSetBookmarkContent',
};
const PACKAGE_OF = new Map(Object.entries(PACKAGES).flatMap(([p, names]) => words(names).map((n) => [n, p])));

function packageOf(el) {
  if (isWf(el.ns)) return 'System.Activities';
  const assembly = el.ns.match(/;assembly=([^;]+)$/)?.[1];
  if (assembly) return assembly;
  if (el.ns === UIPATH_URI) return PACKAGE_OF.get(el.local) || null;
  if (el.ns === `${UIPATH_URI}/uix`) return 'UiPath.UIAutomation.Activities';
  return null;
}

// ---- XML -------------------------------------------------------------------

function decodeText(buf) {
  if (buf[0] === 0xff && buf[1] === 0xfe) return new TextDecoder('utf-16le').decode(buf);
  if (buf[0] === 0xfe && buf[1] === 0xff) return new TextDecoder('utf-16be').decode(buf);
  if (buf.length > 1 && buf[0] !== 0 && buf[1] === 0) return new TextDecoder('utf-16le').decode(buf);
  if (buf.length > 1 && buf[0] === 0 && buf[1] !== 0) return new TextDecoder('utf-16be').decode(buf);
  const label = buf.subarray(0, 200).toString('latin1').match(/^<\?xml[^>]*encoding=["']([\w.-]+)["']/)?.[1] || 'utf-8';
  let decoder;
  // A file that names UTF-16 but has one byte per character is UTF-8 in practice.
  try { decoder = new TextDecoder(/^utf-?16/i.test(label) ? 'utf-8' : label, { fatal: true }); } catch { throw new Error(`unknown text encoding "${label}"`); }
  try { return decoder.decode(buf); } catch { throw new Error(`the text is not valid ${label}`); }
}

const ENTITIES = { lt: '<', gt: '>', amp: '&', quot: '"', apos: "'" };
function unescapeXml(s, fail) {
  return s.includes('&') ? s.replace(/&([^;&\s]*);?/g, (all, name) => {
    if (all.endsWith(';')) {
      if (Object.hasOwn(ENTITIES, name)) return ENTITIES[name];
      const n = /^#x[0-9a-f]+$/i.test(name) ? parseInt(name.slice(2), 16) : /^#\d+$/.test(name) ? parseInt(name.slice(1), 10) : -1;
      if (n > 0 && n <= 0x10ffff) return String.fromCodePoint(n);
    }
    return fail(`unknown entity "${all}"`);
  }) : s;
}

// Returns the root element: { local, prefix, ns, attrs: [{ local, prefix, ns, value }], kids, at }.
// kids holds elements and strings. Comments and processing instructions are left out.
function parseXml(source) {
  const src = source.replace(/^\ufeff/, '').replace(/\r\n?/g, '\n');
  let at = 0, root = null;
  const fail = (why, pos = at) => { throw new Error(`not valid XML at line ${lineAt(pos)}: ${why}`); };
  const breaks = [];
  for (let i = src.indexOf('\n'); i >= 0; i = src.indexOf('\n', i + 1)) breaks.push(i);
  const lineAt = (pos) => {
    let lo = 0, hi = breaks.length;
    while (lo < hi) { const mid = (lo + hi) >> 1; if (breaks[mid] < pos) lo = mid + 1; else hi = mid; }
    return lo + 1;
  };
  const until = (mark, from, what) => { const i = src.indexOf(mark, from); if (i < 0) fail(`${what} is not closed`); return i; };
  const open = [];
  const text = (s) => {
    if (open.length) open[open.length - 1].kids.push(s);
    else if (s.trim()) fail('text outside the root element');
  };
  const tagName = /[^\s\/>=<"']+/y, attribute = /\s+([^\s\/>=<"']+)\s*=\s*(?:"([^"<]*)"|'([^'<]*)')/y, tagEnd = /\s*(\/?)>/y;
  while (at < src.length) {
    const lt = src.indexOf('<', at);
    if (lt !== at) { text(unescapeXml(src.slice(at, lt < 0 ? src.length : lt), fail)); if (lt < 0) break; at = lt; }
    if (src.startsWith('<!--', at)) { at = until('-->', at + 4, 'a comment') + 3; continue; }
    if (src.startsWith('<![CDATA[', at)) { const end = until(']]>', at, 'a CDATA section'); text(src.slice(at + 9, end)); at = end + 3; continue; }
    if (src.startsWith('<?', at)) { at = until('?>', at, 'a processing instruction') + 2; continue; }
    if (src.startsWith('<!', at)) fail('a document type declaration is not accepted');
    if (src[at + 1] === '/') {
      const end = until('>', at, 'an end tag'), name = src.slice(at + 2, end).trim(), el = open.pop();
      if (!el || el.name !== name) fail(`end tag "${name}" does not match ${el ? `"${el.name}"` : 'anything'}`);
      at = end + 1;
      continue;
    }
    const start = at;
    tagName.lastIndex = at + 1;
    const name = tagName.exec(src)?.[0];
    if (!name) fail('a tag has no name');
    at = tagName.lastIndex;
    const parent = open[open.length - 1];
    if (!parent && root) fail('more than one root element');
    let scope = parent ? parent.scope : { xml: 'xml', '': '' };
    const raw = [];
    for (;;) {
      attribute.lastIndex = at;
      const m = attribute.exec(src);
      if (!m) break;
      at = attribute.lastIndex;
      const value = unescapeXml((m[2] ?? m[3]).replace(/[\n\t]/g, ' '), fail);
      if (m[1] === 'xmlns' || m[1].startsWith('xmlns:')) {
        if (!parent || scope === parent.scope) scope = Object.assign(Object.create(null), scope);
        scope[m[1].slice(6)] = value;
      } else raw.push([m[1], value]);
    }
    tagEnd.lastIndex = at;
    const end = tagEnd.exec(src);
    if (!end) fail(`the tag "${name}" is not written correctly`);
    at = tagEnd.lastIndex;
    const split = (qname, isAttr) => {
      const i = qname.indexOf(':'), prefix = i < 0 ? '' : qname.slice(0, i);
      if (!(prefix in scope)) fail(`the prefix "${prefix}" is not declared`, start);
      return { local: qname.slice(i + 1), prefix, ns: isAttr && !prefix ? '' : scope[prefix] };
    };
    const el = { name, ...split(name), scope, kids: [], at: start, attrs: raw.map(([n, value]) => ({ ...split(n, true), value })) };
    if (new Set(raw.map(([n]) => n)).size !== raw.length) fail(`an attribute of "${name}" is written twice`, start);
    const space = el.attrs.find((a) => a.prefix === 'xml' && a.local === 'space');
    el.preserve = space ? space.value === 'preserve' : !!parent?.preserve;
    if (parent) parent.kids.push(el); else root = el;
    if (!end[1]) open.push(el);
    if (open.length > LIMITS.depth) fail(`elements are nested more than ${LIMITS.depth} deep`);
  }
  if (open.length) fail(`"${open[open.length - 1].name}" is not closed`, open[open.length - 1].at);
  if (!root) fail('no element found');
  root.lineAt = lineAt;
  return root;
}

const elements = (el) => el.kids.filter((k) => typeof k !== 'string');
const attrOf = (el, local, ns = '') => el.attrs.find((a) => a.local === local && a.ns === ns)?.value;
function textOf(el) {
  const s = el.kids.filter((k) => typeof k === 'string').join('');
  return el.preserve ? s : s.trim();
}

// ---- workflows -------------------------------------------------------------

const isProperty = (el) => el.local.includes('.');
const propertyName = (local) => local.slice(local.lastIndexOf('.') + 1);
const isDesigner = (x) => isDesignerNs(x.ns) || /^(TextExpression|VisualBasic)\./.test(x.local);
const isKey = (el) => el.ns === X_URI && el.local === 'Key';
const typeArguments = (el) => attrOf(el, 'TypeArguments', X_URI);

// An attached property such as WorkflowViewState.IdRef, written as an attribute or as a child element.
function attached(el, local) {
  const a = el.attrs.find((x) => x.local === local);
  if (a) return a.value;
  const child = elements(el).find((x) => x.local === local);
  return child && textOf(child);
}

// Decides what an element is, from the surest sign to the weakest. slot says what its place takes:
// "yes" = only an activity can stand here, "likely", or "no" = nothing is known about the place.
function classify(el, slot) {
  if (el.ns === X_URI) return { cls: 'value' };
  if (isWf(el.ns) || isExpressionNs(el.ns)) {
    if (WF_ACTIVITIES.has(el.local)) return { cls: 'activity' };
    if (WF_NODES.has(el.local)) return { cls: 'node' };
    if (el.local === 'FlowStep') return { cls: 'step' };
    if (WF_VALUES.has(el.local)) return { cls: 'value' };
  }
  if (isUiPath(el.ns) && UIPATH_VALUES.has(el.local)) return { cls: 'value' };
  if (isData(el.ns)) return { cls: 'value' };
  // Studio gives every activity an IdRef, and the designer gives it a size.
  if (attached(el, 'WorkflowViewState.IdRef') !== undefined || attached(el, 'VirtualizedContainerService.HintSize') !== undefined) return { cls: 'activity' };
  if (el.ns === UIPATH_URI && PACKAGE_OF.has(el.local)) return { cls: 'activity' };
  if (slot === 'yes') return { cls: 'activity' };
  if (attrOf(el, 'DisplayName') !== undefined) return { cls: 'activity', doubt: 'it has a DisplayName but no IdRef' };
  if (slot === 'likely') return { cls: 'activity', doubt: 'only its place suggests it' };
  return { cls: 'value', doubt: 'it has no sign of being an activity' };
}

function propertySlot(owner, name) {
  if (isWf(owner.ns)) return WF_PROPERTY_SLOTS.has(`${owner.local}.${name}`) ? 'yes' : 'no';
  return LIKELY_SLOTS.has(name) ? 'likely' : 'no';
}
function contentSlot(el, slot) {
  if (isWf(el.ns)) return WF_CONTENT_SLOTS.has(el.local) || DELEGATES.has(el.local) ? 'yes' : 'no';
  if (isData(el.ns)) return /(^|:)Activity$/.test(typeArguments(el) || '') ? 'yes' : slot;
  return el.cls === 'activity' ? 'likely' : 'no';
}

function readWorkflow(source, language) {
  const xml = parseXml(source);
  const wf = { class: attrOf(xml, 'Class', X_URI) || null, activityCount: 0, arguments: [], variables: [], root: null, imports: [], warnings: [] };
  if (/\/winfx\/2006\/xaml\/presentation$/.test(xml.ns)) return { notWorkflow: `a window or style file (root element ${xml.name})` };
  wf.namespaces = { ...xml.scope };
  delete wf.namespaces.xml;
  if (!wf.namespaces['']) delete wf.namespaces[''];

  const isActivityRoot = /^Activity(Builder)?$/.test(xml.local);
  const doubts = new Map(), numbered = [];
  numberElements();
  for (const { what, el, lines } of doubts.values()) {
    wf.warnings.push(`line ${lines.slice(0, 5).join(', ')}${lines.length > 5 ? ` and ${lines.length - 5} more` : ''}: ${el.name}: ${el.doubt}; ${what}`);
  }

  let roots = [];
  if (isActivityRoot) {
    readArguments();
    roots = elements(xml).filter((k) => !isProperty(k) && k.no).concat(elements(xml).filter((k) => /\.Implementation$/.test(k.local)).flatMap(elements).filter((k) => k.no));
    const other = elements(xml).filter((k) => !isProperty(k) && !k.no && k.ns !== X_URI && !isDesigner(k));
    for (const k of other) wf.warnings.push(`line ${xml.lineAt(k.at)}: ${k.name} under the root is not an activity and is not listed`);
  } else if (xml.no) {
    roots = [xml];
    wf.warnings.push(`the root element is ${xml.name}, not Activity`);
  } else throw new Error(`the root element is "${xml.name}", not a workflow`);
  const built = roots.map((el) => buildActivity(el, { flow: null, path: [] }));
  wf.root = built[0] || null;
  // Whatever was numbered but not reached from the root is still listed.
  const reached = new Set(built.flatMap(flatten).map((a) => a.no));
  const apart = numbered.filter((el) => !reached.has(el.no));
  for (const el of apart) {
    if (reached.has(el.no)) continue;
    const a = buildActivity(el, { flow: null, path: [] });
    flatten(a).forEach((x) => reached.add(x.no));
    built.push(a);
    wf.warnings.push(`line ${a.line}: ${el.name} stands where no step is expected`);
  }
  if (built.length > 1) { wf.extraRoots = built.slice(1); wf.warnings.push(`${built.length} activities stand outside each other at the top; all but the first are in extraRoots`); }
  if (!built.length) wf.warnings.push('the workflow is empty');
  return wf;

  // Classifies and numbers every element before anything is built. It keeps its own stack, because
  // Studio nests each flowchart node inside the one before it.
  function numberElements() {
    const stack = [{ el: xml, slot: 'yes', root: true }];
    let order = 0;
    while (stack.length) {
      const { el, slot, owner, root } = stack.pop();
      el.order = ++order;
      let next;
      if (isDesigner(el) || isKey(el) || (el.ns === X_URI && el.local === 'Members')) { el.cls = 'skip'; continue; }
      if (isProperty(el)) {
        el.cls = 'property';
        next = owner ? propertySlot(owner, propertyName(el.local)) : 'no';
      } else if (root && isActivityRoot) {
        el.cls = 'root';
        next = 'yes';
      } else {
        Object.assign(el, classify(el, slot));
        if (el.cls === 'activity' || el.cls === 'node') { el.no = ++wf.activityCount; numbered.push(el); }
        if (el.doubt) {
          const what = el.no ? 'listed as an activity' : 'kept as a property value', id = `${el.ns} ${el.local} ${el.doubt}`;
          if (!doubts.has(id)) doubts.set(id, { what, el, lines: [] });
          doubts.get(id).lines.push(xml.lineAt(el.at));
        }
        next = contentSlot(el, slot);
      }
      const kids = elements(el);
      for (let i = kids.length - 1; i >= 0; i--) stack.push({ el: kids[i], slot: next, owner: el.cls === 'property' ? owner : el });
    }
  }

  function readArguments() {
    const known = new Map();
    for (const p of elements(xml).filter((k) => k.ns === X_URI && k.local === 'Members').flatMap(elements)) {
      const written = attrOf(p, 'Type') || '', m = written.match(/^(?:\w+:)?(In|Out|InOut)Argument\((.*)\)$/s);
      const arg = { name: attrOf(p, 'Name') || null, direction: m ? m[1] : 'Property', type: m ? m[2] : written };
      const note = attached(p, 'Annotation.AnnotationText');
      if (note) arg.annotation = note;
      const marks = elements(p).filter((k) => k.local === 'Property.Attributes').flatMap(elements).map((k) => k.local);
      if (marks.length) arg.attributes = marks;
      known.set(arg.name, arg);
      wf.arguments.push(arg);
    }
    // A default is written on the root as Class.argument, as an attribute or a child element.
    for (const a of xml.attrs) {
      if (isDesigner(a) || !a.local.includes('.')) continue;
      const arg = known.get(propertyName(a.local));
      if (arg) arg.default = classifyText(a.value, true);
      else wf.warnings.push(`the root attribute ${a.local} belongs to no argument`);
    }
    for (const el of elements(xml)) {
      if (el.local === 'TextExpression.NamespacesForImplementation') wf.imports = elements(el).flatMap(elements).map(textOf);
      if (!isProperty(el) || el.cls === 'skip' || /\.Implementation$/.test(el.local)) continue;
      const arg = known.get(propertyName(el.local));
      if (arg) arg.default = propertyValue(el, { flow: null, path: [], owner: { no: null, children: [] } });
      else wf.warnings.push(`line ${xml.lineAt(el.at)}: ${el.name} on the root is not listed`);
    }
  }

  // An attribute can hold a markup extension such as {x:Null}; element text cannot.
  function classifyText(s, isAttribute) {
    if (isAttribute && s[0] === '{') {
      if (s.startsWith('{}')) return { kind: 'text', text: s.slice(2) };
      const m = s.match(/^\{\s*(?:\w+:)?(\w+)\s*(.*?)\s*\}$/s);
      if (m?.[1] === 'Null') return { kind: 'null' };
      if (m?.[1] === 'Reference') return { kind: 'reference', to: m[2] };
      return { kind: 'text', text: s, markup: true };
    }
    if (s.length > 2 && s[0] === '[' && s.endsWith(']')) return { kind: 'expression', text: s.slice(1, -1), language };
    // A leading % keeps literal text in brackets from being read as an expression.
    if (/^%+\[.*\]$/s.test(s)) return { kind: 'text', text: s.slice(1) };
    return { kind: 'text', text: s };
  }

  function keyOf(el) {
    const written = attrOf(el, 'Key', X_URI) ?? (elements(el).some(isKey) ? textOf(elements(el).find(isKey)) : undefined);
    return written !== undefined && /^\{\s*\w+:Null\s*\}$/.test(written) ? null : written;
  }
  function nodeId(el) { return attrOf(el, 'Name', X_URI) || `node-${el.order}`; }

  function propertyValue(el, ctx) {
    const kids = elements(el).filter((k) => k.cls !== 'skip');
    if (!kids.length) { const t = textOf(el); return t === '' ? { kind: 'null' } : classifyText(t, false); }
    return listOf(kids.map((k) => valueOf(k, ctx)), textOf(el));
  }
  function listOf(items, text) {
    if (text) items.push(classifyText(text, false));
    return items.length === 1 && items[0].key === undefined ? items[0] : { kind: 'list', items };
  }

  function valueOf(el, ctx) {
    const key = keyOf(el);
    const inner = key !== undefined && ctx.branch === 'Case' ? { ...ctx, key } : ctx;
    const v = plainValue(el, inner);
    return key === undefined ? v : { key, ...v };
  }

  function plainValue(el, ctx) {
    if (ctx.flow && FLOW_NODES.has(el.local) && (el.cls === 'node' || el.cls === 'step')) {
      ctx.flow.waiting.push(el);
      return { kind: 'node', to: nodeId(el) };
    }
    if (el.no) {
      ctx.owner.children.push(buildActivity(el, ctx));
      return { kind: 'activity', no: el.no };
    }
    const type = typeArguments(el), kids = elements(el).filter((k) => k.cls !== 'skip');
    if (el.ns === X_URI) {
      if (el.local === 'Null') return { kind: 'null' };
      if (el.local === 'Reference') return { kind: 'reference', to: textOf(el) || attrOf(el, 'Name') || '' };
      if (!kids.length) return { kind: 'text', text: textOf(el), type: el.name };
    }
    if (isWf(el.ns) || isExpressionNs(el.ns)) {
      if (el.local === 'Variable') { readVariable(el, type, ctx); return { kind: 'variable' }; }
      if (el.local in ARGUMENTS) {
        const v = kids.length ? listOf(kids.map((k) => valueOf(k, ctx)), textOf(el)) : textOf(el) === '' ? { kind: 'null' } : classifyText(textOf(el), false);
        return { ...v, ...(type && { type }), direction: ARGUMENTS[el.local] };
      }
      if (el.local === 'Literal' && !kids.length) {
        const value = attrOf(el, 'Value');
        const v = value === undefined ? { kind: 'text', text: textOf(el) } : value[0] === '{' ? classifyText(value, true) : { kind: 'text', text: value };
        return { ...v, ...(type && { type }) };
      }
      const m = el.local.match(/^(VisualBasic|CSharp)(Value|Reference)$/);
      if (m) return { kind: 'expression', text: attrOf(el, 'ExpressionText') ?? textOf(el), language: m[1] === 'CSharp' ? 'csharp' : 'vbnet', ...(type && { type }) };
      if (el.local in { DelegateInArgument: 1, DelegateOutArgument: 1 }) {
        return { kind: 'item', name: attrOf(el, 'Name') || null, type: type || null, direction: el.local === 'DelegateInArgument' ? 'In' : 'Out' };
      }
      if (DELEGATES.has(el.local)) return delegateValue(el, { ...ctx, branch: ctx.branch || 'Body' });
      if (el.local === 'Catch') {
        const v = readMembers(el, { ...ctx, exceptionType: type }, 'Catch', true).properties;
        return { kind: 'catch', exceptionType: type || null, content: v };
      }
    }
    if (isData(el.ns) || el.ns === X_URI) {
      if (!kids.length && !el.attrs.some((a) => a.ns === '')) return kids.length || textOf(el) ? { kind: 'text', text: textOf(el), type: el.name } : { kind: 'list', items: [], type: el.name };
      if (kids.every((k) => !isProperty(k)) && !el.attrs.some((a) => a.ns === '' && a.local !== 'Capacity')) return { kind: 'list', items: kids.map((k) => valueOf(k, ctx)) };
    }
    const members = readMembers(el, { ...ctx, path: [...ctx.path, el.local], nested: true });
    return { kind: 'object', type: el.local, ...(isWf(el.ns) ? {} : { namespace: el.ns }), ...(type && { typeArguments: type }),
      ...(members.displayName != null && { displayName: members.displayName }), properties: members.properties };
  }

  function delegateValue(el, ctx) {
    const v = { kind: 'delegate', items: [], body: [] };
    for (const k of elements(el)) {
      if (k.cls === 'skip') continue;
      if (!isProperty(k)) v.body.push(valueOf(k, ctx));
      else for (const x of elements(k)) if (x.cls !== 'skip') (/\.(Argument\d*|Result)$/.test(k.local) ? v.items : v.body).push(valueOf(x, ctx));
    }
    return v;
  }

  function readVariable(el, type, ctx) {
    const v = { name: attrOf(el, 'Name') || null, type: type || null, scope: ctx.owner.no };
    const written = attrOf(el, 'Default'), child = elements(el).find((k) => k.local === 'Variable.Default');
    if (written !== undefined) v.default = classifyText(written, true);
    else if (child) v.default = propertyValue(child, { ...ctx, branch: 'Default' });
    const modifiers = attrOf(el, 'Modifiers'), note = attached(el, 'Annotation.AnnotationText');
    if (modifiers) v.modifiers = modifiers;
    if (note) v.annotation = note;
    wf.variables.push(v);
  }

  // The attributes, property elements and content of an object. Activities found on the way are
  // added to ctx.owner.children, and the value then holds their number only.
  function readMembers(el, ctx, contentBranch = CONTENT_BRANCH[isWf(el.ns) ? el.local : ''] || null, keepBranch = false) {
    const out = { displayName: null, properties: {} };
    const set = (name, value) => {
      let n = name;
      for (let i = 2; Object.hasOwn(out.properties, n); i++) n = `${name} (${i})`;
      Object.defineProperty(out.properties, n, { value, enumerable: true, configurable: true, writable: true });
    };
    for (const a of el.attrs) {
      if (isDesigner(a) || a.ns === X_URI || a.prefix === 'xml' || a.ns.includes('/markup-compatibility/')) continue;
      if (a.local === 'DisplayName') out.displayName = a.value;
      else set(a.local, classifyText(a.value, true));
    }
    const content = [];
    for (const k of elements(el)) {
      if (k.cls === 'skip') continue;
      if (!isProperty(k)) { content.push(valueOf(k, { ...ctx, branch: contentBranch || (ctx.nested ? ctx.branch : null) })); continue; }
      const name = k.local.startsWith(`${el.local}.`) ? propertyName(k.local) : k.local;
      if (name === 'DisplayName') { out.displayName = textOf(k); continue; }
      const branch = keepBranch ? contentBranch : name === 'Transitions' ? 'Transition' : name;
      const value = propertyValue(k, { ...ctx, branch, path: [...ctx.path, name] });
      if (value.kind === 'variable' || (value.kind === 'list' && value.items.length && value.items.every((v) => v.kind === 'variable'))) continue;
      set(name, value);
    }
    const text = textOf(el);
    if (text) content.push(classifyText(text, false));
    const kept = content.filter((v) => v.kind !== 'variable');
    if (kept.length) set('(content)', kept.length === 1 && kept[0].key === undefined ? kept[0] : { kind: 'list', items: kept });
    return out;
  }

  function buildActivity(el, ctx) {
    const activity = { no: el.no, kind: el.cls, type: el.local, namespace: el.ns, package: packageOf(el), displayName: null, idRef: attached(el, 'WorkflowViewState.IdRef') ?? null, line: xml.lineAt(el.at) };
    const note = attached(el, 'Annotation.AnnotationText');
    if (typeArguments(el)) activity.typeArguments = typeArguments(el);
    if (note) activity.annotation = note;
    if (el.doubt) activity.unsure = el.doubt;
    if (ctx.branch) activity.branch = ctx.branch;
    if (ctx.key !== undefined) activity.branchKey = ctx.key;
    if (ctx.exceptionType) activity.exceptionType = ctx.exceptionType;
    if (ctx.nested) activity.path = ctx.path.join('/');
    if (ctx.node) activity.node = ctx.node;
    if (ctx.disabled) activity.disabled = true;
    activity.children = [];

    const isChart = isWf(el.ns) && el.local === 'Flowchart', isMachine = isWf(el.ns) && el.local === 'StateMachine';
    const flow = isChart || isMachine ? { waiting: [], nodes: [], transitions: [] } : el.cls === 'node' ? ctx.flow : null;
    const id = nodeId(el);
    const inner = { owner: activity, flow, path: [], from: el.local === 'State' ? id : ctx.from, disabled: ctx.disabled || (el.local === 'CommentOut' && isUiPath(el.ns)) };
    const { displayName, properties } = readMembers(el, inner);
    activity.displayName = displayName;

    if (el.cls === 'node' && flow) describeNode(el, id, properties, activity, flow, ctx);
    if (isChart || isMachine) {
      for (let k = flow.waiting.shift(); k; k = flow.waiting.shift()) {
        const common = { owner: activity, flow, path: [], branch: isChart ? 'Node' : 'State', disabled: inner.disabled };
        if (k.cls === 'node') activity.children.push(buildActivity(k, common));
        else {
          const step = readMembers(k, { ...common, node: nodeId(k) }), p = step.properties;
          const node = { id: nodeId(k), type: 'FlowStep', order: k.order, action: numberIn(p.Action || p['(content)']), next: target(p.Next) };
          if (attached(k, 'Annotation.AnnotationText')) node.annotation = attached(k, 'Annotation.AnnotationText');
          for (const name of ['Action', '(content)', 'Next']) delete p[name];
          if (Object.keys(p).length) node.properties = p;
          flow.nodes.push(node);
        }
      }
      finishFlow(activity, properties, flow, isChart);
    }
    activity.children.sort((a, b) => a.no - b.no);
    const branches = [];
    activity.properties = {};
    for (const [name, value] of Object.entries(properties)) {
      const label = name === '(content)' ? (isWf(el.ns) ? CONTENT_BRANCH[el.local] : 'Body') : name;
      const found = branchesOf(value, label);
      if (label) branches.push(...found.list);
      if (!found.pure) activity.properties[name] = value;
    }
    if (branches.length) activity.branches = branches;
    return activity;
  }

  function numberIn(v) { return v?.kind === 'activity' ? v.no : undefined; }
  function target(v) { return v?.kind === 'node' || v?.kind === 'reference' ? v.to : undefined; }

  function describeNode(el, id, p, activity, flow, ctx) {
    const node = { id, no: activity.no, type: el.local, order: el.order };
    if (el.local === 'FlowDecision') Object.assign(node, { true: target(p.True), false: target(p.False) });
    else if (el.local === 'FlowSwitch') {
      const content = p['(content)'], items = [content?.kind === 'list' ? content.items : content, p.Cases?.kind === 'list' ? p.Cases.items : p.Cases].flat().filter(Boolean);
      Object.assign(node, { default: target(p.Default), cases: items.map((c) => ({ key: c.key, to: target(c) })) });
    } else if (el.local === 'State') {
      Object.assign(node, { displayName: activity.displayName, final: /^true$/i.test(p.IsFinal?.text || ''), entry: numberIn(p.Entry), exit: numberIn(p.Exit) });
    } else if (el.local === 'Transition') {
      flow.transitions.push({ no: activity.no, displayName: activity.displayName, from: ctx.from, to: target(p.To), condition: p.Condition, trigger: numberIn(p.Trigger), action: numberIn(p.Action) });
      return;
    } else return;
    flow.nodes.push(node);
  }

  function finishFlow(activity, properties, flow, isChart) {
    const start = target(properties[isChart ? 'StartNode' : 'InitialState']) ?? null;
    const nodes = flow.nodes.sort((a, b) => a.order - b.order).map(({ order, ...n }) => n);
    const ids = new Set(nodes.map((n) => n.id));
    const links = [start, ...nodes.flatMap((n) => [n.next, n.true, n.false, n.default, ...(n.cases || []).map((c) => c.to)]), ...flow.transitions.map((t) => t.to)];
    for (const to of new Set(links)) if (to != null && !ids.has(to)) wf.warnings.push(`line ${activity.line}: ${activity.type} has a link to "${to}", which is not in it`);
    if (!start && nodes.length) wf.warnings.push(`line ${activity.line}: ${activity.type} names no first ${isChart ? 'node' : 'state'}`);
    if (isChart) activity.flowchart = { start, nodes };
    else activity.stateMachine = { initial: start, states: nodes, transitions: flow.transitions.sort((a, b) => a.no - b.no) };
    for (const name of [isChart ? 'StartNode' : 'InitialState', '(content)', isChart ? 'Nodes' : 'States']) {
      const v = properties[name], items = v?.kind === 'list' ? v.items : v ? [v] : [];
      if (items.every((x) => target(x) !== undefined)) delete properties[name];
    }
  }

  // The branches a property holds. pure = it holds nothing but activities, so the number of each
  // under "branches" and the activities under "children" say everything about it.
  function branchesOf(v, name) {
    const one = (extra, activities, pure) => ({ list: [{ name, ...(v.key !== undefined && { key: v.key }), ...extra, activities }], pure });
    if (v.kind === 'activity') return one({}, [v.no], true);
    if (v.kind === 'delegate') return one(v.items.length ? { items: v.items.map(({ kind, ...i }) => i) } : {}, v.body.map(numberIn).filter(Boolean), v.body.every((b) => b.kind === 'activity'));
    if (v.kind === 'catch') {
      const parts = Object.values(v.content).map((c) => branchesOf(c, 'Catch'));
      const items = parts.flatMap((p) => p.list.flatMap((b) => b.items || []));
      return { list: [{ name: 'Catch', exceptionType: v.exceptionType, ...(items.length && { items }), activities: parts.flatMap((p) => p.list.flatMap((b) => b.activities)) }], pure: parts.every((p) => p.pure) };
    }
    if (v.kind === 'list' && v.items.length) {
      const parts = v.items.map((i) => branchesOf(i, name));
      return { list: parts.flatMap((p) => p.list), pure: parts.every((p) => p.pure) };
    }
    if (name === 'Case' && v.key !== undefined) return one({}, [], v.kind === 'null');
    return { list: [], pure: false };
  }
}

// ---- where the files come from ---------------------------------------------

// Both return { files: [{ name, size }], ignored: [{ file, reason }], read(name) }.

function safeName(raw) {
  const name = raw.replace(/\\/g, '/');
  if (name.startsWith('/') || /^[a-z]:/i.test(name) || name.includes('\0') || name.split('/').includes('..')) return null;
  return name.split('/').filter((p) => p !== '.' && p !== '').join('/');
}

function budget() {
  let total = 0;
  return (name, size) => {
    if (size > LIMITS.fileBytes) throw new InputError(`"${name}" is too large to read: ${size} bytes, the limit is ${LIMITS.fileBytes}.`);
    total += size;
    if (total > LIMITS.totalBytes) throw new InputError(`The files to read are too large together: the limit is ${LIMITS.totalBytes} bytes.`);
  };
}

const CRC_TABLE = Int32Array.from({ length: 256 }, (_, n) => { for (let k = 0; k < 8; k++) n = n & 1 ? (n >>> 1) ^ 0xedb88320 : n >>> 1; return n; });
function crc32(buf) {
  let c = -1;
  for (let i = 0; i < buf.length; i++) c = CRC_TABLE[(c ^ buf[i]) & 255] ^ (c >>> 8);
  return ~c >>> 0;
}

function openZip(file) {
  const size = fs.statSync(file).size;
  if (size > LIMITS.packageBytes) throw new InputError(`The package is too large: ${size} bytes, the limit is ${LIMITS.packageBytes}.`);
  const buf = fs.readFileSync(file);
  const broken = (why) => new InputError(`Not a readable zip or .nupkg file: ${why}.`);
  try {
    return listZip();
  } catch (e) {
    if (e instanceof RangeError) throw broken('it is cut short or damaged');
    throw e;
  }

  function listZip() {
    const big = (at) => { const n = buf.readBigUInt64LE(at); if (n > BigInt(buf.length) * 1100n + 65536n) throw broken('a size or position in it is impossible'); return Number(n); };
    let end = buf.length - 22;
    for (const stop = Math.max(0, buf.length - 65557); end >= stop && buf.readUInt32LE(end) !== 0x06054b50; end--);
    if (end < 0 || buf.length < 22 || buf.readUInt32LE(end) !== 0x06054b50) throw broken('its table of contents is missing');
    let count = buf.readUInt16LE(end + 10), at = buf.readUInt32LE(end + 16);
    if ((count === 0xffff || at === 0xffffffff) && end >= 20 && buf.readUInt32LE(end - 20) === 0x07064b50) {
      const end64 = big(end - 12);
      if (buf.readUInt32LE(end64) !== 0x06064b50) throw broken('its table of contents is damaged');
      count = big(end64 + 32); at = big(end64 + 48);
    }
    if (count > LIMITS.entries) throw new InputError(`The package holds ${count} files; the limit is ${LIMITS.entries}.`);
    const raw = [];
    for (let i = 0; i < count; i++) {
      if (buf.readUInt32LE(at) !== 0x02014b50) throw broken('its table of contents is damaged');
      const nameLength = buf.readUInt16LE(at + 28), extraLength = buf.readUInt16LE(at + 30);
      const e = { flags: buf.readUInt16LE(at + 8), method: buf.readUInt16LE(at + 10), crc: buf.readUInt32LE(at + 16), packed: buf.readUInt32LE(at + 20), size: buf.readUInt32LE(at + 24), at: buf.readUInt32LE(at + 42) };
      if (at + 46 + nameLength + extraLength > buf.length) throw broken('it is cut short or damaged');
      e.name = buf.toString('utf8', at + 46, at + 46 + nameLength);
      for (let x = at + 46 + nameLength, stop = x + extraLength; x + 4 <= stop;) {
        const id = buf.readUInt16LE(x), length = buf.readUInt16LE(x + 2);
        let p = x + 4;
        if (id === 1) for (const field of ['size', 'packed', 'at']) if (e[field] === 0xffffffff && p + 8 <= x + 4 + length) { e[field] = big(p); p += 8; }
        x += 4 + length;
      }
      raw.push(e);
      at += 46 + nameLength + extraLength + buf.readUInt16LE(at + 32);
    }
    // NuGet writes the names inside a package in URL form.
    const isPackage = raw.some((e) => /^[^/\\]+\.nuspec$/i.test(e.name));
    const entries = new Map(), ignored = [];
    for (const e of raw) {
      let written = e.name;
      if (isPackage && written.includes('%')) try { written = decodeURIComponent(written); } catch { /* the name is used as written */ }
      const name = safeName(written);
      if (name === null) ignored.push({ file: written, reason: 'unsafe path; not read' });
      else if (/[/\\]$/.test(written) || !name) continue;
      else if (entries.has(name)) ignored.push({ file: name, reason: 'a second file with the same name; not read' });
      else entries.set(name, e);
    }
    const spend = budget();
    return { files: [...entries].map(([name, e]) => ({ name, size: e.size })), ignored, read };

    function read(name) {
      const e = entries.get(name);
      spend(name, e.size);
      if (e.flags & 1) throw new InputError(`"${name}" is encrypted.`);
      let data;
      try {
        if (buf.readUInt32LE(e.at) !== 0x04034b50) throw new Error('its header is missing');
        const from = e.at + 30 + buf.readUInt16LE(e.at + 26) + buf.readUInt16LE(e.at + 28);
        if (from + e.packed > buf.length) throw new Error('it is cut short');
        const packed = buf.subarray(from, from + e.packed);
        if (e.method === 0) data = packed;
        else if (e.method === 8) data = zlib.inflateRawSync(packed, { maxOutputLength: Math.max(e.size, 1) });
        else throw new Error(`compression method ${e.method} is not supported`);
        if (data.length !== e.size) throw new Error('its size is not the one stated');
        if (crc32(data) !== e.crc) throw new Error('its checksum is wrong');
      } catch (err) {
        throw new InputError(err.code === 'ERR_BUFFER_TOO_LARGE' ? `"${name}" is larger than the package states.` : `"${name}" cannot be read from the package: ${err.message}.`);
      }
      return data;
    }
  }
}

function openFolder(dir) {
  const files = [], ignored = [], waiting = [''];
  while (waiting.length) {
    const rel = waiting.pop();
    for (const e of fs.readdirSync(path.join(dir, rel), { withFileTypes: true })) {
      const name = rel + e.name;
      if (e.isSymbolicLink()) ignored.push({ file: name, reason: 'a link; not followed' });
      else if (e.isDirectory()) { if (IGNORED_DIRS.has(e.name.toLowerCase())) ignored.push({ file: `${name}/`, reason: 'not part of the project' }); else waiting.push(`${name}/`); }
      else if (e.isFile()) files.push({ name, size: fs.statSync(path.join(dir, name)).size });
      if (files.length > LIMITS.entries) throw new InputError(`The folder holds more than ${LIMITS.entries} files. Give the project folder itself.`);
    }
  }
  const spend = budget();
  return { files, ignored, read(name) { spend(name, fs.statSync(path.join(dir, name)).size); return fs.readFileSync(path.join(dir, name)); } };
}

// ---- the project -----------------------------------------------------------

const byText = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
const folderOf = (name) => name.slice(0, name.lastIndexOf('/') + 1);
const depth = (dir) => dir.split('/').length;

// The folder that holds project.json and the workflows: content/ in a package, lib/<framework>/ in
// an old one, the top or a single folder in a zip.
function findRoot(names, warnings) {
  const xaml = names.filter((n) => /\.xaml$/i.test(n)), holds = (dir, list) => list.some((n) => n.startsWith(dir));
  const rank = (dir) => [holds(dir, xaml) ? 0 : 1, dir === 'content/' ? 0 : 1, depth(dir)];
  const order = (a, b) => { const x = rank(a), y = rank(b); return x[0] - y[0] || x[1] - y[1] || x[2] - y[2] || byText(a, b); };
  const projects = names.filter((n) => /(^|\/)project\.json$/i.test(n)).map(folderOf).sort(order);
  if (projects.length && (holds(projects[0], xaml) || !xaml.length)) {
    const others = projects.slice(1).filter((d) => holds(d, xaml));
    if (others.length) warnings.push(`More than one project.json. Read: "${projects[0] || '(top)'}". Not read as projects of their own: ${others.map((d) => `"${d}"`).join(', ')}.`);
    return projects[0];
  }
  if (!xaml.length) return holds('content/', names) ? 'content/' : '';
  const dir = xaml.map(folderOf).sort((a, b) => depth(a) - depth(b) || byText(a, b))[0];
  warnings.push(projects.length ? `project.json is in "${projects[0]}", away from the workflows in "${dir}"; its settings are not read.` : 'There is no project.json: settings and dependencies are not known.');
  return dir;
}

function dependency(name, written) {
  const exact = String(written).match(/^\[([^,\]]+)\]$/);
  return { name, version: exact ? exact[1] : written, ...(exact && { written }), exact: !!exact };
}

function readNuspec(text) {
  const meta = elements(parseXml(text)).find((k) => k.local === 'metadata');
  const out = {}, dependencies = [];
  for (const k of meta ? elements(meta) : []) {
    if (k.local !== 'dependencies') { if (!elements(k).length) out[k.local] = textOf(k); continue; }
    const add = (d, group) => dependencies.push({ ...dependency(attrOf(d, 'id'), attrOf(d, 'version')), ...(group && { targetFramework: group }) });
    for (const d of elements(k)) if (d.local === 'group') elements(d).forEach((x) => add(x, attrOf(d, 'targetFramework'))); else add(d);
  }
  return { ...out, dependencies };
}

function flatten(root) {
  const out = [], waiting = [root];
  while (waiting.length) { const a = waiting.pop(); if (a) { out.push(a); waiting.push(...a.children); } }
  return out.sort((a, b) => a.no - b.no);
}
const activitiesOf = (w) => [w.root, ...(w.extraRoots || [])].flatMap(flatten);

function openInput(input) {
  let stat;
  try { stat = fs.statSync(input); } catch { throw new InputError(`Not found: ${input}`); }
  return stat.isDirectory() ? openFolder(input) : openZip(input);
}

// Files a person would read, workflow sources among them. Programs, scripts and compiled files are never written.
const READABLE = new Set(words('.xaml .cs .vb .md .txt .rtf .pdf .doc .docx .xls .xlsx .xlsm .csv .tsv .json .xml .config .ini .yaml .yml .html .htm .eml .msg .ppt .pptx .vsdx .png .jpg .jpeg .gif .bmp'));
// Names Windows would change, or take for a device or a hidden stream.
const badPart = (p) => /[<>:"|?*\x00-\x1f]|[. ]$/.test(p) || /^(con|prn|aux|nul|com\d|lpt\d)(\.|$)/i.test(p);

function extract(input, to) {
  if (fs.existsSync(to) && (!fs.statSync(to).isDirectory() || fs.readdirSync(to).length)) throw new InputError('--extract needs a folder that is new or empty.');
  const source = openInput(input), extracted = [], notExtracted = [...source.ignored], written = new Set();
  for (const { name, size } of source.files) {
    const skip = (reason) => notExtracted.push({ file: name, reason });
    if (name.split('/').slice(0, -1).some((p) => IGNORED_DIRS.has(p.toLowerCase()))) skip('not part of the project');
    else if (name.split('/').some(badPart)) skip('a name Windows does not allow');
    else if (!READABLE.has(path.extname(name).toLowerCase())) skip('not a document or data file');
    else if (written.has(name.toLowerCase())) skip('a second file with the same name');
    else {
      const file = path.join(to, name);
      try {
        const data = source.read(name);
        fs.mkdirSync(path.dirname(file), { recursive: true });
        fs.writeFileSync(file, data, { flag: 'wx' });
      } catch (e) { skip(e.message); continue; }
      written.add(name.toLowerCase());
      extracted.push({ file: name, size });
    }
  }
  return { folder: to, extracted, notExtracted };
}

function readProject(input) {
  const source = openInput(input);
  const warnings = [], ignored = source.ignored;
  const skipped = new Map();
  const files = source.files.filter(({ name }) => {
    const parts = name.split('/'), i = parts.slice(0, -1).findIndex((p) => IGNORED_DIRS.has(p.toLowerCase()));
    if (i < 0) return true;
    const dir = `${parts.slice(0, i + 1).join('/')}/`;
    skipped.set(dir, (skipped.get(dir) || 0) + 1);
    return false;
  }).sort((a, b) => byText(a.name, b.name));
  for (const [file, count] of skipped) ignored.push({ file, reason: 'not part of the project', files: count });

  const names = files.map((f) => f.name);
  const root = findRoot(names, warnings);
  const inside = files.filter((f) => f.name.startsWith(root)).map((f) => ({ file: f.name.slice(root.length), size: f.size }));
  const outside = files.filter((f) => !f.name.startsWith(root)).map((f) => ({ file: f.name, size: f.size }));
  const has = new Map(inside.map((f) => [f.file.toLowerCase(), f.file]));
  const read = (file) => source.read(root + file);
  const xaml = inside.filter((f) => /\.xaml$/i.test(f.file)).map((f) => f.file);
  const codedFiles = inside.filter((f) => /\.cs$/i.test(f.file)).map((f) => f.file);
  if (!xaml.length && !codedFiles.length) {
    if (names.some((n) => /\.(dll|exe)$/i.test(n))) throw new InputError('This package holds only compiled files and no workflows, so its steps cannot be read. Ask for the project folder, or for a package published with its sources.');
    const packages = names.filter((n) => /\.nupkg$/i.test(n));
    if (packages.length) throw new InputError(`This holds no project of its own, only packages. Take one out and read that: ${packages.slice(0, 5).join(', ')}`);
    throw new InputError('No UiPath project found: there is no .xaml workflow and no coded workflow.');
  }
  const outsideXaml = outside.filter((f) => /\.xaml$/i.test(f.file)).map((f) => f.file);
  if (outsideXaml.length) warnings.push(`Workflows outside the project folder "${root}" are not read: ${outsideXaml.join(', ')}`);

  const readJson = (file) => {
    const actual = has.get(file.toLowerCase());
    if (!actual) return null;
    try { return JSON.parse(decodeText(read(actual)).replace(/^\ufeff/, '')); } catch (e) {
      if (e instanceof InputError) throw e;
      warnings.push(`${actual} cannot be read: ${e.message}`);
      return null;
    }
  };
  const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
  const nuspecName = names.find((n) => /^[^/]+\.nuspec$/i.test(n));
  let nuspec = null;
  if (nuspecName) try { nuspec = readNuspec(decodeText(source.read(nuspecName))); } catch (e) {
    if (e instanceof InputError) throw e;
    warnings.push(`${nuspecName} cannot be read: ${e.message}`);
  }
  let project = readJson('project.json');
  if (project && !isObject(project)) { warnings.push('project.json does not hold an object'); project = null; }
  const dependencies = isObject(project?.dependencies) ? Object.entries(project.dependencies).map(([n, v]) => dependency(n, v)) : nuspec?.dependencies || [];
  const settings = inside.filter((f) => /^\.settings\/.+\.json$/i.test(f.file)).map((f) => ({ profile: f.file.split('/')[1], file: f.file, values: readJson(f.file) }));

  const language = /^csharp$/i.test(project?.expressionLanguage || '') ? 'csharp' : 'vbnet';
  const workflows = [], otherXaml = [];
  for (const file of xaml.sort(byText)) {
    const data = read(file);
    let w;
    try { w = readWorkflow(decodeText(data), language); } catch (e) {
      if (e instanceof InputError) throw e;
      const error = /call stack/i.test(e.message) ? 'activities are nested too deep to read' : e.message;
      workflows.push({ file, error, activityCount: 0, arguments: [], variables: [], root: null });
      warnings.push(`${file} cannot be read: ${error}`);
      continue;
    }
    if (w.notWorkflow) { otherXaml.push({ file, reason: w.notWorkflow }); continue; }
    warnings.push(...w.warnings.map((x) => `${file} ${x}`));
    delete w.warnings;
    workflows.push({ file, ...w });
  }

  const invokes = [];
  for (const w of workflows) for (const a of activitiesOf(w)) {
    const name = a.properties.WorkflowFileName;
    if (!name && a.type !== 'InvokeWorkflowFile') continue;
    const at = `${w.file} ${a.no} (${a.displayName || a.type})`;
    const quoted = name?.kind === 'expression' && name.text.match(/^\s*@?"((?:[^"\\]|\\(?!["\\]))*)"\s*$/);
    const entry = { file: w.file, no: a.no, target: null, status: 'expression' };
    if (name?.kind === 'text' || quoted) {
      const target = path.posix.normalize((quoted ? quoted[1] : name.text).replace(/\\/g, '/'));
      entry.target = has.get(target.toLowerCase()) || target;
      entry.status = has.has(target.toLowerCase()) ? 'found' : 'missing';
      if (entry.status === 'missing') warnings.push(`${at} calls "${target}", which is not in the project`);
    } else if (name?.kind === 'expression') {
      entry.target = name.text;
      warnings.push(`${at} calls a workflow whose name is worked out at run time: ${name.text}`);
    } else { entry.status = 'missing'; warnings.push(`${at} calls a workflow but names none`); }
    invokes.push(entry);
  }
  if (project?.main && !has.has(String(project.main).replace(/\\/g, '/').toLowerCase())) warnings.push(`The main workflow "${project.main}" is not in the project`);

  return { input: path.basename(path.resolve(input)), projectRoot: root, package: nuspec, project, dependencies,
    entryPoints: readJson('entry-points.json'), bindings: readJson('bindings_v2.json') || readJson('bindings.json'), settings,
    files: inside, filesOutsideProject: outside, ignored, activityCount: workflows.reduce((n, w) => n + w.activityCount, 0),
    workflows, codedFiles, otherXaml, invokes, warnings };
}

// ---- --check ---------------------------------------------------------------

function checkTrace(v, project) {
  const same = (file) => String(file).replace(/\\/g, '/').replace(/^\.\//, '').toLowerCase();
  const known = new Map(project.workflows.map((w) => [same(w.file), new Map(activitiesOf(w).map((a) => [a.no, a]))]));
  const names = new Map(project.workflows.map((w) => [same(w.file), w.file]));
  const uses = new Map(), unknown = [], mentioned = new Set();

  const use = (file, no, at, counts) => {
    const activity = file !== undefined && known.get(same(file))?.get(no);
    if (!activity) { unknown.push({ file: file ?? null, no, at }); return; }
    if (!counts) return;
    const id = `${same(file)} ${no}`;
    uses.set(id, [...(uses.get(id) || []), at]);
  };
  // Only a trace on a flow or a step stands for an activity. One on a rule, a question or a
  // variable points at evidence: its numbers must exist, but do not count.
  const visit = (node, at, counts) => {
    if (Array.isArray(node)) { node.forEach((x, i) => visit(x, `${at}[${i}]`, counts)); return; }
    if (node === null || typeof node !== 'object') return;
    const here = typeof node.id === 'string' ? node.id : at;
    const traces = [node.trace].flat().filter((t) => t !== null && typeof t === 'object');
    const covers = (list, file) => { if (list !== undefined) for (const no of [list].flat()) use(file, no, here, counts); };
    for (const t of traces) {
      if (t.file !== undefined) mentioned.add(same(t.file));
      if (t.no !== undefined) use(t.file, t.no, here, counts);
      covers(t.covers, t.file);
    }
    covers(node.covers, traces.find((t) => t.file !== undefined)?.file);
    for (const [key, value] of Object.entries(node)) {
      if (key === 'trace' || key === 'covers') continue;
      visit(value, at ? `${at}.${key}` : key, at === '' ? key === 'flows' : counts && !['variables', 'inputs', 'outputs'].includes(key));
    }
  };
  visit(v, '', false);

  const untraced = [];
  for (const [file, activities] of known) for (const [no, a] of activities) if (!uses.has(`${file} ${no}`)) untraced.push({ file: names.get(file), no, type: a.type, displayName: a.displayName });
  const usedTwice = [...uses].filter(([, at]) => at.length > 1).map(([id, at]) => {
    const i = id.lastIndexOf(' ');
    return { file: names.get(id.slice(0, i)), no: +id.slice(i + 1), at };
  });
  const unreadable = project.workflows.filter((w) => w.error).map((w) => ({ file: w.file, error: w.error }));
  return { ok: !untraced.length && !unknown.length && !usedTwice.length && !unreadable.length, activityCount: project.activityCount, traced: uses.size,
    untraced, unknown, usedTwice, unreadable, codedFilesNotMentioned: project.codedFiles.filter((f) => !mentioned.has(same(f))) };
}

// ---- command line ----------------------------------------------------------

function main(argv) {
  const usage = 'Usage: node read-uipath.js [--check <v.json> | --extract <new folder>] <package.nupkg | project.zip | project folder> [--out file.json]';
  const options = {}, inputs = [];
  for (let i = 0; i < argv.length; i++) {
    if (['--out', '--check', '--extract'].includes(argv[i])) {
      if (argv[i + 1] === undefined) throw new InputError(usage);
      options[argv[i].slice(2)] = argv[++i];
    } else if (argv[i].startsWith('--')) throw new InputError(`Unknown option ${argv[i]}\n${usage}`);
    else inputs.push(argv[i]);
  }
  if (inputs.length !== 1) throw new InputError(usage);
  const input = path.resolve(inputs[0]);
  if (options.extract && options.check) throw new InputError(usage);
  for (const name of ['out', 'extract']) if (options[name]) {
    const rel = path.relative(input, path.resolve(options[name]));
    if (rel === '' || (!rel.startsWith('..') && !path.isAbsolute(rel))) throw new InputError(`--${name} must not be the input or inside it.`);
  }
  if (options.out) {
    if (options.check && path.resolve(options.out) === path.resolve(options.check)) throw new InputError('--out must not be the V document.');
  }
  let v;
  if (options.check) try { v = JSON.parse(fs.readFileSync(options.check, 'utf8').replace(/^\ufeff/, '')); } catch (e) { throw new InputError(`The V document cannot be read: ${e.message}`); }
  const project = options.extract ? null : readProject(input);
  const result = options.extract ? extract(input, path.resolve(options.extract)) : options.check ? checkTrace(v, project) : project;
  const text = `${JSON.stringify(result, null, 2)}\n`;
  if (options.out) fs.writeFileSync(options.out, text); else process.stdout.write(text);
  process.exitCode = (options.extract ? true : options.check ? result.ok : !project.workflows.some((w) => w.error)) ? 0 : 1;
}

if (require.main === module) {
  try { main(process.argv.slice(2)); } catch (e) {
    if (!(e instanceof InputError) && !e.code) throw e;
    process.stderr.write(`${e.message}\n`);
    process.exitCode = 2;
  }
}

module.exports = { readProject, readWorkflow, checkTrace, parseXml };
