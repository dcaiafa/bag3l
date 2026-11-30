// xcheck.js checks recorded DAP frames, one JSON object to a line, against the DAP JSON schema with ajv, an
// implementation that is not ours (evaluation E6, docs/debugger_notes/E6.md). It picks the definition for a
// message as the Go validator does (internal/debugger/dapserver/daptest/dapschema): <Command>Request,
// <Command>Response, <Event>Event, ErrorResponse for a response with success false, and for a message that
// the schema has no definition for (the bag3l/* ones) only the envelope: Request, Response or Event.
//
//   AJV_DIR=/dir/with/node_modules node xcheck.js debugAdapterProtocol.json frames.jsonl
const fs = require('fs');
const Ajv = require(process.env.AJV_DIR + '/node_modules/ajv-draft-04');
const [schemaPath, framesPath] = process.argv.slice(2);
const schema = JSON.parse(fs.readFileSync(schemaPath, 'utf8'));
// strict: false, because the schema has keywords of its own ("_enum", "enumDescriptions"); formats are
// not checked (the Go validator checks the integer ones).
const ajv = new Ajv({ strict: false, validateFormats: false, allErrors: true });
ajv.addSchema(schema, 'dap');
const cap = s => s ? s[0].toUpperCase() + s.slice(1) : s;
const counts = {};
let bad = 0, total = 0;
for (const line of fs.readFileSync(framesPath, 'utf8').split('\n')) {
  if (!line.trim()) continue;
  const msg = JSON.parse(line);
  const suffix = { request: 'Request', response: 'Response', event: 'Event' }[msg.type];
  const name = msg.type === 'event' ? msg.event : msg.command;
  let def = cap(name) + suffix;
  if (!schema.definitions[def] || String(name).includes('/')) def = suffix;
  if (msg.type === 'response' && msg.success === false) def = 'ErrorResponse';
  const validate = ajv.getSchema('dap#/definitions/' + def);
  total++;
  counts[def] = (counts[def] || 0) + 1;
  if (!validate(msg)) {
    bad++;
    console.log('INVALID', def, JSON.stringify(validate.errors.slice(0, 3)), line.slice(0, 200));
  }
}
console.log(`ajv: ${total} frames checked, ${bad} invalid, ${Object.keys(counts).length} definitions used`);
