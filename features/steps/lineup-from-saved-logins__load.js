'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const {createHash} = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {Given, When, Then, After} = require('@cucumber/cucumber');

const prefix = 'lineup-from-saved-logins: ';
const repo = path.resolve(__dirname, '../..');
const driver = path.join(__dirname, 'lineup-from-saved-logins__driver/main.go');
const driverSHA256 = 'ed4102e9b60dc5420964a095fe8fbd575078f85bb5ced6e4640ef63417777c56';
const execution = {timeout: 110000};
let binary;

function run(command, args) {
  const r = spawnSync(command, args, {cwd: repo, encoding: 'utf8'});
  assert.equal(r.status, 0, `${command} ${args.join(' ')} failed: ${r.error || ''}\n${r.stdout}${r.stderr}`);
  return r.stdout;
}

function observe(root, home, pathEnv, initRoute) {
  if (!binary) {
    const bytes = fs.readFileSync(driver);
    assert.equal(createHash('sha256').update(bytes).digest('hex'), driverSHA256, 'Go driver differs from its approved SHA-256');
    const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'lineup-saved-logins-driver-'));
    process.on('exit', () => fs.rmSync(scratch, {recursive: true, force: true}));
    const src = path.join(scratch, 'main.go');
    fs.writeFileSync(src, bytes);
    binary = path.join(scratch, 'observe');
    run('go', ['build', '-o', binary, src]);
  }
  return JSON.parse(run(binary, [root, home, pathEnv, initRoute]));
}

function writeFile(root, rel, text) {
  const full = path.join(root, rel);
  fs.mkdirSync(path.dirname(full), {recursive: true});
  fs.writeFileSync(full, text);
}

function makeTempDir(world, tag) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), `lineup-saved-logins-${tag}-`));
  (world.tempDirs ??= []).push(dir);
  return dir;
}

function credentialFixture(name) {
  if (name === 'chatgpt') {
    return JSON.stringify({
      provider: 'chatgpt',
      api_key: 'fixture',
      access_token: 'fixture-access',
      refresh_token: 'fixture-refresh',
      expires_at: 9999999999,
      client_id: 'oaiapp_fixture',
    });
  }
  if (name === 'supergrok') {
    return JSON.stringify({
      provider: 'supergrok',
      api_key: 'fixture',
      access_token: 'fixture-access',
      refresh_token: 'fixture-refresh',
      expires_at: 9999999999,
      client_id: 'fixture-client',
      referrer: 'kogen',
    });
  }
  return JSON.stringify({provider: name, api_key: 'fixture'});
}

After(function () {
  for (const dir of this.tempDirs || []) fs.rmSync(dir, {recursive: true, force: true});
});

Given(prefix + 'a temp repo with a minimal project config and no models files', function () {
  this.repoRoot = makeTempDir(this, 'repo');
  this.binDir = makeTempDir(this, 'bin');
  this.initRoute = '';
  this.agyMarker = '';
  writeFile(this.repoRoot, '.kogen/project.yaml', 'version: 1\n');
});

Given(prefix + 'a temp repo with a minimal project config and {string} naming only build as {string} {string} {string}', function (modelsFile, provider, model, effort) {
  this.repoRoot = makeTempDir(this, 'repo');
  this.binDir = makeTempDir(this, 'bin');
  this.initRoute = '';
  this.agyMarker = '';
  writeFile(this.repoRoot, '.kogen/project.yaml', 'version: 1\n');
  writeFile(this.repoRoot, modelsFile, `models:\n  build: {provider: ${provider}, model: '${model}', effort: ${effort}}\n`);
});

Given(prefix + 'a temp home with no saved logins', function () {
  this.homeDir = makeTempDir(this, 'home');
});

Given(prefix + 'a temp home with saved logins {string}', function (list) {
  this.homeDir = makeTempDir(this, 'home');
  for (const raw of list.split(',')) {
    const name = raw.trim();
    if (!name) continue;
    writeFile(this.homeDir, `.kogen/credentials/${name}.json`, credentialFixture(name));
  }
});

Given(prefix + 'a fake agy executable on PATH', function () {
  this.agyMarker = path.join(this.binDir, 'agy-ran');
  const agy = path.join(this.binDir, 'agy');
  fs.writeFileSync(agy, `#!/bin/sh\necho ran > "${this.agyMarker}"\nexit 99\n`, {mode: 0o755});
});

Given(prefix + 'KOGEN_INIT_ROUTE is set to {string}', function (route) {
  this.initRoute = route;
});

When(prefix + 'LoadConfig loads the project with the session', execution, function () {
  this.result = observe(this.repoRoot, this.homeDir, this.binDir, this.initRoute || '');
});

Then(prefix + 'the loaded roles match:', function (table) {
  assert.equal(this.result.Error, null, `expected no error, got ${JSON.stringify(this.result.Error)}`);
  assert.equal(this.result.Returned, true, 'expected LoadConfig to return a Config');
  const expected = {};
  for (const row of table.hashes()) {
    expected[row.role] = {
      Provider: row.provider || '',
      Model: row.model,
      Effort: row.effort,
      Executor: row.executor || '',
    };
  }
  const actual = {};
  for (const role of Object.keys(expected)) {
    const got = this.result.Roles?.[role] || {};
    actual[role] = {
      Provider: got.Provider || '',
      Model: got.Model || '',
      Effort: got.Effort || '',
      Executor: got.Executor || '',
    };
  }
  assert.deepEqual(actual, expected);
});

Then(prefix + 'the session progress is exactly one line {string}', function (line) {
  assert.deepEqual(this.result.Progress || [], [line]);
});

Then(prefix + 'the session progress is empty', function () {
  assert.deepEqual(this.result.Progress || [], []);
});

Then(prefix + 'no lineup file is written to the repo', function () {
  assert.equal(fs.existsSync(path.join(this.repoRoot, '.kogen/models.yaml')), false, '.kogen/models.yaml must not be written');
  assert.equal(fs.existsSync(path.join(this.repoRoot, '.kogen/local/models.yaml')), false, '.kogen/local/models.yaml must not be written');
});

function assertRefusal(result, cls, reason, exit) {
  assert.equal(result.Returned, false, 'expected no Config on error');
  assert.notEqual(result.Error, null, 'expected an error');
  assert.deepEqual(
    {Class: result.Error.Class, Reason: result.Error.Reason, Exit: result.Error.Exit},
    {Class: cls, Reason: reason, Exit: exit},
    `unexpected error: ${JSON.stringify(result.Error)}`
  );
}

Then(prefix + 'LoadConfig refuses with class {string} reason {string} exit {int}', function (cls, reason, exit) {
  assertRefusal(this.result, cls, reason, exit);
});

Then(prefix + 'LoadConfig refuses with class {string} reason {string} exit {int} mentioning {string}', function (cls, reason, exit, terms) {
  assertRefusal(this.result, cls, reason, exit);
  const combined = [this.result.Error.Detail || '', ...(this.result.Error.Lines || [])].join('\n');
  for (const raw of terms.split(',')) {
    const term = raw.trim();
    assert.ok(combined.includes(term), `expected error to mention ${JSON.stringify(term)}, got:\n${combined}`);
  }
});

Then(prefix + 'the fake agy executable was not run', function () {
  assert.ok(this.agyMarker, 'fake agy was not configured');
  assert.equal(fs.existsSync(this.agyMarker), false, 'LoadConfig must not execute agy');
});
