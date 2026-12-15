'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const {createHash} = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const prefix = 'remove-opencode-go-config: ';
const repo = path.resolve(__dirname, '../..');
const project = '.kogen/project.yaml';
const team = '.kogen/models.yaml';
const local = '.kogen/local/models.yaml';
const driver = path.join(__dirname, 'remove-opencode-go-config__driver/main.go');
const driverSHA256 = '1faf462dfad88bdfc14f736c0e5bc16d063d15905f2241e3b921ea8f2684424d';
const loaders = ['LoadConfig', 'LoadModels'];

function rejectionProblems(actual, root, loader, retired, role, source, line, guidancePath) {
  const problems = [];
  if (actual?.Returned !== false || actual?.Roles !== null) problems.push('returned configuration or roles');
  const error = actual?.Error;
  if (error?.Class !== 'environment' || error?.Reason !== 'project_config_invalid' || error?.Exit !== 3) {
    problems.push('expected environment/project_config_invalid (exit 3)');
  }
  const detail = loader === 'LoadModels' ? source : path.join(root, source);
  if (error?.Detail !== detail) problems.push(`expected diagnostic source ${detail}`);
  const diagnostic = error?.Lines?.find(text => text.startsWith(`line ${line}: models.${role}.provider `));
  if (!diagnostic?.includes(retired) || !/no longer supported|removed|unsupported/i.test(diagnostic)) {
    problems.push(`expected removal diagnostic for models.${role}.provider ${retired} at line ${line}`);
  }
  if (!diagnostic?.includes(guidancePath) || !/\b(choose|replace|select|use|switch|change)\b.*\bsupported provider\b/i.test(diagnostic)) {
    problems.push(`expected an action to select a supported provider and a reference to ${guidancePath}`);
  }
  return problems;
}

function runObserver(fixturePath, mode) {
  const bytes = fs.readFileSync(fixturePath);
  assert.equal(createHash('sha256').update(bytes).digest('hex'), '8697e888bf264604596bc1ed75bb033b16fdbb0ca5ff586f1fc393166a672618',
    'observer fixture differs from its approved SHA-256');
  const fixture = JSON.parse(bytes);
  const root = path.resolve('synthetic-root');
  const observe = result => rejectionProblems(result, root, 'LoadModels', 'opencode-go', 'build', local, 2, project);
  assert.deepEqual(observe(fixture.good), []);
  if (mode === 'good') {
    console.log('observer accepted the valid refusal');
    return;
  }
  assert.equal(mode, 'bad');
  assert.ok(fixture.bad.length > 0);
  for (const {result, problem} of fixture.bad) {
    assert.deepEqual(observe(result), [problem]);
  }
  console.log('observer rejected each defective result');
  process.exitCode = 1;
}

if (require.main === module) {
  runObserver(process.argv[2], process.argv[3]);
} else {
  const {Given, When, Then, After} = require('@cucumber/cucumber');
  const execution = {timeout: 110000};
  let binary;

  function run(command, args) {
    const r = spawnSync(command, args, {cwd: repo, encoding: 'utf8'});
    assert.equal(r.status, 0, `${command} ${args.join(' ')} failed: ${r.error || ''}\n${r.stdout}${r.stderr}`);
    return r.stdout;
  }

  function observe(root, mode) {
    if (!binary) {
      const bytes = fs.readFileSync(driver);
      assert.equal(createHash('sha256').update(bytes).digest('hex'), driverSHA256, 'Go driver differs from its approved SHA-256');
      const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'remove-opencode-go-driver-'));
      process.on('exit', () => fs.rmSync(scratch, {recursive: true, force: true}));
      const src = path.join(scratch, 'main.go');
      fs.writeFileSync(src, bytes);
      binary = path.join(scratch, 'observe');
      run('go', ['build', '-o', binary, src]);
    }
    return JSON.parse(run(binary, [root, mode]));
  }

  function write(root, file, text) {
    fs.mkdirSync(path.dirname(path.join(root, file)), {recursive: true});
    fs.writeFileSync(path.join(root, file), text);
  }

  function newProject(world, contents = 'version: 1\n') {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'remove-opencode-go-project-'));
    (world.removalRoots ??= []).push(root);
    write(root, project, contents);
    return root;
  }

  function select(root, file, role, {provider, model, effort, base_url}) {
    const base = base_url ? `, base_url: '${base_url}'` : '';
    write(root, file, `models:\n  ${role}: {provider: ${provider}, model: '${model}', effort: ${effort}${base}}\n`);
  }

  After(function () {
    for (const root of this.removalRoots || []) fs.rmSync(root, {recursive: true, force: true});
  });

  Given(prefix + 'separate temporary projects with these team build selections:', function (table) {
    this.projects = table.hashes().map(selection => {
      const root = newProject(this);
      select(root, team, 'build', selection);
      return {root, selection};
    });
  });

  Given(prefix + 'a temporary project with these role selections for {string}:', function (role, table) {
    const root = newProject(this);
    for (const selection of table.hashes()) select(root, selection.file, role, selection);
    this.projects = [{root}];
  });

  Given(prefix + 'a temporary project with this old project configuration:', function (text) {
    this.projects = [{root: newProject(this, text + '\n')}];
  });

  When(prefix + 'both configuration loaders read the projects', execution, function () {
    for (const fx of this.projects) fx.actual = observe(fx.root, 'lineup');
  });

  When(prefix + 'LoadConfig reads the old project configuration', execution, function () {
    const [fx] = this.projects;
    fx.actual = observe(fx.root, 'legacy');
  });

  Then(prefix + 'both loaders return each selection unchanged', function () {
    const failures = [];
    for (const {selection, actual} of this.projects) {
      const {provider, model, effort, base_url} = selection;
      const expected = {Provider: provider, Model: model, Effort: effort};
      if (base_url) expected.BaseURL = base_url;
      for (const loader of loaders) {
        const result = actual[loader];
        try {
          assert.deepEqual({returned: result.Returned, role: result.Roles?.build, error: result.Error},
            {returned: true, role: expected, error: null});
        } catch (error) {
          failures.push(`${loader} ${provider}: ${error.message}`);
        }
      }
    }
    assert.deepEqual(failures, [], failures.join('\n'));
  });

  Then(prefix + 'the advertised providers are exactly those in the table, in order', execution, function () {
    assert.deepEqual(observe(this.projects[0].root, 'catalog'), this.projects.map(fx => fx.selection.provider));
  });

  function assertRefusal(world, api, retired, role, source, line, guidancePath) {
    const [{root, actual}] = world.projects;
    const failures = api.flatMap(loader => rejectionProblems(actual[loader], root, loader, retired, role, source, line, guidancePath)
      .map(problem => `${loader}: ${problem}; got ${JSON.stringify(actual[loader])}`));
    assert.deepEqual(failures, [], failures.join('\n'));
  }

  Then(prefix + 'both loaders refuse {string} for {string} at {string} line {int} and identify {string} and how to fix it', function (retired, role, source, line, guidancePath) {
    assertRefusal(this, loaders, retired, role, source, line, guidancePath);
  });

  Then(prefix + 'LoadConfig refuses {string} for {string} at {string} line {int} and identifies {string} and how to fix it', function (retired, role, source, line, guidancePath) {
    assertRefusal(this, ['LoadConfig'], retired, role, source, line, guidancePath);
  });
}
