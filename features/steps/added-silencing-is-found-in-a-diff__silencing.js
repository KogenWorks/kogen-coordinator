'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {Given, When, Then, After} = require('@cucumber/cucumber');

const PREFIX = 'added-silencing-is-found-in-a-diff: ';
const REPO = path.resolve(__dirname, '..', '..');
const DRIVER = './features/steps/added-silencing-is-found-in-a-diff__driver/main.go';

// Built once, by the first When that needs it; a failure is reported by the Then steps.
let built;
function driver() {
  if (built) return built;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'silencing-driver-'));
  process.on('exit', () => fs.rmSync(dir, {recursive: true, force: true}));
  const bin = path.join(dir, 'driver');
  const r = spawnSync('go', ['build', '-o', bin, DRIVER], {cwd: REPO, encoding: 'utf8', timeout: 110000});
  built = r.status === 0 ? {bin} : {error: `go build ${DRIVER} exited ${r.status} ${r.error || ''}:\n${r.stdout}${r.stderr}`};
  return built;
}

function environment(world, extra) {
  const env = {};
  for (const [k, v] of Object.entries(process.env)) {
    if (!k.startsWith('GIT_') && !k.startsWith('KOGEN_')) env[k] = v;
  }
  return {...env, HOME: temporary(world), GIT_CONFIG_GLOBAL: '/dev/null', GIT_CONFIG_NOSYSTEM: '1', ...extra};
}

function temporary(world) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'silencing-'));
  (world.temporaries ||= []).push(dir);
  return dir;
}

After(function () {
  for (const dir of this.temporaries || []) fs.rmSync(dir, {recursive: true, force: true});
});

// call returns the driver's answer, or {error} for the Then steps to report.
function call(world, request, extra = {}) {
  const {bin, error} = driver();
  if (error) return {error};
  const r = spawnSync(bin, [], {input: JSON.stringify(request), env: environment(world, extra), encoding: 'utf8', timeout: 60000});
  if (r.status !== 0) return {error: `the driver exited ${r.status} ${r.error || ''}:\n${r.stderr}`};
  return JSON.parse(r.stdout);
}

function answered(answer) {
  assert.ok(answer, 'no When step asked the package');
  assert.equal(answer.error, undefined, answer.error);
  return answer;
}

function git(world, dir, ...args) {
  const r = spawnSync('git', args, {cwd: dir, env: environment(world), encoding: 'utf8'});
  assert.equal(r.status, 0, `git ${args.join(' ')} exited ${r.status}:\n${r.stderr}`);
  return r.stdout.trim();
}

// tree writes files ([[path, text]]) as the only content of dir and returns their Git tree.
function tree(world, dir, files) {
  for (const name of fs.readdirSync(dir)) {
    if (name !== '.git') fs.rmSync(path.join(dir, name), {recursive: true, force: true});
  }
  for (const [file, text] of files) {
    fs.mkdirSync(path.dirname(path.join(dir, file)), {recursive: true});
    fs.writeFileSync(path.join(dir, file), text);
  }
  git(world, dir, 'add', '-A', '-f', '.');
  return git(world, dir, 'write-tree');
}

function repository(world) {
  const dir = temporary(world);
  git(world, dir, 'init', '-q');
  return dir;
}

const covers = (whole) => (whole ? 'file' : 'line');

// ---- one file ----

Given(PREFIX + 'the files', function (table) {
  this.files = table.hashes();
});

When(PREFIX + 'the markers of each file are read', function () {
  this.answer = call(this, {Files: this.files.map(({path: Path, text: Text}) => ({Path, Text}))});
});

Then(PREFIX + 'the markers are exactly', function (table) {
  const {Markers} = answered(this.answer);
  const got = this.files.flatMap((f, i) => (Markers[i] || []).map((m) => [f.path, String(m.Line), m.Rule, covers(m.WholeFile)]));
  assert.deepEqual(got, table.rows());
  for (const m of Markers.flatMap((list) => list || [])) {
    assert.ok(m.Tool && m.Text, `a marker without its tool or text: ${JSON.stringify(m)}`);
  }
});

Then(PREFIX + 'no marker is found', function () {
  const {Markers} = answered(this.answer);
  assert.deepEqual(this.files.flatMap((f, i) => (Markers[i] || []).map((m) => `${f.path}:${m.Line} ${m.Rule}`)), []);
});

// ---- two trees ----

Given(PREFIX + 'the first tree holds', function (table) {
  this.repo = repository(this);
  this.before = this.after = tree(this, this.repo, table.rows());
});

Given(PREFIX + 'the second tree holds', function (table) {
  this.after = tree(this, this.repo, table.rows());
});

Given(PREFIX + 'the permissions', function (text) {
  this.text = text;
});

When(PREFIX + 'the trees are compared', function () {
  this.answer = call(this, {Repo: this.repo, Before: this.before, After: this.after, Text: this.text});
});

When(PREFIX + 'the trees are compared without {string}', function (excluded) {
  this.answer = call(this, {Repo: this.repo, Before: this.before, After: this.after, Exclude: [excluded]});
});

When(PREFIX + 'the trees are compared with the new content', function (table) {
  this.answer = call(this, {Repo: this.repo, Before: this.before, After: this.after, Content: Object.fromEntries(table.rows())});
});

const rises = (answer) => (answered(answer).Result.Rises || []).map((r) => [r.Rule, covers(r.WholeFile), String(r.Added)]);

Then(PREFIX + 'the rises are exactly', function (table) {
  assert.deepEqual(rises(this.answer).sort(), table.rows().sort());
});

Then(PREFIX + 'the markers on added lines are exactly', function (table) {
  const got = answered(this.answer).Result.Rises.flatMap((r) =>
    r.Files.flatMap((f) => f.Markers.map((m) => [f.Path, String(m.Line), m.Rule, m.Text])));
  assert.deepEqual(got.sort(), table.rows().sort());
});

Then(PREFIX + 'no silence is added', function () {
  assert.deepEqual(rises(this.answer), []);
});

Then(PREFIX + 'the lint configurations named are exactly', function (table) {
  const got = (answered(this.answer).Result.Configs || []).map((c) => c.Path);
  assert.deepEqual(got.sort(), table.raw().flat().sort());
});

Then(PREFIX + 'no lint configuration is named', function () {
  assert.deepEqual(answered(this.answer).Result.Configs || [], []);
});

// ---- permissions ----

When(PREFIX + 'the permissions are read', function () {
  this.answer = call(this, {Text: this.text});
});

Then(PREFIX + 'the permissions read are exactly', function (table) {
  const got = (answered(this.answer).Permissions || []).map((p) => [String(p.Line), p.Rule, p.Path, p.Reason]);
  assert.deepEqual(got, table.rows());
});

Then(PREFIX + 'the mistakes are on the lines {string}', function (lines) {
  assert.equal((answered(this.answer).Mistakes || []).map((m) => m.Line).join(', '), lines);
});

// ---- the work of a comparison ----

When(PREFIX + 'changes that add one silence to each of {int} and of {int} files are compared', function (few, many) {
  // A git ahead of the real one on the PATH writes a line for each process started.
  const bin = temporary(this);
  const log = path.join(bin, 'log');
  const real = spawnSync('sh', ['-c', 'command -v git'], {encoding: 'utf8'}).stdout.trim();
  fs.writeFileSync(path.join(bin, 'git'), `#!/bin/sh\necho "$*" >> '${log}'\nexec '${real}' "$@"\n`, {mode: 0o755});
  this.runs = [few, many].map((count) => {
    const files = (text) => Array.from({length: count}, (_, i) => [`lib/m${i}.ex`, text(i)]);
    const repo = repository(this);
    const before = tree(this, repo, files((i) => `x = ${i}\n`));
    const after = tree(this, repo, files((i) => `# credo:disable-for-next-line Sample.Check.SampleOne\nx = ${i}\n`));
    fs.writeFileSync(log, '');
    const answer = call(this, {Repo: repo, Before: before, After: after}, {PATH: `${bin}${path.delimiter}${process.env.PATH}`});
    return {answer, commands: fs.readFileSync(log, 'utf8').split('\n').filter(Boolean)};
  });
});

Then(PREFIX + 'the rises are {int} and {int}', function (few, many) {
  assert.deepEqual(this.runs.map((r) => rises(r.answer)), [few, many].map((n) => [['SampleOne', 'line', String(n)]]));
});

Then(PREFIX + 'the comparison of the {int} files started no more Git commands than that of the {int} files', function (many, few) {
  const [small, large] = this.runs.map(({answer, commands}) => answered(answer) && commands);
  assert.ok(large.length <= small.length, `got ${large.length} Git commands for ${many} files, want at most the ${small.length} for ${few} files:\n${large.slice(0, 20).join('\n')}`);
});
