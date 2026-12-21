'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {Given, When, Then, After} = require('@cucumber/cucumber');

const PREFIX = 'acceptance-run-limit-setting: ';
const REPO = path.resolve(__dirname, '..', '..');
const DRIVER_SRC = path.join(__dirname, 'acceptance-run-limit-setting__driver', 'main.go');

let driverBin;
function driver() {
  if (driverBin) return driverBin;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'acceptance-run-limit-setting-driver-'));
  process.on('exit', () => fs.rmSync(dir, {recursive: true, force: true}));
  const bin = path.join(dir, 'driver');
  const r = spawnSync('go', ['build', '-o', bin, DRIVER_SRC], {cwd: REPO, encoding: 'utf8', timeout: 110000});
  assert.equal(r.status, 0, `go build ${DRIVER_SRC} exited ${r.status} ${r.error || ''}:\n${r.stdout}${r.stderr}`);
  driverBin = bin;
  return bin;
}

function isolatedEnv(home) {
  const env = {};
  for (const [k, v] of Object.entries(process.env)) {
    if (k.startsWith('GIT_') || k.startsWith('KOGEN_') || k === 'EMAIL') continue;
    env[k] = v;
  }
  return Object.assign(env, {HOME: home, GIT_CONFIG_GLOBAL: '/dev/null', GIT_CONFIG_NOSYSTEM: '1', GIT_TERMINAL_PROMPT: '0'});
}

function durationNs(text) {
  const m = /^([0-9]+)([smh])$/.exec(text);
  assert.ok(m, `unexpected duration literal in feature: ${text}`);
  const n = Number(m[1]);
  const unit = m[2] === 's' ? 1e9 : m[2] === 'm' ? 60e9 : 3600e9;
  return n * unit;
}

function checkBoth(world, fn) {
  assert.ok(world.arlsResult, 'no driver result: When step did not run');
  for (const loader of ['parse', 'load']) {
    fn(loader, world.arlsResult[loader]);
  }
}

After(function () {
  if (this.arlsBase) fs.rmSync(this.arlsBase, {recursive: true, force: true});
});

Given(PREFIX + 'a temporary project with configuration:', function (text) {
  this.arlsBase = fs.mkdtempSync(path.join(os.tmpdir(), 'acceptance-run-limit-setting-'));
  this.arlsRoot = path.join(this.arlsBase, 'project');
  this.arlsHome = path.join(this.arlsBase, 'home');
  fs.mkdirSync(path.join(this.arlsRoot, '.kogen'), {recursive: true});
  fs.mkdirSync(this.arlsHome, {recursive: true});
  fs.writeFileSync(path.join(this.arlsRoot, '.kogen', 'project.yaml'), text + '\n');
});

When(PREFIX + 'ParseConfig and LoadConfig read the project configuration', {timeout: 115000}, function () {
  const r = spawnSync(driver(), [this.arlsRoot], {
    cwd: this.arlsRoot,
    env: isolatedEnv(this.arlsHome),
    encoding: 'utf8',
    timeout: 60000,
  });
  assert.equal(r.status, 0, `driver exited ${r.status} ${r.error || ''}:\n${r.stdout}${r.stderr}`);
  this.arlsResult = JSON.parse(r.stdout);
});

Then(PREFIX + 'both loaders return an Acceptance limit of {string} not marked explicit', function (dur) {
  const wantNs = durationNs(dur);
  checkBoth(this, (loader, res) => {
    assert.equal(res.error, null, `${loader} returned unexpected error: ${JSON.stringify(res.error)}`);
    assert.ok(res.config && res.config.acceptance, `${loader} returned no Acceptance: ${JSON.stringify(res)}`);
    const a = res.config.acceptance;
    assert.equal(a.has_duration, true, `${loader} Acceptance lacks an exported time.Duration field: ${JSON.stringify(a)}`);
    assert.equal(a.has_explicit, true, `${loader} Acceptance lacks an exported explicit-setting bool field: ${JSON.stringify(a)}`);
    assert.equal(a.duration_ns, wantNs, `${loader} Acceptance duration = ${a.duration_ns}ns, want ${wantNs}ns (${dur})`);
    assert.equal(a.explicit, false, `${loader} Acceptance explicit flag = ${a.explicit}, want false`);
  });
});

Then(PREFIX + 'both loaders keep run, steps_dir, setup, fix, checks, protect and default models unchanged', function () {
  checkBoth(this, (loader, res) => {
    assert.equal(res.error, null, `${loader} returned unexpected error: ${JSON.stringify(res.error)}`);
    const c = res.config;
    assert.ok(c && c.acceptance, `${loader} returned no config/acceptance`);
    assert.equal(c.acceptance.run, 'npx cucumber --format message:$KOGEN_ACCEPTANCE_REPORT', `${loader} run`);
    assert.equal(c.acceptance.steps_dir, 'features/steps', `${loader} steps_dir`);
    assert.equal(c.acceptance_configured, true, `${loader} acceptance_configured`);
    assert.deepEqual(c.setup, ['deps-get', 'npm-install'], `${loader} setup`);
    assert.deepEqual(c.fix, ['fmt-fix'], `${loader} fix`);
    assert.deepEqual(c.checks, [{name: 'unit', run: 'run-unit'}, {name: 'lint', run: 'run-lint'}], `${loader} checks`);
    assert.deepEqual(c.protect, ['.credo.exs', 'config/**/*.yaml'], `${loader} protect`);
    assert.deepEqual(c.models, this.arlsResult.default_models, `${loader} models`);
  });
});

Then(PREFIX + 'both loaders return an Acceptance limit of {string} marked explicit', function (dur) {
  const wantNs = durationNs(dur);
  checkBoth(this, (loader, res) => {
    assert.equal(res.error, null, `${loader} returned unexpected error: ${JSON.stringify(res.error)}`);
    assert.ok(res.config && res.config.acceptance, `${loader} returned no Acceptance: ${JSON.stringify(res)}`);
    const a = res.config.acceptance;
    assert.equal(a.has_duration, true, `${loader} Acceptance lacks an exported time.Duration field: ${JSON.stringify(a)}`);
    assert.equal(a.has_explicit, true, `${loader} Acceptance lacks an exported explicit-setting bool field: ${JSON.stringify(a)}`);
    assert.equal(a.duration_ns, wantNs, `${loader} Acceptance duration = ${a.duration_ns}ns, want ${wantNs}ns (${dur})`);
    assert.equal(a.explicit, true, `${loader} Acceptance explicit flag = ${a.explicit}, want true`);
  });
});

Then(PREFIX + 'both loaders return no Acceptance limit marked explicit and distinct from the default', function () {
  const def = this.arlsResult.default_acceptance;
  assert.ok(def, 'driver did not return default_acceptance');
  checkBoth(this, (loader, res) => {
    assert.equal(res.error, null, `${loader} returned unexpected error: ${JSON.stringify(res.error)}`);
    assert.ok(res.config && res.config.acceptance, `${loader} returned no Acceptance: ${JSON.stringify(res)}`);
    const a = res.config.acceptance;
    assert.equal(a.has_duration, true, `${loader} Acceptance lacks an exported time.Duration field: ${JSON.stringify(a)}`);
    assert.equal(a.has_explicit, true, `${loader} Acceptance lacks an exported explicit-setting bool field: ${JSON.stringify(a)}`);
    assert.equal(a.duration_ns, 0, `${loader} Acceptance duration for none = ${a.duration_ns}ns, want 0`);
    assert.equal(a.explicit, true, `${loader} Acceptance explicit flag for none = ${a.explicit}, want true`);
    assert.notEqual(a.duration_ns, def.duration_ns, `${loader} none duration matches default duration (${def.duration_ns}ns)`);
    assert.notEqual(a.explicit, def.explicit, `${loader} none explicit flag matches default (${def.explicit})`);
  });
});

Then(PREFIX + 'both loaders refuse the configuration with {string}, exit {int}, line {int}, and a message naming {string} and the accepted forms', function (code, exitCode, lineNum, keyName) {
  const [wantClass, wantReason] = code.split('/');
  const wantDetail = path.join(this.arlsRoot, '.kogen', 'project.yaml');
  checkBoth(this, (loader, res) => {
    assert.equal(res.config, null, `${loader} succeeded instead of refusing: ${JSON.stringify(res.config)}`);
    const e = res.error;
    assert.ok(e, `${loader} returned no error`);
    assert.equal(e.class, wantClass, `${loader} error class: ${JSON.stringify(e)}`);
    assert.equal(e.reason, wantReason, `${loader} error reason: ${JSON.stringify(e)}`);
    assert.equal(e.exit, exitCode, `${loader} error exit: ${JSON.stringify(e)}`);
    assert.equal(e.detail, wantDetail, `${loader} error detail: ${JSON.stringify(e)}`);
    assert.equal(e.lines.length, 1, `${loader} error lines: ${JSON.stringify(e.lines)}`);
    const line = e.lines[0];
    assert.ok(line.startsWith(`line ${lineNum}: `), `${loader} line ${JSON.stringify(line)} does not start with "line ${lineNum}: "`);
    assert.ok(line.includes(keyName), `${loader} line ${JSON.stringify(line)} does not name ${keyName}`);
    assert.ok(/\bnone\b/i.test(line) && /(duration|45m|90s|2h|\bs\b|\bm\b|\bh\b)/i.test(line),
      `${loader} line ${JSON.stringify(line)} does not name the accepted forms`);
  });
});
