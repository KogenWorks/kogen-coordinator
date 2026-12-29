'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {Given, When, Then} = require('@cucumber/cucumber');

const prefix = 'pin-studio-rules-in-knowledge: ';
const repo = path.resolve(__dirname, '../..');
const driver = path.join(__dirname, 'pin-studio-rules-in-knowledge__driver/main.go');
const execution = {timeout: 110000};
const emptyArraySHA256 = '4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945';
const hexSHA256 = /^[0-9a-f]{64}$/;
let binary;

function run(command, args, opts = {}) {
  const r = spawnSync(command, args, {cwd: repo, encoding: 'utf8', ...opts});
  assert.equal(r.status, 0, `${command} ${args.join(' ')} failed: ${r.error || ''}\n${r.stdout}${r.stderr}`);
  return r.stdout;
}

function runDriver(mode) {
  if (!binary) {
    assert.equal(fs.existsSync(driver), true, `missing Go driver at ${driver}`);
    const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'pin-studio-rules-driver-'));
    process.on('exit', () => fs.rmSync(scratch, {recursive: true, force: true}));
    const src = path.join(scratch, 'main.go');
    fs.writeFileSync(src, fs.readFileSync(driver));
    binary = path.join(scratch, 'driver');
    run('go', ['build', '-o', binary, src]);
  }
  return JSON.parse(run(binary, [mode]));
}

function assertPhaseHasR1BeforeCanon(name, body) {
  const rulesIdx = body.indexOf('## Studio rules');
  const canonIdx = body.indexOf('## Canon guidance');
  assert.ok(rulesIdx >= 0, `${name} missing ## Studio rules:\n${body}`);
  assert.ok(canonIdx > rulesIdx, `${name} must place ## Studio rules before ## Canon guidance:\n${body}`);
  assert.ok(/advisory/i.test(body.slice(rulesIdx, canonIdx)), `${name} Studio rules section must state advisory guidance:\n${body}`);
  const firstIdx = body.indexOf('rule-alpha', rulesIdx);
  const secondIdx = body.indexOf('rule-beta', rulesIdx);
  assert.ok(firstIdx > rulesIdx, `${name} missing rule-alpha:\n${body}`);
  assert.ok(secondIdx > firstIdx, `${name} rules out of order (rule-beta before rule-alpha):\n${body}`);
  for (const needle of [
    'rule-alpha',
    '1',
    'product',
    'topic-a',
    'Almir',
    'r1 alpha rule text',
    'rule-beta',
    '2',
    'repo',
    'topic-b',
    'Team',
    'r1 beta rule text',
  ]) {
    assert.ok(body.includes(needle), `${name} missing ${JSON.stringify(needle)}:\n${body}`);
  }
  assert.equal(body.includes('r2 updated rule text'), false, `${name} unexpectedly contains r2 text:\n${body}`);
}

Given(prefix + 'a stand-in Studio server serving rules r1 then flipping to r2', function () {
  this.driverMode = 'intake-resume-fresh';
});

Given(prefix + 'a stand-in Studio server serving an empty rules list', function () {
  this.driverMode = 'empty-and-omitted';
});

Given(prefix + 'a completed r1 intake snapshot', function () {
  this.driverMode = 'resume-failures';
});

Given(prefix + 'stand-in Studio refusal cases for Repo intake', function () {
  this.driverMode = 'refusals';
});

Given(prefix + 'the repository checkout is ready', function () {
  assert.equal(fs.existsSync(path.join(repo, '.kogen/project.yaml')), true, 'expected .kogen/project.yaml to exist');
});

When(prefix + 'Prepare runs at intake, resumes after Studio flips to r2, and runs on a fresh checkout', execution, function () {
  this.result = runDriver(this.driverMode);
});

When(prefix + 'Prepare runs with Repo set and then with Repo omitted', execution, function () {
  this.result = runDriver(this.driverMode);
});

When(prefix + 'Resume runs with changed Repo, omitted Repo, and a tampered phase file', execution, function () {
  this.result = runDriver(this.driverMode);
});

When(prefix + 'Prepare runs against each refusal case', execution, function () {
  this.result = runDriver(this.driverMode);
});

When(prefix + 'the following shell command runs', execution, function (command) {
  const cmd = command.trim();
  const r = spawnSync('sh', ['-c', cmd], {cwd: repo, encoding: 'utf8', timeout: 105000});
  this.lastCommand = cmd;
  this.lastStatus = r.status;
  this.lastOutput = `${r.stdout || ''}${r.stderr || ''}`.trim();
  this.lastError = r.error ? r.error.message : null;
});

When(prefix + 'the historical rules driver main.go files are inspected', function () {
  const targets = [
    'features/steps/rules-cancelled-context-before-token__driver/main.go',
    'features/steps/rules-reject-duplicate-json-keys__driver/main.go',
  ];
  this.driverHeaders = targets.map((rel) => ({
    path: rel,
    text: fs.readFileSync(path.join(repo, rel), 'utf8'),
  }));
});

Then(prefix + 'intake pins r1 in shape.md, build.md, review.md before Canon guidance and records repo and rules_sha256 in manifest.json', function () {
  assert.equal(this.result.has_repo_field, true, 'knowledge.Request must expose Repo');
  assert.equal(this.result.intake_err, '', `expected intake to succeed, got: ${this.result.intake_err}`);
  assert.equal(this.result.intake_rules_calls, 1, `expected 1 studio_workflow rules call at intake, got ${this.result.intake_rules_calls}`);
  for (const phase of ['shape', 'build', 'review']) {
    assertPhaseHasR1BeforeCanon(`${phase}.md`, this.result[`intake_${phase}`]);
  }
  const manifest = JSON.parse(this.result.intake_manifest);
  assert.equal(manifest.repo, 'kogen-coordinator');
  assert.match(manifest.rules_sha256 || '', hexSHA256, `expected 64-char hex rules_sha256, got: ${manifest.rules_sha256}`);
});

Then(prefix + 'Resume makes zero studio_workflow rules calls and keeps r1', function () {
  assert.equal(this.result.has_repo_field, true, 'knowledge.Request must expose Repo');
  assert.equal(this.result.resume_err, '', `expected Resume to succeed, got: ${this.result.resume_err}`);
  assert.equal(this.result.resume_digest, this.result.intake_digest, 'Resume digest must match intake digest');
  assert.equal(this.result.resume_rules_calls, 0, `expected 0 studio_workflow rules calls on Resume, got ${this.result.resume_rules_calls}`);
  for (const phase of ['shape', 'build', 'review']) {
    assertPhaseHasR1BeforeCanon(`resume ${phase}.md`, this.result[`resume_${phase}`]);
  }
  assert.equal(this.result.resume_manifest, this.result.intake_manifest, 'manifest.json must stay unchanged on Resume');
});

Then(prefix + 'the fresh checkout pins r2', function () {
  assert.equal(this.result.has_repo_field, true, 'knowledge.Request must expose Repo');
  assert.equal(this.result.fresh_err, '', `expected fresh checkout intake to succeed, got: ${this.result.fresh_err}`);
  assert.equal(this.result.fresh_rules_calls, 1, `expected 1 studio_workflow rules call on fresh checkout, got ${this.result.fresh_rules_calls}`);
  for (const phase of ['shape', 'build', 'review']) {
    const body = this.result[`fresh_${phase}`];
    assert.ok(body.includes('## Studio rules'), `fresh ${phase}.md missing ## Studio rules:\n${body}`);
    assert.ok(body.includes('r2 updated rule text'), `fresh ${phase}.md missing r2 text:\n${body}`);
    assert.equal(body.includes('r1 alpha rule text'), false, `fresh ${phase}.md still has r1 text:\n${body}`);
  }
  const intakeManifest = JSON.parse(this.result.intake_manifest);
  const freshManifest = JSON.parse(this.result.fresh_manifest);
  assert.equal(freshManifest.repo, 'kogen-coordinator');
  assert.match(freshManifest.rules_sha256 || '', hexSHA256);
  assert.notEqual(freshManifest.rules_sha256, intakeManifest.rules_sha256, 'r2 rules_sha256 must differ from r1');
});

Then(prefix + 'empty rules record repo and the empty-array rules_sha256 without a Studio rules section', function () {
  assert.equal(this.result.has_repo_field, true, 'knowledge.Request must expose Repo');
  assert.equal(this.result.empty_err, '', `expected empty rules intake to succeed, got: ${this.result.empty_err}`);
  const manifest = JSON.parse(this.result.empty_manifest);
  assert.equal(manifest.repo, 'kogen-coordinator');
  assert.equal(manifest.rules_sha256, emptyArraySHA256);
  for (const phase of ['shape', 'build', 'review']) {
    const body = this.result[`empty_${phase}`];
    assert.equal(body.includes('## Studio rules'), false, `empty rules ${phase}.md unexpectedly included ## Studio rules:\n${body}`);
  }
});

Then(prefix + 'omitted Repo makes zero studio_workflow rules calls and omits repo and rules_sha256 from manifest.json', function () {
  assert.equal(this.result.has_repo_field, true, 'knowledge.Request must expose Repo');
  assert.equal(this.result.omitted_err, '', `expected omitted Repo intake to succeed, got: ${this.result.omitted_err}`);
  assert.equal(this.result.omitted_rules_calls, 0, `expected 0 studio_workflow rules calls when Repo is empty, got ${this.result.omitted_rules_calls}`);
  const manifest = JSON.parse(this.result.omitted_manifest);
  assert.equal('repo' in manifest, false, `manifest unexpectedly included repo: ${this.result.omitted_manifest}`);
  assert.equal('rules_sha256' in manifest, false, `manifest unexpectedly included rules_sha256: ${this.result.omitted_manifest}`);
});

Then(prefix + 'changed Repo, omitted Repo, and tampered phase file each fail closed on Resume', function () {
  assert.equal(this.result.has_repo_field, true, 'knowledge.Request must expose Repo');
  assert.equal(this.result.intake_err, '', `expected initial intake to succeed, got: ${this.result.intake_err}`);
  assert.notEqual(this.result.changed_repo_err, '', 'expected changed Repo on Resume to fail');
  assert.notEqual(this.result.omitted_repo_err, '', 'expected omitted Repo on Resume to fail');
  assert.notEqual(this.result.tampered_err, '', 'expected tampered phase file on Resume to fail');
});

Then(prefix + 'every refusal case fails closed without publishing knowledge or leaking the token', function () {
  assert.equal(this.result.has_repo_field, true, 'knowledge.Request must expose Repo');
  const cases = this.result.cases || [];
  assert.ok(cases.length >= 15, `expected at least 15 refusal cases, got ${cases.length}`);
  for (const c of cases) {
    assert.notEqual(c.err, '', `refusal case ${c.name} unexpectedly succeeded`);
    assert.equal(c.published, false, `refusal case ${c.name} published .kogen/local/knowledge`);
    assert.equal(c.leaked_token, false, `refusal case ${c.name} leaked token in error: ${c.err}`);
    if (c.name === 'missing-studio') {
      assert.ok(
        c.err.includes('Studio workspace and product required'),
        `missing-studio error must state Studio workspace and product required, got: ${c.err}`
      );
    }
  }
});

Then(prefix + 'the command succeeds with exit status {int}', function (expectedStatus) {
  assert.equal(this.lastError, null, `command errored: ${this.lastError}`);
  assert.equal(
    this.lastStatus,
    expectedStatus,
    `command exited with ${this.lastStatus}, want ${expectedStatus}\noutput:\n${this.lastOutput}`
  );
});

Then(prefix + 'both historical rules driver main.go files start with \\/\\/go:build ignore before package main', function () {
  assert.equal(this.driverHeaders.length, 2);
  for (const item of this.driverHeaders) {
    assert.ok(
      item.text.startsWith('//go:build ignore\n\npackage main\n'),
      `${item.path} does not start with //go:build ignore followed by a blank line and package main`
    );
  }
});
