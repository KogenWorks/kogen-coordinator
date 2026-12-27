const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { Before, Given, When, Then, AfterAll } = require('@cucumber/cucumber');

let builtDriver = null;
let driverTempDir = null;

function ensureDriver() {
  if (builtDriver) {
    return builtDriver;
  }
  driverTempDir = fs.mkdtempSync(path.join(os.tmpdir(), 'added-comments-driver-'));
  const binPath = path.join(driverTempDir, 'driver');
  const srcPath = path.join('features', 'steps', 'added-comments-are-found__driver', 'main.go');
  const res = spawnSync('go', ['build', '-o', binPath, srcPath], {
    cwd: process.cwd(),
    encoding: 'utf8',
    env: process.env,
    maxBuffer: 10 * 1024 * 1024,
  });
  if (res.error) {
    builtDriver = { binPath: null, error: `failed to run go build: ${res.error.message}` };
  } else if (res.status !== 0) {
    builtDriver = {
      binPath: null,
      error: `go build ${srcPath} exited ${res.status}:\n${res.stdout || ''}${res.stderr || ''}`,
    };
  } else {
    builtDriver = { binPath, error: null };
  }
  return builtDriver;
}

AfterAll(function () {
  if (driverTempDir) {
    fs.rmSync(driverTempDir, { recursive: true, force: true });
    driverTempDir = null;
    builtDriver = null;
  }
});

function runDriver(payload) {
  const driver = ensureDriver();
  if (driver.error) {
    return { error: driver.error, data: null };
  }
  const res = spawnSync(driver.binPath, [], {
    cwd: process.cwd(),
    input: JSON.stringify(payload),
    encoding: 'utf8',
    env: process.env,
    maxBuffer: 10 * 1024 * 1024,
  });
  if (res.error) {
    return { error: `failed to run driver: ${res.error.message}`, data: null };
  }
  if (res.status !== 0) {
    return {
      error: `driver exited ${res.status}:\n${res.stdout || ''}${res.stderr || ''}`,
      data: null,
    };
  }
  return { error: null, data: JSON.parse(res.stdout) };
}

Before(function () {
  this.addedCommentsState = {
    before: {},
    after: {},
    exclude: [],
    permissionText: '',
    compareResult: null,
    permResult: null,
  };
});

Given('added-comments-are-found: a before file {string} with:', function (filePath, docString) {
  this.addedCommentsState.before[filePath] = docString.endsWith('\n') ? docString : `${docString}\n`;
});

Given('added-comments-are-found: an after file {string} with:', function (filePath, docString) {
  this.addedCommentsState.after[filePath] = docString.endsWith('\n') ? docString : `${docString}\n`;
});

Given('added-comments-are-found: excluded path {string}', function (excludePath) {
  this.addedCommentsState.exclude.push(excludePath);
});

Given('added-comments-are-found: permission text:', function (docString) {
  this.addedCommentsState.permissionText = docString.endsWith('\n') ? docString : `${docString}\n`;
});

When('added-comments-are-found: I compare the trees for added comments', function () {
  const s = this.addedCommentsState;
  s.compareResult = runDriver({
    mode: 'added-comments',
    before: s.before,
    after: s.after,
    exclude: s.exclude,
    permission_text: s.permissionText,
  });
});

When('added-comments-are-found: I parse permissions and compare the trees for added comments', function () {
  const s = this.addedCommentsState;
  s.permResult = runDriver({
    mode: 'permissions',
    permission_text: s.permissionText,
  });
  s.compareResult = runDriver({
    mode: 'added-comments',
    before: s.before,
    after: s.after,
    exclude: s.exclude,
    permission_text: s.permissionText,
  });
});

Then('added-comments-are-found: the added comments are:', function (dataTable) {
  const res = this.addedCommentsState.compareResult;
  assert.ok(res, 'expected added-comments comparison to have run');
  assert.equal(res.error, null, res.error || '');
  const got = (res.data.comments || []).map((c) => `${c.Path}:${c.Line}`);
  const want = dataTable.hashes().map((row) => `${row.path}:${row.line}`);
  assert.deepEqual(got, want);
});

Then('added-comments-are-found: the parsed permissions are:', function (dataTable) {
  const res = this.addedCommentsState.permResult;
  assert.ok(res, 'expected permission parsing to have run');
  assert.equal(res.error, null, res.error || '');
  const got = (res.data.permissions || []).map((p) => ({
    line: String(p.Line),
    path: p.Path,
    reason: p.Reason,
  }));
  const want = dataTable.hashes().map((row) => ({
    line: row.line,
    path: row.path,
    reason: row.reason,
  }));
  assert.deepEqual(got, want);
});

Then('added-comments-are-found: the permission mistake lines are {string}', function (expected) {
  const res = this.addedCommentsState.permResult;
  assert.ok(res, 'expected permission parsing to have run');
  assert.equal(res.error, null, res.error || '');
  const got = (res.data.mistakes || []).map((m) => String(m.Line)).join(',');
  assert.equal(got, expected);
});
