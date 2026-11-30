// mutate.js is the negative control of xcheck.js (evaluation E6): it takes real frames and corrupts ten of them
// in known ways, so that a validator that accepts them is not checking anything.
//
//   node mutate.js frames.jsonl mutated.jsonl     (then: xcheck.js on mutated.jsonl must find ten invalid)
const fs = require('fs');
const frames = fs.readFileSync(process.argv[2], 'utf8').split('\n').filter(l => l.trim()).map(l => JSON.parse(l));
function first(pred) {
  const f = frames.find(pred);
  if (!f) throw new Error('no frame for ' + pred);
  return JSON.parse(JSON.stringify(f));
}
const resp = c => f => f.type === 'response' && f.success && f.command === c;
const ev = n => f => f.type === 'event' && f.event === n;
const mutations = [
  ['threads response without body',    first(resp('threads')),    f => { delete f.body; }],
  ['stopped threadId as a string',     first(ev('stopped')),      f => { f.body.threadId = '1'; }],
  ['stack frame without name',         first(resp('stackTrace')), f => { delete f.body.stackFrames[0].name; }],
  ['variablesReference null',          first(f => resp('variables')(f) && f.body.variables.length), f => { f.body.variables[0].variablesReference = null; }],
  ['scope expensive as a string',      first(resp('scopes')),     f => { f.body.scopes[0].expensive = 'yes'; }],
  ['error variables with a number',    first(f => f.type === 'response' && !f.success && f.command === 'evaluate' && f.body.error.variables), f => { f.body.error.variables.line = 3; }],
  ['response without request_seq',     first(resp('continue')),   f => { delete f.request_seq; }],
  ['filter without label',             first(resp('initialize')), f => { delete f.body.exceptionBreakpointFilters[0].label; }],
  ['allThreadsContinued as a number',  first(resp('continue')),   f => { f.body.allThreadsContinued = 1; }],
  ['output event without output',      first(ev('output')),       f => { delete f.body.output; }],
];
const out = [];
for (const [label, frame, mutate] of mutations) {
  mutate(frame);
  out.push(JSON.stringify(frame));
  console.error('mutation:', label);
}
fs.writeFileSync(process.argv[3], out.join('\n') + '\n');
