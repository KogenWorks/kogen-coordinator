'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const {createHash} = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {Given, When, Then, After} = require('@cucumber/cucumber');

const prefix = 'knowledge-follows-a-queue-item: ';
const repo = path.resolve(__dirname, '../..');
const driver = path.join(__dirname, 'knowledge-follows-a-queue-item__driver/main.go');
const driverSHA256 = '0cdd1f71fdb33704d1bf3572dccf58680da15cae6e66344fa88b3d8c6c2ebee6';
const execution = {timeout: 110000};
let binary;

function run(command, args) {
  const r = spawnSync(command, args, {cwd: repo, encoding: 'utf8'});
  assert.equal(r.status, 0, `${command} ${args.join(' ')} failed: ${r.error || ''}\n${r.stdout}${r.stderr}`);
  return r.stdout;
}

function runDriver(mode, root) {
  if (!binary) {
    const bytes = fs.readFileSync(driver);
    assert.equal(createHash('sha256').update(bytes).digest('hex'), driverSHA256, 'Go driver differs from its approved SHA-256');
    const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'knowledge-queue-driver-'));
    process.on('exit', () => fs.rmSync(scratch, {recursive: true, force: true}));
    const src = path.join(scratch, 'main.go');
    fs.writeFileSync(src, bytes);
    binary = path.join(scratch, 'driver');
    run('go', ['build', '-o', binary, src]);
  }
  return JSON.parse(run(binary, [mode, root]));
}

function makeTempRepo(world) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'knowledge-queue-repo-'));
  (world.tempDirs ??= []).push(dir);
  return dir;
}

After(function () {
  for (const dir of this.tempDirs || []) fs.rmSync(dir, {recursive: true, force: true});
});

Given(prefix + 'a stand-in Studio server with queue item {string}', function (_item) {
  this.mode = 'ok';
  this.repoRoot = makeTempRepo(this);
});

Given(prefix + 'a stand-in Studio server serving mismatched bytes for {string}', function (_file) {
  this.mode = 'bad-sha256';
  this.repoRoot = makeTempRepo(this);
});

Given(prefix + 'a stand-in Studio server that refuses the handoff', function () {
  this.mode = 'refuse-handoff';
  this.repoRoot = makeTempRepo(this);
});

Given(prefix + 'a stand-in Studio server that changes {string} bytes before Resume', function (_file) {
  this.mode = 'resume-changed';
  this.repoRoot = makeTempRepo(this);
});

Given(prefix + 'a stand-in Studio server with two screens {string} and {string} sharing picture {string}', function (_first, _second, _file) {
  this.mode = 'duplicate-picture';
  this.repoRoot = makeTempRepo(this);
});

Given(prefix + 'a stand-in Studio server with decision and asset pins', function () {
  this.mode = 'pin-only';
  this.repoRoot = makeTempRepo(this);
});

Given(prefix + 'a queue item request without Studio workspace, product, server or token', function () {
  this.mode = 'missing-studio';
  this.repoRoot = makeTempRepo(this);
});

When(prefix + 'Prepare runs for queue item {string} with no pins', execution, function (_item) {
  this.result = runDriver(this.mode, this.repoRoot);
});

When(prefix + 'Prepare runs for queue item {string} and then resumes with the original digest', execution, function (_item) {
  this.result = runDriver(this.mode, this.repoRoot);
});

When(prefix + 'Prepare runs without QueueItem using pins', execution, function () {
  this.result = runDriver(this.mode, this.repoRoot);
});

Then(prefix + 'Prepare succeeds', function () {
  assert.equal(this.result.has_queue_item_field, true, 'knowledge.Request must expose QueueItem');
  assert.equal(this.result.err, '', `expected Prepare to succeed, got: ${this.result.err}`);
  assert.equal(this.result.digest.length, 64, `expected 64-char digest, got: ${this.result.digest}`);
});

Then(prefix + 'initial Prepare succeeds', function () {
  assert.equal(this.result.has_queue_item_field, true, 'knowledge.Request must expose QueueItem');
  assert.equal(this.result.err, '', `expected initial Prepare to succeed, got: ${this.result.err}`);
});

Then(prefix + 'Prepare fails', function () {
  assert.equal(this.result.has_queue_item_field, true, 'knowledge.Request must expose QueueItem');
  assert.notEqual(this.result.err, '', 'expected Prepare to fail');
});

Then(prefix + 'Resume fails', function () {
  assert.equal(this.result.has_queue_item_field, true, 'knowledge.Request must expose QueueItem');
  assert.ok(this.result.resume_err && this.result.resume_err.length > 0, 'expected Resume to fail after picture bytes changed');
});

Then(prefix + 'Prepare fails naming {string}', function (name) {
  assert.equal(this.result.has_queue_item_field, true, 'knowledge.Request must expose QueueItem');
  assert.notEqual(this.result.err, '', 'expected Prepare to fail');
  assert.ok(this.result.err.includes(name), `expected error to name ${JSON.stringify(name)}, got: ${this.result.err}`);
});

Then(prefix + 'Prepare fails naming both {string} and {string}', function (first, second) {
  assert.equal(this.result.has_queue_item_field, true, 'knowledge.Request must expose QueueItem');
  assert.notEqual(this.result.err, '', 'expected Prepare to fail');
  assert.ok(this.result.err.includes(first), `expected error to name ${JSON.stringify(first)}, got: ${this.result.err}`);
  assert.ok(this.result.err.includes(second), `expected error to name ${JSON.stringify(second)}, got: ${this.result.err}`);
});

Then(prefix + '{string} and {string} exist with the stand-in bytes', function (citedRel, brandRel) {
  const knowledgeDir = path.join(this.repoRoot, '.kogen', 'local', 'knowledge');
  const citedPath = path.join(knowledgeDir, citedRel);
  const brandPath = path.join(knowledgeDir, brandRel);
  assert.equal(fs.existsSync(citedPath), true, `expected ${citedRel} to exist at ${citedPath}`);
  assert.equal(fs.existsSync(brandPath), true, `expected ${brandRel} to exist at ${brandPath}`);
  assert.equal(fs.readFileSync(citedPath, 'utf8'), this.result.home_bytes);
  assert.equal(fs.readFileSync(brandPath, 'utf8'), this.result.mark_bytes);
});

Then(prefix + 'shape.md, build.md and review.md each contain the screen, direction, picture path, document body, identity.md text and brand identity', function () {
  const knowledgeDir = path.join(this.repoRoot, '.kogen', 'local', 'knowledge');
  const bodies = ['shape.md', 'build.md', 'review.md'].map((name) => {
    const body = fs.readFileSync(path.join(knowledgeDir, name), 'utf8');
    for (const expected of [
      'home',
      'Keep navigation minimal and clear',
      'cited/home.png',
      'Users open the dashboard from the top bar.',
      'Primary mark sits on light surfaces.',
      'Tone',
      'Direct and plain language.',
      'brand/kit/mark.png',
    ]) {
      assert.ok(body.includes(expected), `${name} missing ${JSON.stringify(expected)}:\n${body}`);
    }
    assert.ok(/open/i.test(body), `${name} must instruct the reader to open image files:\n${body}`);
    return body;
  });
  assert.equal(bodies[0], bodies[1], 'shape.md and build.md must match');
  assert.equal(bodies[1], bodies[2], 'build.md and review.md must match');
});

Then(prefix + 'no knowledge link is published', function () {
  const link = path.join(this.repoRoot, '.kogen', 'local', 'knowledge');
  let exists = true;
  try {
    fs.lstatSync(link);
  } catch (e) {
    if (e.code === 'ENOENT') exists = false;
    else throw e;
  }
  assert.equal(exists, false, 'expected no .kogen/local/knowledge link to be published');
});

Then(prefix + 'no snapshot directory or knowledge link is written', function () {
  const link = path.join(this.repoRoot, '.kogen', 'local', 'knowledge');
  const snap = path.join(this.repoRoot, '.kogen', 'local', 'knowledge-snapshots', 'r1');
  for (const target of [link, snap]) {
    let exists = true;
    try {
      fs.lstatSync(target);
    } catch (e) {
      if (e.code === 'ENOENT') exists = false;
      else throw e;
    }
    assert.equal(exists, false, `expected ${target} not to exist`);
  }
});

Then(prefix + 'the snapshot contains only the existing pin-mode files', function () {
  const expected = [
    `assets/${this.result.logo_sha256}/logo.png`,
    'knowledge/build.md',
    'knowledge/manifest.json',
    'knowledge/review.md',
    'knowledge/shape.md',
  ].sort();
  assert.deepEqual(this.result.files, expected);
});
