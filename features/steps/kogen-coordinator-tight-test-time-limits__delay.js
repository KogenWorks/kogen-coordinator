const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawn, spawnSync } = require('node:child_process');
const { When, Then, After } = require('@cucumber/cucumber');

const PREFIX = 'kogen-coordinator-tight-test-time-limits:';

function processTable() {
  const table = new Map();
  for (const name of fs.readdirSync('/proc')) {
    if (!/^\d+$/.test(name)) continue;
    try {
      const stat = fs.readFileSync(`/proc/${name}/stat`, 'utf8');
      const parent = Number(stat.slice(stat.lastIndexOf(')') + 2).split(' ')[1]);
      const command = fs.readFileSync(`/proc/${name}/cmdline`, 'utf8');
      table.set(Number(name), { parent, command });
    } catch (_) {}
  }
  return table;
}

function hangingSleepsUnder(root) {
  const table = processTable();
  const descends = pid => {
    for (let p = table.get(pid); p; p = table.get(p.parent)) if (p.parent === root) return true;
    return false;
  };
  return [...table.keys()].filter(pid => table.get(pid).command === 'sleep\u0000600\u0000' && descends(pid));
}

async function runDelayed(world, seconds, maxDelays) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'delayed-git-tests-'));
  world.tightLimitsDir = dir;
  const binary = path.join(dir, 'git.test');
  const build = spawnSync('go', ['test', '-c', '-o', binary, './git'], { encoding: 'utf8' });
  assert.equal(build.status, 0, `go test -c: ${build.stdout}${build.stderr}`);
  const child = spawn(binary, ['-test.timeout=8m'], { cwd: 'git', stdio: ['ignore', 'pipe', 'pipe'] });
  let output = '';
  child.stdout.on('data', data => { output += data; });
  child.stderr.on('data', data => { output += data; });
  const seen = new Set();
  let delayed = 0;
  let resume = null;
  const watch = setInterval(() => {
    if (resume || delayed >= maxDelays) return;
    const fresh = hangingSleepsUnder(child.pid).filter(pid => !seen.has(pid));
    if (fresh.length === 0) return;
    fresh.forEach(pid => seen.add(pid));
    delayed++;
    child.kill('SIGSTOP');
    resume = setTimeout(() => { child.kill('SIGCONT'); resume = null; }, seconds * 1000);
  }, 20);
  const status = await new Promise(resolve => child.on('close', resolve));
  clearInterval(watch);
  clearTimeout(resume);
  world.tightLimits = { status, output, delayed };
}

After(function() {
  if (this.tightLimitsDir) fs.rmSync(this.tightLimitsDir, { recursive: true, force: true });
});

When(`${PREFIX} the git tests run with every hanging command delayed by {int} seconds`, { timeout: 600000 }, async function(seconds) {
  await runDelayed(this, seconds, Infinity);
});

When(`${PREFIX} the git tests run with the first hanging command delayed by {int} seconds`, { timeout: 600000 }, async function(seconds) {
  await runDelayed(this, seconds, 1);
});

Then(`${PREFIX} at least {int} hanging commands were delayed`, function(count) {
  assert.ok(this.tightLimits.delayed >= count, `got ${this.tightLimits.delayed} delayed commands, want at least ${count}`);
});

Then(`${PREFIX} the git tests pass`, function() {
  assert.equal(this.tightLimits.status, 0, this.tightLimits.output);
});

function goDurationSeconds(text) {
  const unit = { h: 3600, m: 60, s: 1 };
  return [...text.matchAll(/([\d.]+)([hms])/g)].reduce((sum, [, n, u]) => sum + Number(n) * unit[u], 0);
}

Then(`${PREFIX} the git tests fail on an upper bound below {int} seconds`, function(limit) {
  const { status, output, delayed } = this.tightLimits;
  assert.equal(delayed, 1, `got ${delayed} delayed commands, want 1`);
  assert.notEqual(status, 0, `got passing git tests, want a failure:\n${output}`);
  const bound = output.match(/returned after \S+, want between \S+ and (\S+)/);
  assert.ok(bound, `got no upper bound failure, want one:\n${output}`);
  const seconds = goDurationSeconds(bound[1]);
  assert.ok(seconds < limit, `got upper bound ${seconds} s, want below ${limit} s`);
});

When(`${PREFIX} all Go tests run`, { timeout: 600000 }, function() {
  const run = spawnSync('go', ['test', '-count=1', './...'], { env: { ...process.env, GOFLAGS: '-trimpath' }, encoding: 'utf8', maxBuffer: 64 << 20 });
  this.tightLimitsSuite = { status: run.status, output: `${run.stdout}${run.stderr}` };
});

Then(`${PREFIX} all Go tests pass`, function() {
  assert.equal(this.tightLimitsSuite.status, 0, this.tightLimitsSuite.output);
});
