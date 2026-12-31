const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const { When, Then } = require('@cucumber/cucumber');

const driver = './features/steps/coordinator-spec-only-exclude-runs-v4__driver/main.go';

function observe(world, name, mode) {
  const run = spawnSync('go', ['run', driver, name, mode], { encoding: 'utf8', timeout: 100000 });
  assert.equal(run.status, 0, `go run ${driver} ${name} ${mode}: ${run.error || ''}\n${run.stdout}\n${run.stderr}`);
  world.observations = world.observations || {};
  world.observations[mode] = JSON.parse(run.stdout);
}

When('coordinator-spec-only-exclude-runs-v4: the {word} operation runs with {word} run artifacts', { timeout: 110000 }, function (name, mode) {
  observe(this, name, mode);
});

Then('coordinator-spec-only-exclude-runs-v4: the {word} observation is:', function (mode, text) {
  assert.deepStrictEqual(this.observations[mode], JSON.parse(text), `${mode} observation: got ${JSON.stringify(this.observations[mode])}, want ${text}`);
});

When('coordinator-spec-only-exclude-runs-v4: the tests {string} run in {string}', { timeout: 110000 }, function (names, packages) {
  this.tests = names.split(' ');
  const args = ['test', '-count=1', '-json', '-run', `^(${this.tests.join('|')})$`, ...packages.split(' ')];
  const run = spawnSync('go', args, { encoding: 'utf8', timeout: 100000, maxBuffer: 64 * 1024 * 1024 });
  this.command = `go ${args.join(' ')}`;
  this.status = run.status;
  this.events = (run.stdout || '').split('\n').filter((line) => line.startsWith('{')).map((line) => JSON.parse(line));
  this.output = `${run.error || ''}\n${run.stderr}`;
});

Then('coordinator-spec-only-exclude-runs-v4: each of those tests passes', function () {
  for (const name of this.tests) {
    const actions = this.events.filter((event) => event.Test === name).map((event) => event.Action);
    assert.ok(actions.includes('pass'), `test ${name}: got ${actions.join(',') || 'absent or zero times run'}, want pass; ${this.command}\n${this.output}`);
  }
  assert.equal(this.status, 0, `tests ${this.tests.join(' ')}: ${this.command} exited ${this.status}, want 0\n${this.output}`);
});
