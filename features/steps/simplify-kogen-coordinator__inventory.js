const { Then } = require('@cucumber/cucumber');
const assert = require('node:assert/strict');
const fs = require('node:fs');

Then('simplify-kogen-coordinator: these files are absent', function (table) {
  assert.deepEqual(table.raw().flat().filter(file => fs.existsSync(file)), []);
});

Then('simplify-kogen-coordinator: the Go packages and their pins respect this inventory', function (table) {
  const problems = [];
  for (const row of table.hashes()) {
    const dir = row.package;
    const files = fs.readdirSync(dir).filter(name => name.endsWith('.go'));
    const definitions = new Set();
    for (const file of files) {
      const text = fs.readFileSync(`${dir}/${file}`, 'utf8');
      for (const item of row.removed.split(/ +/)) {
        const pattern = item.endsWith('()') ? `\\b${item.slice(0, -2)}\\s*\\(` : `\\b${item}\\b`;
        if (new RegExp(pattern).test(text)) problems.push(`${dir}/${file} still mentions ${item}`);
      }
      if (dir !== 'contract' && file.endsWith('_test.go')) continue;
      for (const match of text.matchAll(/^(?:func(?:\s+\([^)]*\))?|type)\s+(\w+)/gm)) definitions.add(match[1]);
    }
    for (const item of row.retained.split(/ +/)) {
      if (!definitions.has(item)) problems.push(`${dir} missing ${item}`);
    }
  }
  assert.deepEqual(problems, []);
});
