const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { AfterAll, BeforeAll, Given, Then, When } = require("@cucumber/cucumber");

let driverDir = null;
let driverBin = null;

BeforeAll(function () {
  driverDir = fs.mkdtempSync(path.join(os.tmpdir(), "kogen-refusal-driver-"));
  driverBin = path.join(driverDir, "driver");
  execFileSync(
    "go",
    ["build", "-o", driverBin, "./features/steps/protected-check-refusal-says-how__driver"],
    { stdio: "pipe" }
  );
});

AfterAll(function () {
  if (driverDir) {
    fs.rmSync(driverDir, { recursive: true, force: true });
    driverDir = null;
    driverBin = null;
  }
});

function callDriver(payload) {
  const out = execFileSync(driverBin, [], {
    input: JSON.stringify(payload),
    encoding: "utf8",
    stdio: ["pipe", "pipe", "pipe"],
  });
  return JSON.parse(out);
}

function baseConfig() {
  return [
    "version: 1",
    "commands:",
    "  setup:",
    "    - 'npm ci --frozen-lockfile'",
    "  fix:",
    "    - 'gofmt -w .'",
    "  checks:",
    "    - name: go-test",
    "      run: 'go test ./...'",
    "  acceptance:",
    "    run: 'run $KOGEN_ACCEPTANCE_FEATURES $KOGEN_ACCEPTANCE_REPORT'",
    "protect:",
    "  - 'guard/**'",
    "",
  ].join("\n");
}

Given(
  "protected-check-refusal-says-how: a project configuration with check {string}, setup, fix and protect entries",
  function (checkName) {
    this.before = baseConfig();
    assert.ok(this.before.includes(`name: ${checkName}`), `fixture must include check ${checkName}`);
  }
);

When(
  "protected-check-refusal-says-how: check {string} is changed to {string} with reason {string}",
  function (checkName, newCmd, reason) {
    assert.equal(checkName, "go-test");
    this.reason = reason;
    this.after = this.before.replace(
      "run: 'go test ./...'",
      `run: '${newCmd}'`
    );
    this.result = callDriver({
      mode: "check",
      before: this.before,
      after: this.after,
      reason: this.reason,
    });
  }
);

When(
  "protected-check-refusal-says-how: the setup command, fix command and protect entry are removed with reason {string}",
  function (reason) {
    this.reason = reason;
    this.after = [
      "version: 1",
      "commands:",
      "  setup: []",
      "  fix: []",
      "  checks:",
      "    - name: go-test",
      "      run: 'go test ./...'",
      "  acceptance:",
      "    run: 'run $KOGEN_ACCEPTANCE_FEATURES $KOGEN_ACCEPTANCE_REPORT'",
      "protect: []",
      "",
    ].join("\n");
    this.result = callDriver({
      mode: "check",
      before: this.before,
      after: this.after,
      reason: this.reason,
    });
  }
);

Then(
  "protected-check-refusal-says-how: declaration validation accepts the declaration for {string}",
  function (targetPath) {
    assert.equal(targetPath, ".kogen/project.yaml");
    const res = callDriver({
      mode: "validate",
      before: this.before,
      reason: this.reason,
    });
    assert.equal(res.ok, true, `expected validation to accept declaration, got error: ${res.error}`);
  }
);

Then(
  "protected-check-refusal-says-how: the refusal starts with {string}",
  function (prefix) {
    const match = this.result.problems.find((p) => p.startsWith(prefix));
    assert.ok(
      match,
      `expected a problem starting with ${JSON.stringify(prefix)}, got ${JSON.stringify(this.result.problems)}`
    );
    this.matchedProblem = match;
  }
);

Then(
  "protected-check-refusal-says-how: that refusal explains that the reason must name {string} and use {string}, {string}, {string}, {string} or {string}",
  function (checkName, w1, w2, w3, w4, w5) {
    const problem = this.matchedProblem || "";
    const marker = "must keep its name and command";
    const idx = problem.indexOf(marker);
    assert.ok(idx >= 0, `expected ${JSON.stringify(marker)} in ${JSON.stringify(problem)}`);
    const hint = problem.slice(idx + marker.length);
    for (const token of ["reason", checkName, w1, w2, w3, w4, w5]) {
      assert.ok(
        hint.includes(token),
        `expected refusal guidance after ${JSON.stringify(marker)} to mention ${JSON.stringify(token)}, got ${JSON.stringify(problem)}`
      );
    }
  }
);

Then(
  "protected-check-refusal-says-how: the refusal for removed {string} explains that the reason must name {string}",
  function (prefix, requiredWord) {
    const match = this.result.problems.find((p) => p.includes(`${prefix} must keep`));
    assert.ok(
      match,
      `expected a problem for ${prefix} in ${JSON.stringify(this.result.problems)}`
    );
    const idx = match.indexOf("must keep");
    const hint = match.slice(idx + "must keep".length);
    assert.ok(
      hint.includes("reason"),
      `expected refusal guidance for ${prefix} to mention "reason", got ${JSON.stringify(match)}`
    );
    assert.ok(
      hint.includes(requiredWord),
      `expected refusal guidance for ${prefix} to mention ${JSON.stringify(requiredWord)}, got ${JSON.stringify(match)}`
    );
  }
);

Then(
  "protected-check-refusal-says-how: the integrity check accepts the change",
  function () {
    assert.deepEqual(
      this.result.problems,
      [],
      `expected no problems, got ${JSON.stringify(this.result.problems)}`
    );
  }
);

Then(
  "protected-check-refusal-says-how: the integrity check refuses the change mentioning {string}",
  function (expected) {
    assert.ok(
      this.result.problems.some((p) => p.includes(expected)),
      `expected a problem mentioning ${JSON.stringify(expected)}, got ${JSON.stringify(this.result.problems)}`
    );
  }
);
