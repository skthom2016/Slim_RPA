// Writes one version of the proof flow: node make-version.js <version> <broken|correct>
const fs = require('fs'), path = require('path');
const [version, kind] = process.argv.slice(2);
if (!/^\d+\.\d+\.\d+\.\d+$/.test(version || '') || !['broken', 'correct'].includes(kind)) {
  console.error('usage: node make-version.js 1.0.0.2 broken|correct'); process.exit(2);
}
const src = path.join(__dirname, 'VDesignProof', 'src');
const dir = path.join(src, 'Workflows');
const file = path.join(dir, fs.readdirSync(dir).find(f => f.startsWith('VDesignProofCloud') && f.endsWith('.json')));
const flow = JSON.parse(fs.readFileSync(file, 'utf8'));
const d = flow.properties.definition;
d.triggers.Recurrence.recurrence.endTime = new Date(Date.now() + 60 * 60e3).toISOString().slice(0, 19) + 'Z';
d.actions = {
  Main: {
    type: 'Scope', runAfter: {},
    actions: {
      Amount: { type: 'Compose', runAfter: {}, inputs: kind === 'broken' ? '1200 INR' : '1200' },
      Check_amount: {
        type: 'Compose', runAfter: { Amount: ['Succeeded'] },
        inputs: "@if(greater(int(outputs('Amount')),1000),'needs approval','approved')"
      }
    }
  },
  Failed_actions: {
    type: 'Query', runAfter: { Main: ['Failed', 'TimedOut'] },
    inputs: { from: "@result('Main')", where: "@equals(item()?['status'],'Failed')" }
  },
  Report_error: {
    type: 'Terminate', runAfter: { Failed_actions: ['Succeeded'] },
    inputs: {
      runStatus: 'Failed',
      runError: {
        code: "@{first(body('Failed_actions'))?['name']}",
        message: "@{coalesce(first(body('Failed_actions'))?['error']?['message'], string(first(body('Failed_actions'))))}"
      }
    }
  }
};
fs.writeFileSync(file, JSON.stringify(flow, null, 2) + '\n');
const sol = path.join(src, 'Other', 'Solution.xml');
fs.writeFileSync(sol, fs.readFileSync(sol, 'utf8').replace(/<Version>[^<]*<\/Version>/, `<Version>${version}</Version>`));
console.log(path.basename(file), version, kind);
