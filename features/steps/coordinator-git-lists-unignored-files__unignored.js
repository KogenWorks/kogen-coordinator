const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { Given, Then, After, AfterAll } = require('@cucumber/cucumber');

const slug = 'coordinator-git-lists-unignored-files';
const prefix = slug + ': ';
const repoRoot = path.resolve(__dirname, '../..');

let buildDir;
let binary;
let buildError;

function cleanGitEnv(dir) {
  const env = {};
  for (const [key, value] of Object.entries(process.env)) {
    if (!key.startsWith('GIT_')) env[key] = value;
  }
  env.GIT_CONFIG_GLOBAL = os.devNull;
  env.GIT_CONFIG_NOSYSTEM = '1';
  env.GIT_TERMINAL_PROMPT = '0';
  if (dir) env.GIT_CEILING_DIRECTORIES = path.dirname(dir);
  return env;
}

function runGit(dir, args) {
  const res = spawnSync('git', args, {
    cwd: dir,
    env: cleanGitEnv(dir),
    encoding: 'utf8',
  });
  assert.equal(res.status, 0, `git ${args.join(' ')}: ${res.error || ''}\n${res.stdout}\n${res.stderr}`);
}

function writeFile(dir, relPath, content) {
  const full = path.join(dir, relPath);
  fs.mkdirSync(path.dirname(full), { recursive: true });
  fs.writeFileSync(full, content);
}

function runDriver(dir) {
  if (!binary && !buildError) {
    buildDir = fs.mkdtempSync(path.join(os.tmpdir(), slug + '-driver-'));
    const out = path.join(buildDir, process.platform === 'win32' ? 'driver.exe' : 'driver');
    const driverSrc = path.join('features', 'steps', slug + '__driver', 'main.go');
    const res = spawnSync('go', ['build', '-o', out, driverSrc], {
      cwd: repoRoot,
      encoding: 'utf8',
      timeout: 50000,
    });
    if (res.status !== 0) {
      buildError = new Error(`go build driver failed (status ${res.status}): ${res.error || ''}\n${res.stdout}\n${res.stderr}`);
    } else {
      binary = out;
    }
  }
  if (buildError) throw buildError;
  const res = spawnSync(binary, [dir], {
    cwd: repoRoot,
    env: cleanGitEnv(dir),
    encoding: 'utf8',
    timeout: 25000,
  });
  assert.equal(res.status, 0, `driver failed (status ${res.status}): ${res.error || ''}\n${res.stdout}\n${res.stderr}`);
  return JSON.parse(res.stdout);
}

Given(prefix + 'a temporary Git repository', function () {
  this.repoDir = fs.mkdtempSync(path.join(os.tmpdir(), slug + '-repo-'));
  runGit(this.repoDir, ['init', '-q']);
});

Given(prefix + 'a temporary directory outside any Git repository', function () {
  this.repoDir = fs.mkdtempSync(path.join(os.tmpdir(), slug + '-nonrepo-'));
});

Given(prefix + 'the repository contains a tracked file {string}', function (relPath) {
  writeFile(this.repoDir, relPath, 'tracked\n');
  runGit(this.repoDir, ['add', '--', relPath]);
});

Given(prefix + 'the repository contains an untracked file {string}', function (relPath) {
  writeFile(this.repoDir, relPath, 'untracked\n');
});

Given(prefix + 'the repository contains an untracked file with a newline between {string} and {string}', function (first, second) {
  writeFile(this.repoDir, `${first}\n${second}`, 'newline\n');
});

Given(prefix + 'the repository ignores {string} in {string}', function (pattern, ignoreFile) {
  writeFile(this.repoDir, ignoreFile, `${pattern}\n`);
});

Then(prefix + 'Unignored succeeds with paths', { timeout: 60000 }, function (docString) {
  const actual = runDriver(this.repoDir);
  assert.equal(actual.error, '', `expected no error from Unignored, got: ${actual.error}`);
  assert.deepEqual([...actual.paths].sort(), [...JSON.parse(docString)].sort());
});

Then(prefix + 'Unignored returns an error', { timeout: 60000 }, function () {
  const actual = runDriver(this.repoDir);
  assert.notEqual(actual.error, '', 'expected Unignored to return an error when Git fails');
});

After(function () {
  if (this.repoDir) {
    fs.rmSync(this.repoDir, { recursive: true, force: true });
    this.repoDir = null;
  }
});

AfterAll(function () {
  if (buildDir) {
    fs.rmSync(buildDir, { recursive: true, force: true });
    buildDir = null;
  }
});
