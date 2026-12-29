'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const prefix = 'allow-intent-protected-file-edits: ';
const repo = path.resolve(__dirname, '../..');
const driver = 'features/steps/allow-intent-protected-file-edits__driver/main.go';

function compareVerdicts(rows, actual) {
  const wrong = rows
    .filter(([name, verdict]) => actual[name] !== verdict)
    .map(([name, verdict]) => `${name}: got ${actual[name]}, want ${verdict}`);
  assert.equal(wrong.length, 0, wrong.join('\n'));
}

function compareParsed(edits, mistakes, actual) {
  assert.deepStrictEqual(actual.edits, edits, `edits: got ${JSON.stringify(actual.edits)}, want ${JSON.stringify(edits)}`);
  assert.deepStrictEqual(actual.mistakes, mistakes, `mistakes: got ${JSON.stringify(actual.mistakes)}, want ${JSON.stringify(mistakes)}`);
}

function compareSorted(want, result) {
  assert.equal(result.accepted, true, 'got a validation error, want acceptance');
  assert.deepStrictEqual(result.paths, want, `got ${JSON.stringify(result.paths)}, want ${JSON.stringify(want)}`);
}

function compareRefused(rows, results) {
  assert.equal(results.length, rows.length, `got ${results.length} results, want ${rows.length}`);
  const accepted = rows.filter((row, n) => results[n].accepted !== false).map((row) => row.join(' | '));
  assert.equal(accepted.length, 0, `got acceptance, want an error for:\n${accepted.join('\n')}`);
}

function selfCheck(mode) {
  const bad = mode === 'bad';
  const edit = {path: 'go.sum', reason: 'refresh'};
  const slip = {line: 3, text: 'This change edits protected go.sum.'};
  const controls = [
    () => compareVerdicts([['kept', 'accepts'], ['weakened', 'refuses']], {kept: 'accepts', weakened: bad ? 'accepts' : 'refuses'}),
    () => compareParsed([edit], [slip], {edits: [edit], mistakes: bad ? [] : [slip]}),
    () => compareSorted(['a', 'b'], {accepted: true, paths: bad ? ['b', 'a'] : ['a', 'b']}),
    () => compareRefused([['.git/config', '']], [{accepted: bad, paths: []}]),
  ];
  const passed = controls.map((control) => {
    try {
      control();
      return true;
    } catch (error) {
      if (!(error instanceof assert.AssertionError)) throw error;
      return false;
    }
  });
  if (passed.every((ok) => ok === !bad)) {
    console.log(bad ? 'rejected' : 'accepted');
    process.exitCode = bad ? 1 : 0;
  } else {
    console.log('control failed');
    process.exitCode = 2;
  }
}

function register() {
  const {Given, Then} = require('@cucumber/cucumber');
  const options = {timeout: 115000};
  let scratch;
  let binary;

  function temporary() {
    if (!scratch) {
      scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'protected-edits-'));
      process.on('exit', () => fs.rmSync(scratch, {recursive: true, force: true}));
    }
    return scratch;
  }

  function command(name, args) {
    const result = spawnSync(name, args, {cwd: repo, encoding: 'utf8', timeout: 110000});
    assert.equal(result.status, 0, `got status ${result.status}, want 0 from ${name} ${args.join(' ')}\n${result.error || ''}\n${result.stdout}${result.stderr}`);
    return result.stdout;
  }

  function build() {
    if (!binary) {
      const out = path.join(temporary(), 'driver');
      command('go', ['build', '-o', out, driver]);
      binary = out;
    }
    return binary;
  }

  function drive(mode, input) {
    const program = build();
    const args = [mode];
    if (input !== undefined) {
      const file = path.join(temporary(), 'input');
      fs.writeFileSync(file, input);
      args.push(file);
    }
    return JSON.parse(command(program, args));
  }

  Given(prefix + 'this Intent text', function (text) {
    this.intentText = text;
  });

  Then(prefix + 'parsing it yields exactly these edits and mistakes', options, function (table) {
    const rows = table.hashes();
    const edits = rows.filter((row) => row.kind === 'edit').map((row) => ({path: row.value, reason: row.detail}));
    const mistakes = rows.filter((row) => row.kind === 'mistake').map((row) => ({line: Number(row.value), text: row.detail}));
    compareParsed(edits, mistakes, drive('parse', this.intentText));
  });

  Then(prefix + 'declaring these files in reverse order returns them in this order', options, function (table) {
    const want = table.raw().map((row) => row[0]);
    const declarations = [...want].reverse().map((file) => ({path: file}));
    compareSorted(want, drive('validate', JSON.stringify([declarations]))[0]);
  });

  Then(prefix + 'validation returns an error for each of these declarations', options, function (table) {
    const rows = table.raw().slice(1);
    const cases = rows.map(([file, extra]) => [{path: file, extra}]);
    compareRefused(rows, drive('validate', JSON.stringify(cases)));
  });

  Then(prefix + 'the integrity check gives these verdicts', options, function (table) {
    const rows = table.raw().slice(1);
    compareVerdicts(rows, drive('integrity', JSON.stringify(rows.map((row) => row[0]))));
  });

  Then(prefix + 'an approval binding {string} for {string} records and reads back the allowance', options, function (file, reason) {
    const got = drive('approval');
    const want = `"allowed_protected":[{"path":${JSON.stringify(file)},"reason":${JSON.stringify(reason)}}]`;
    assert.ok(got.bound.includes(want), `got ${got.bound}, want it to contain ${want}`);
    assert.deepStrictEqual(got.read, [{path: file, reason}], `got ${JSON.stringify(got.read)}`);
    assert.ok(!got.plain.includes('allowed_protected'), `got ${got.plain}, want no allowed_protected key`);
  });

  Then(prefix + '{string} starts with {string}, a blank line and {string}', function (file, first, third) {
    const lines = fs.readFileSync(path.join(repo, file), 'utf8').split('\n').slice(0, 3);
    assert.deepStrictEqual(lines, [first, '', third], `got ${JSON.stringify(lines)} at the start of ${file}`);
  });

  Then(prefix + 'building every package succeeds', options, function () {
    command('go', ['build', './...']);
  });
}

if (require.main === module) {
  selfCheck(process.argv[2]);
} else {
  register();
}
