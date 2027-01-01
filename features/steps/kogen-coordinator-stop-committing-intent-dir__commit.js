const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const { When, Then } = require('@cucumber/cucumber');

const driver = './features/steps/kogen-coordinator-stop-committing-intent-dir__driver/main.go';

function runDriver(world, args) {
  const run = spawnSync('go', ['run', driver, ...args], { encoding: 'utf8', timeout: 100000 });
  assert.equal(run.status, 0, `go run ${driver} ${args.join(' ')}: ${run.error || ''}\n${run.stdout}\n${run.stderr}`);
  world.stopCommittingIntentDir = JSON.parse(run.stdout);
}

function unescapeNewlines(text) {
  return text.replace(/\\n/g, '\n');
}

When(/^stop-committing-intent-dir: commit runs with Closes only in \.kogen\/intents\/add-app\/intent\.md$/, { timeout: 110000 }, function () {
  runDriver(this, ['commit-disk-only']);
});

When(/^stop-committing-intent-dir: check-commit-msg runs with Closes only in \.kogen\/intents\/add-app\/intent\.md$/, { timeout: 110000 }, function () {
  runDriver(this, ['check-msg-disk-only']);
});

When('stop-committing-intent-dir: commit runs with Closes {string} in caller Intent and {string} on disk', { timeout: 110000 }, function (caller, disk) {
  runDriver(this, ['commit-caller-intent', caller, disk]);
});

When('stop-committing-intent-dir: commit-paths runs for {string} with {string} present', { timeout: 110000 }, function (_target, _intentFile) {
  runDriver(this, ['commit-paths']);
});

Then('stop-committing-intent-dir: the commit message is {string}', function (want) {
  assert.equal(this.stopCommittingIntentDir.message, unescapeNewlines(want));
});

Then('stop-committing-intent-dir: the commit-msg hook sees {string}', function (want) {
  assert.equal(this.stopCommittingIntentDir.message, unescapeNewlines(want));
});

Then('stop-committing-intent-dir: the committed paths are only {string}', function (want) {
  assert.equal(this.stopCommittingIntentDir.committed, want);
});

Then('stop-committing-intent-dir: the index has no staged paths', function () {
  assert.equal(this.stopCommittingIntentDir.staged, '');
});

When(/^stop-committing-intent-dir: go test \.\/\.\.\. runs$/, { timeout: 180000 }, function () {
  const run = spawnSync('go', ['test', './...'], { encoding: 'utf8', timeout: 170000 });
  this.stopCommittingIntentDirTest = { status: run.status, output: `${run.error || ''}\n${run.stdout}\n${run.stderr}` };
});

Then(/^stop-committing-intent-dir: go test \.\/\.\.\. succeeds$/, function () {
  assert.equal(this.stopCommittingIntentDirTest.status, 0, this.stopCommittingIntentDirTest.output);
});
