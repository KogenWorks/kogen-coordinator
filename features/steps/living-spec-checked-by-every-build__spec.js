const { Given, When, Then } = require('@cucumber/cucumber');
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

function listFiles(dir, ext) {
  if (!fs.existsSync(dir)) return [];
  return fs
    .readdirSync(dir)
    .filter((name) => name.endsWith(ext))
    .sort()
    .map((name) => path.join(dir, name));
}

function copyTree(src, dst) {
  fs.mkdirSync(dst, { recursive: true });
  for (const entry of fs.readdirSync(src, { withFileTypes: true })) {
    if (entry.name === '.git') continue;
    const srcPath = path.join(src, entry.name);
    const dstPath = path.join(dst, entry.name);
    if (entry.name === '.kogen') {
      fs.mkdirSync(dstPath, { recursive: true });
      for (const kEntry of fs.readdirSync(srcPath, { withFileTypes: true })) {
        if (kEntry.name === 'local') continue;
        fs.cpSync(path.join(srcPath, kEntry.name), path.join(dstPath, kEntry.name), {
          recursive: true,
        });
      }
      continue;
    }
    fs.cpSync(srcPath, dstPath, { recursive: true });
  }
}

function snapshotTree(root) {
  const map = new Map();
  function walk(dir, relBase) {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const rel = relBase ? `${relBase}/${entry.name}` : entry.name;
      if (rel === '.git' || rel === '.kogen/local') continue;
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        map.set(rel, 'dir');
        walk(full, rel);
      } else {
        const st = fs.lstatSync(full);
        map.set(rel, `file:${st.size}:${st.mtimeMs}`);
      }
    }
  }
  walk(root, '');
  return map;
}

function diffSnapshots(before, after) {
  const diffs = [];
  for (const [k, v] of before.entries()) {
    if (!after.has(k)) diffs.push(`removed: ${k}`);
    else if (after.get(k) !== v) diffs.push(`changed: ${k}`);
  }
  for (const k of after.keys()) {
    if (!before.has(k)) diffs.push(`added: ${k}`);
  }
  return diffs;
}

function applyFault(workDir, fault) {
  const featureFiles = listFiles(path.join(workDir, 'spec', 'features'), '.feature');
  const proseFiles = listFiles(path.join(workDir, 'spec', 'prose'), '.md');
  assert.ok(featureFiles.length > 0, `expected feature files under spec/features for fault "${fault}"`);

  if (fault === 'promise without a scenario') {
    assert.ok(proseFiles.length > 0, 'expected prose files under spec/prose');
    const allFeatures = featureFiles.map((f) => fs.readFileSync(f, 'utf8')).join('\n');
    for (const pf of proseFiles) {
      const content = fs.readFileSync(pf, 'utf8');
      for (const line of content.split('\n')) {
        const m = line.match(/^([-*\s]*)([A-Za-z][A-Za-z0-9_.-]*\d+)/);
        if (m && allFeatures.includes(m[2])) {
          const id = m[2];
          const orphanId = id.replace(/\d+$/, '99999');
          const finalId = allFeatures.includes(orphanId) ? `${id}-ORPHAN-99999` : orphanId;
          const newLine = line.replace(id, finalId);
          fs.writeFileSync(pf, `${content.trimEnd()}\n${newLine}\n`);
          return;
        }
      }
    }
    throw new Error('could not locate a promise line matching a scenario ID in spec/prose/*.md');
  }

  if (fault === 'scenario without Then') {
    for (const ff of featureFiles) {
      const content = fs.readFileSync(ff, 'utf8');
      const givenLine = content
        .split('\n')
        .find((l) => /^\s*Given\s+/.test(l) && !l.includes('<') && !l.includes('>'));
      if (givenLine) {
        fs.writeFileSync(
          ff,
          `${content.trimEnd()}\n\n  Scenario: Synthetic scenario without assertion\n    ${givenLine.trim()}\n`
        );
        return;
      }
    }
    throw new Error('could not locate a Given step in spec/features/*.feature');
  }

  if (fault === 'unbound step') {
    const ff = featureFiles[0];
    const content = fs.readFileSync(ff, 'utf8');
    fs.writeFileSync(
      ff,
      `${content.trimEnd()}\n\n  Scenario: Synthetic scenario with unbound step\n    Given this step is intentionally unbound for verification\n    Then this step is also intentionally unbound for verification\n`
    );
    return;
  }

  if (fault === 'unused binding') {
    const occurrences = new Map();
    const fileLines = featureFiles.map((ff) => ({
      ff,
      lines: fs.readFileSync(ff, 'utf8').split('\n'),
    }));
    for (const { lines } of fileLines) {
      for (const line of lines) {
        const m = line.match(/^\s*(Given|When|Then|And|But)\s+(.+)$/);
        if (m) {
          const text = m[2].trim();
          occurrences.set(text, (occurrences.get(text) || 0) + 1);
        }
      }
    }
    const pick = (allowQuotes) => {
      for (const { ff, lines } of fileLines) {
        for (let i = 0; i < lines.length; i += 1) {
          const m = lines[i].match(/^\s*(Given|When)\s+(.+)$/);
          if (!m) continue;
          const text = m[2].trim();
          if (text.includes('<') || text.includes('>')) continue;
          if (!allowQuotes && text.includes('"')) continue;
          if (occurrences.get(text) === 1) {
            lines.splice(i, 1);
            fs.writeFileSync(ff, lines.join('\n'));
            return true;
          }
        }
      }
      return false;
    };
    if (!pick(false) && !pick(true)) {
      throw new Error('could not locate a unique Given/When step in spec/features/*.feature');
    }
    return;
  }

  if (fault === 'broken assertion') {
    for (const ff of featureFiles) {
      const lines = fs.readFileSync(ff, 'utf8').split('\n');
      for (let i = 0; i < lines.length; i += 1) {
        if (/^\s*Then\s+/.test(lines[i]) && !lines[i].includes('<') && !lines[i].includes('>')) {
          if (/"[^"]*"/.test(lines[i])) {
            lines[i] = lines[i].replace(/"[^"]*"/, '"intentionally-broken-assertion-value"');
            fs.writeFileSync(ff, lines.join('\n'));
            return;
          }
        }
      }
    }
    for (const ff of featureFiles) {
      const lines = fs.readFileSync(ff, 'utf8').split('\n');
      for (let i = 0; i < lines.length; i += 1) {
        if (/^\s*Then\s+/.test(lines[i]) && !lines[i].includes('<') && !lines[i].includes('>')) {
          if (/\b\d+\b/.test(lines[i])) {
            lines[i] = lines[i].replace(/\b\d+\b/, '999999');
            fs.writeFileSync(ff, lines.join('\n'));
            return;
          }
        }
      }
    }
    throw new Error('could not locate a mutable Then assertion in spec/features/*.feature');
  }

  throw new Error(`unknown fault kind: ${fault}`);
}

Given('living-spec-checked-by-every-build: the repository checkout is ready', function () {
  assert.equal(
    fs.existsSync('.kogen/project.yaml'),
    true,
    'expected .kogen/project.yaml to exist in the repository checkout'
  );
});

When(
  'living-spec-checked-by-every-build: the following shell command runs',
  { timeout: 120000 },
  function (command) {
    const cmd = command.trim();
    const res = spawnSync('sh', ['-c', cmd], {
      encoding: 'utf8',
      timeout: 115000,
      env: { ...process.env },
    });
    this.lastCommand = cmd;
    this.lastStatus = res.status;
    this.lastOutput = `${res.stdout || ''}${res.stderr || ''}`.trim();
    this.lastError = res.error ? res.error.message : null;
  }
);

When(
  'living-spec-checked-by-every-build: the spec runner is exercised in a temporary copy against each fault',
  { timeout: 120000 },
  function (dataTable) {
    const faults = dataTable.hashes().map((row) => row.fault);
    const parent = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-spec-faults-'));
    const workDir = path.join(parent, 'repo');
    const origSpec = path.join(parent, 'orig-spec');
    try {
      copyTree(process.cwd(), workDir);
      const baseRes = spawnSync('sh', ['spec/check.sh'], {
        cwd: workDir,
        encoding: 'utf8',
        timeout: 60000,
        env: { ...process.env },
      });
      this.baselineStatus = baseRes.status;
      this.baselineError = baseRes.error ? baseRes.error.message : null;
      this.baselineOutput = `${baseRes.stdout || ''}${baseRes.stderr || ''}`.trim();
      this.faultResults = [];
      if (baseRes.status !== 0 || baseRes.error) {
        return;
      }
      fs.cpSync(path.join(workDir, 'spec'), origSpec, { recursive: true });
      for (const fault of faults) {
        fs.rmSync(path.join(workDir, 'spec'), { recursive: true, force: true });
        fs.cpSync(origSpec, path.join(workDir, 'spec'), { recursive: true });
        applyFault(workDir, fault);
        const res = spawnSync('sh', ['spec/check.sh'], {
          cwd: workDir,
          encoding: 'utf8',
          timeout: 60000,
          env: { ...process.env },
        });
        this.faultResults.push({
          fault,
          status: res.status,
          error: res.error ? res.error.message : null,
          output: `${res.stdout || ''}${res.stderr || ''}`.trim(),
        });
      }
    } finally {
      fs.rmSync(parent, { recursive: true, force: true });
    }
  }
);

When(
  'living-spec-checked-by-every-build: the spec runner executes with an empty HOME',
  { timeout: 120000 },
  function () {
    const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-spec-empty-home-'));
    const before = snapshotTree(process.cwd());
    try {
      const res = spawnSync('sh', ['spec/check.sh'], {
        encoding: 'utf8',
        timeout: 115000,
        env: { ...process.env, HOME: '', TMPDIR: tmpDir },
      });
      const after = snapshotTree(process.cwd());
      this.lastCommand = 'HOME="" sh spec/check.sh';
      this.lastStatus = res.status;
      this.lastOutput = `${res.stdout || ''}${res.stderr || ''}`.trim();
      this.lastError = res.error ? res.error.message : null;
      this.checkoutDiff = diffSnapshots(before, after);
    } finally {
      fs.rmSync(tmpDir, { recursive: true, force: true });
    }
  }
);

Then(
  'living-spec-checked-by-every-build: the command succeeds with exit status {int}',
  function (expectedStatus) {
    assert.equal(
      this.lastError,
      null,
      `command "${this.lastCommand}" errored: ${this.lastError}`
    );
    assert.equal(
      this.lastStatus,
      expectedStatus,
      `command "${this.lastCommand}" exited with ${this.lastStatus}, want ${expectedStatus}\noutput:\n${this.lastOutput}`
    );
  }
);

Then('living-spec-checked-by-every-build: the file {string} exists', function (filePath) {
  assert.equal(
    fs.existsSync(filePath),
    true,
    `expected file ${filePath} to exist`
  );
});

Then(
  'living-spec-checked-by-every-build: the unmutated spec runner passes and every fault causes a nonzero exit',
  function () {
    assert.equal(
      this.baselineError,
      null,
      `unmutated spec/check.sh errored: ${this.baselineError}`
    );
    assert.equal(
      this.baselineStatus,
      0,
      `unmutated spec/check.sh exited with ${this.baselineStatus}, want 0\noutput:\n${this.baselineOutput}`
    );
    assert.ok(this.faultResults.length > 0, 'expected at least one fault result');
    for (const r of this.faultResults) {
      assert.equal(r.error, null, `fault "${r.fault}" errored: ${r.error}`);
      assert.notEqual(
        r.status,
        0,
        `fault "${r.fault}" unexpectedly exited with 0\noutput:\n${r.output}`
      );
    }
  }
);

Then(
  'living-spec-checked-by-every-build: no files in the repository checkout were added, changed or removed',
  function () {
    assert.deepEqual(
      this.checkoutDiff,
      [],
      `spec runner modified checkout files with empty HOME: ${this.checkoutDiff.join(', ')}`
    );
  }
);
