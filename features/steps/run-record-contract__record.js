'use strict';
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {Given, When, Then, After} = require('@cucumber/cucumber');

const PREFIX = 'run-record-contract: ';
const REPO = path.resolve(__dirname, '..', '..');
const DRIVER_SRC = path.join(__dirname, 'run-record-contract__driver', 'main.go');

let cachedBuild;
function buildDriver() {
  if (cachedBuild) return cachedBuild;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'run-record-contract-driver-'));
  process.on('exit', () => fs.rmSync(dir, {recursive: true, force: true}));
  const bin = path.join(dir, 'driver');
  const r = spawnSync('go', ['build', '-o', bin, DRIVER_SRC], {cwd: REPO, encoding: 'utf8', timeout: 110000});
  if (r.status !== 0) {
    cachedBuild = {bin: null, error: `go build ${DRIVER_SRC} exited ${r.status} ${r.error || ''}:\n${r.stdout}${r.stderr}`};
  } else {
    cachedBuild = {bin, error: null};
  }
  return cachedBuild;
}

function requireResult(world) {
  assert.equal(world.rrcBuildError, null, `record driver failed to build:\n${world.rrcBuildError}`);
  assert.ok(world.rrcResult, 'no driver result: When step did not produce output');
  return world.rrcResult;
}

function findRecord(root) {
  const dir = path.join(root, '.kogen', 'local', 'records');
  assert.ok(fs.existsSync(dir), `records directory does not exist: ${dir}`);
  const entries = fs.readdirSync(dir).filter((name) => name.endsWith('.ndjson'));
  assert.equal(entries.length, 1, `expected 1 .ndjson file in ${dir}, got ${JSON.stringify(entries)}`);
  const file = entries[0];
  return {
    dir,
    run: file.slice(0, -'.ndjson'.length),
    filePath: path.join(dir, file),
  };
}

function readLines(filePath) {
  const raw = fs.readFileSync(filePath, 'utf8');
  assert.ok(raw.endsWith('\n'), `record file ${filePath} does not end with newline`);
  const parts = raw.slice(0, -1).split('\n');
  return parts.map((line, i) => {
    try {
      return JSON.parse(line);
    } catch (err) {
      assert.fail(`line ${i + 1} is not valid JSON: ${err.message}\n${line}`);
    }
  });
}

After(function () {
  if (this.rrcRoot) fs.rmSync(this.rrcRoot, {recursive: true, force: true});
});

Given(PREFIX + 'an empty temporary checkout root', function () {
  this.rrcRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'run-record-contract-'));
  this.rrcBuildError = null;
  this.rrcResult = null;
});

Given(PREFIX + 'a temporary checkout root with a non-writable records path', function () {
  this.rrcRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'run-record-contract-'));
  const localDir = path.join(this.rrcRoot, '.kogen', 'local');
  fs.mkdirSync(localDir, {recursive: true});
  fs.writeFileSync(path.join(localDir, 'records'), 'not a directory\n');
  this.rrcBuildError = null;
  this.rrcResult = null;
});

When(PREFIX + 'the driver runs {string}', {timeout: 115000}, function (mode) {
  const built = buildDriver();
  if (built.error) {
    this.rrcBuildError = built.error;
    return;
  }
  const r = spawnSync(built.bin, [mode, this.rrcRoot], {
    cwd: this.rrcRoot,
    encoding: 'utf8',
    timeout: 60000,
  });
  assert.equal(r.status, 0, `driver ${mode} exited ${r.status} ${r.error || ''}:\n${r.stdout}${r.stderr}`);
  this.rrcResult = JSON.parse(r.stdout);
});

Then(PREFIX + 'the record file exists with mode 0600 inside a 0700 directory', function () {
  const res = requireResult(this);
  assert.equal(res.open_err, '', `Open returned error: ${res.open_err}`);
  const rec = findRecord(this.rrcRoot);
  assert.match(rec.run, /^[0-9a-f]{8}$/, `generated run id ${JSON.stringify(rec.run)} must be 8 lowercase hex chars`);
  const dirMode = fs.statSync(rec.dir).mode & 0o777;
  assert.equal(dirMode, 0o700, `records directory mode = 0${dirMode.toString(8)}, want 0700`);
  const fileMode = fs.statSync(rec.filePath).mode & 0o777;
  assert.equal(fileMode, 0o600, `record file mode = 0${fileMode.toString(8)}, want 0600`);
});

Then(PREFIX + 'the record has 1 line with run_start for command {string} and intent {string}', function (cmd, intent) {
  requireResult(this);
  const rec = findRecord(this.rrcRoot);
  const lines = readLines(rec.filePath);
  assert.equal(lines.length, 1, `got ${lines.length} lines, want 1`);
  const line = lines[0];
  assert.equal(line.v, 1, `v = ${line.v}, want 1`);
  assert.equal(line.run, rec.run, `run = ${line.run}, want ${rec.run}`);
  assert.equal(line.seq, 1, `seq = ${line.seq}, want 1`);
  assert.match(line.at, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{6}Z$/, `at = ${JSON.stringify(line.at)} must be UTC microseconds`);
  assert.equal(line.event, 'run_start', `event = ${line.event}, want run_start`);
  assert.equal(line.command, cmd, `command = ${line.command}, want ${cmd}`);
  assert.equal(line.intent, intent, `intent = ${line.intent}, want ${intent}`);
  assert.equal(typeof line.os, 'string', 'run_start must include os');
  assert.ok(line.os.length > 0, 'run_start os must be non-empty');
  assert.equal(typeof line.arch, 'string', 'run_start must include arch');
  assert.ok(line.arch.length > 0, 'run_start arch must be non-empty');
});

Then(PREFIX + 'the last line is run_end with build usage input {int}, output {int}, and unknown_requests {int}', function (wantIn, wantOut, wantUnknown) {
  const res = requireResult(this);
  assert.equal(res.open_err, '', `Open returned error: ${res.open_err}`);
  assert.equal(res.close_err, '', `Close returned error: ${res.close_err}`);
  const rec = findRecord(this.rrcRoot);
  const lines = readLines(rec.filePath);
  const last = lines[lines.length - 1];
  assert.equal(last.event, 'run_end', `last event = ${last.event}, want run_end`);
  assert.ok(last.usage && last.usage.build, `run_end missing usage.build: ${JSON.stringify(last)}`);
  const u = last.usage.build;
  assert.equal(u.input, wantIn, `usage.build.input = ${u.input}, want ${wantIn}`);
  assert.equal(u.output, wantOut, `usage.build.output = ${u.output}, want ${wantOut}`);
  assert.equal(u.unknown_requests, wantUnknown, `usage.build.unknown_requests = ${u.unknown_requests}, want ${wantUnknown}`);
});

Then(PREFIX + 'run_end folds tool_calls, last check_run per name, rounds, and waits', function () {
  requireResult(this);
  const rec = findRecord(this.rrcRoot);
  const lines = readLines(rec.filePath);
  const last = lines[lines.length - 1];
  assert.ok(last.tool_calls && last.tool_calls.build && last.tool_calls.build.edit, `missing tool_calls.build.edit: ${JSON.stringify(last.tool_calls)}`);
  assert.deepEqual(last.tool_calls.build.edit, {count: 2, refused: 0, failed: 1, elapsed_ms: 45});
  assert.ok(last.checks && last.checks.unit, `missing checks.unit: ${JSON.stringify(last.checks)}`);
  assert.deepEqual(last.checks.unit, {command: 'echo ok', wall_ms: 20, exit: 0, source: 'run'});
  assert.equal(last.rounds, 1, `rounds = ${last.rounds}, want 1`);
  assert.ok(last.waits && last.waits.lock, `missing waits.lock: ${JSON.stringify(last.waits)}`);
  assert.deepEqual(last.waits.lock, {count: 1, wall_ms: 15});
});

Then(PREFIX + 'the record has {int} valid JSON lines with seq 1 to {int} without gaps', function (wantCount, wantMax) {
  const res = requireResult(this);
  assert.equal(res.open_err, '', `Open returned error: ${res.open_err}`);
  assert.equal(res.close_err, '', `Close returned error: ${res.close_err}`);
  const rec = findRecord(this.rrcRoot);
  const lines = readLines(rec.filePath);
  assert.equal(lines.length, wantCount, `got ${lines.length} lines, want ${wantCount}`);
  for (let i = 0; i < wantMax; i++) {
    assert.equal(lines[i].seq, i + 1, `line ${i + 1} has seq ${lines[i].seq}, want ${i + 1}`);
    assert.equal(lines[i].v, 1, `line ${i + 1} has v ${lines[i].v}, want 1`);
    assert.equal(lines[i].run, rec.run, `line ${i + 1} has run ${lines[i].run}, want ${rec.run}`);
  }
  assert.equal(lines[0].event, 'run_start');
  assert.equal(lines[lines.length - 1].event, 'run_end');
});

Then(PREFIX + 'the malformed model_turn and tool_use events are refused and add no line', function () {
  const res = requireResult(this);
  assert.equal(res.open_err, '', `Open returned error: ${res.open_err}`);
  assert.ok(res.model_turn_err && res.model_turn_err.length > 0, 'model_turn without usage must return an error');
  assert.ok(res.tool_use_err && res.tool_use_err.length > 0, 'tool_use with status maybe must return an error');
  const rec = findRecord(this.rrcRoot);
  const lines = readLines(rec.filePath);
  assert.equal(lines.length, 1, `malformed events added lines: got ${lines.length}, want 1 (only run_start)`);
  assert.equal(lines[0].event, 'run_start');
});

Then(PREFIX + 'the 5000-byte event field is stored without raw text as payload_sha256 and payload_bytes 5000', function () {
  const res = requireResult(this);
  assert.equal(res.open_err, '', `Open returned error: ${res.open_err}`);
  assert.equal(res.event_err, '', `Event returned error: ${res.event_err}`);
  const rec = findRecord(this.rrcRoot);
  const lines = readLines(rec.filePath);
  const ev = lines.find((l) => l.event === 'custom_blob');
  assert.ok(ev, `custom_blob event not found in ${JSON.stringify(lines)}`);
  assert.equal('payload' in ev, false, 'raw oversized payload must not be stored');
  const wantHash = crypto.createHash('sha256').update('x'.repeat(5000)).digest('hex');
  assert.equal(ev.payload_sha256, wantHash, `payload_sha256 = ${ev.payload_sha256}, want ${wantHash}`);
  assert.equal(ev.payload_bytes, 5000, `payload_bytes = ${ev.payload_bytes}, want 5000`);
});

Then(PREFIX + 'the sidecar file exists with mode 0600 at its returned checkout-relative path', function () {
  const res = requireResult(this);
  assert.equal(res.file_err, '', `File returned error: ${res.file_err}`);
  const rec = findRecord(this.rrcRoot);
  const wantRel = `.kogen/local/records/${rec.run}/note.txt`;
  assert.equal(res.file_path, wantRel, `File() returned ${res.file_path}, want ${wantRel}`);
  const abs = path.join(this.rrcRoot, res.file_path);
  const mode = fs.statSync(abs).mode & 0o777;
  assert.equal(mode, 0o600, `sidecar file mode = 0${mode.toString(8)}, want 0600`);
  assert.equal(fs.readFileSync(abs, 'utf8'), 'sidecar text');
});

Then(PREFIX + 'run_end stores one first_error line with the checkout root shown as dot and second Close adds no line', function () {
  const res = requireResult(this);
  assert.equal(res.open_err, '', `Open returned error: ${res.open_err}`);
  assert.equal(res.close1_err, '', `first Close returned error: ${res.close1_err}`);
  assert.equal(res.close2_err, '', `second Close returned error: ${res.close2_err}`);
  assert.ok(res.post_event_err && res.post_event_err.length > 0, 'Event after Close must be refused');
  const rec = findRecord(this.rrcRoot);
  const lines = readLines(rec.filePath);
  assert.equal(lines.length, 2, `got ${lines.length} lines, want 2 (run_start and single run_end)`);
  const end = lines[1];
  assert.equal(end.event, 'run_end');
  assert.equal(end.first_error.includes('\n'), false, `first_error must be one line: ${JSON.stringify(end.first_error)}`);
  assert.equal(end.first_error.includes(this.rrcRoot), false, `first_error must not contain raw root: ${JSON.stringify(end.first_error)}`);
  assert.equal(end.first_error, 'open ./pkg/file.go: permission denied');
  assert.ok([...end.first_error].length <= 240, `first_error exceeds 240 characters: ${end.first_error.length}`);
});

Then(PREFIX + 'Open, Event, and Close do not fail the run and Err reports the first write error', function () {
  const res = requireResult(this);
  assert.equal(res.open_err, '', `Open failed the run on write error: ${res.open_err}`);
  assert.equal(res.writer_nil, false, 'Open returned nil writer on write error');
  assert.equal(res.event_err, '', `Event failed the run on write error: ${res.event_err}`);
  assert.equal(res.close_err, '', `Close failed the run on write error: ${res.close_err}`);
  assert.ok(res.writer_err && res.writer_err.length > 0, 'Err() must report the first write error');
});
