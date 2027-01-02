'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {Given, When, Then, After} = require('@cucumber/cucumber');

const prefix = 'coordinator-drops-removed-providers: ';
const repo = path.resolve(__dirname, '../..');
const driver = path.join(__dirname, 'coordinator-drops-removed-providers__driver.go.txt');
const execution = {timeout: 180000};
let binary;

function run(command, args) {
  const r = spawnSync(command, args, {cwd: repo, encoding: 'utf8'});
  assert.equal(r.status, 0, `${command} ${args.join(' ')} failed: ${r.error || ''}\n${r.stdout}${r.stderr}`);
  return r.stdout;
}

function temporaryDirectory(world, tag) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), `dropped-providers-${tag}-`));
  (world.droppedProviderDirectories ??= []).push(dir);
  return dir;
}

function write(root, file, text) {
  fs.mkdirSync(path.dirname(path.join(root, file)), {recursive: true});
  fs.writeFileSync(path.join(root, file), text);
}

function load(world) {
  if (!binary) {
    const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'dropped-providers-driver-'));
    process.on('exit', () => fs.rmSync(scratch, {recursive: true, force: true}));
    const source = path.join(scratch, 'main.go');
    fs.copyFileSync(driver, source);
    binary = path.join(scratch, 'observe');
    run('go', ['build', '-o', binary, source]);
  }
  const {root, home, initRoute} = world.droppedProviders;
  return JSON.parse(run(binary, [root, home, initRoute]));
}

After(function () {
  for (const dir of this.droppedProviderDirectories || []) fs.rmSync(dir, {recursive: true, force: true});
});

Given(prefix + 'a project', function () {
  const root = temporaryDirectory(this, 'project');
  write(root, '.kogen/project.yaml', 'version: 1\n');
  this.droppedProviders = {root, home: temporaryDirectory(this, 'home'), initRoute: ''};
});

Given(prefix + 'the team lineup gives the build role {}', function (role) {
  write(this.droppedProviders.root, '.kogen/models.yaml', `models:\n  build: ${role}\n`);
});

Given(prefix + 'saved logins for {string}', function (providers) {
  for (const provider of providers.split(',')) {
    write(this.droppedProviders.home, `.kogen/credentials/${provider}.json`, JSON.stringify({
      provider, api_key: 'fixture', access_token: 'fixture', refresh_token: 'fixture',
      expires_at: 9999999999, client_id: provider === 'chatgpt' ? 'oaiapp_fixture' : 'fixture', referrer: 'kogen',
    }));
  }
});

Given(prefix + 'the requested init route {string}', function (route) {
  this.droppedProviders.initRoute = route;
});

When(prefix + 'the configuration is loaded', execution, function () {
  this.droppedProviders.results = load(this);
});

Then(prefix + 'both loaders refuse the build role with {string}', function (message) {
  for (const [loader, result] of Object.entries(this.droppedProviders.results)) {
    assert.equal(result.Returned, false, `${loader} returned a configuration`);
    assert.deepEqual(result.Error?.Lines, [`line 2: models.build${message.startsWith('.') ? '' : ' '}${message}`], loader);
  }
});

Then(prefix + 'the login refusal lists exactly these routes:', function (table) {
  const result = this.droppedProviders.results.LoadConfig;
  assert.equal(result.Error?.Reason, 'login', JSON.stringify(result));
  assert.deepEqual(result.Error.Lines.map(line => line.split(':')[0]), table.raw().map(row => row[0]));
});

Then(prefix + 'the route selection is refused', function () {
  const result = this.droppedProviders.results.LoadConfig;
  assert.equal(result.Error?.Reason, 'selection_required', JSON.stringify(result));
  assert.equal(result.Returned, false);
});

Then(prefix + 'the route used is reported as {string}', function (report) {
  const result = this.droppedProviders.results.LoadConfig;
  assert.equal(result.Error, null, JSON.stringify(result));
  assert.equal(result.Progress, report + '\n');
});

function testdataTexts() {
  const directory = path.join(repo, 'project/testdata');
  const strings = [];
  const collect = value => {
    if (typeof value === 'string') strings.push(value);
    else if (value && typeof value === 'object') Object.entries(value).forEach(entry => entry.forEach(collect));
  };
  for (const name of fs.readdirSync(directory)) {
    const text = fs.readFileSync(path.join(directory, name), 'utf8');
    if (name.endsWith('.json')) collect(JSON.parse(text));
    else strings.push(text);
  }
  return strings;
}

When(prefix + 'the sample data is read', function () {
  this.droppedProviderSamples = testdataTexts();
});

Then(prefix + 'no sample holds a path into a home directory', function () {
  const found = this.droppedProviderSamples.flatMap(text => text.match(/\/(Users|home)\/[A-Za-z0-9_.-]+/g) || []);
  assert.deepEqual([...new Set(found)], []);
});

Then(prefix + 'every example title and every check for its name says {string}', function (title) {
  const titles = /(?:(?:title suffix \\*"?|Keep exactly |literal\\*":\\*")— |answers\\*"\]\) =~ \\*")([A-Za-z]+(?: [A-Za-z]+)?)/g;
  const found = this.droppedProviderSamples.flatMap(text => [...text.matchAll(titles)].map(match => match[1]));
  assert.ok(found.length > 0, 'no example title found');
  assert.deepEqual([...new Set(found)], [title]);
});
