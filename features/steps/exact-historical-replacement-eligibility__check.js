const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const {Then} = require('@cucumber/cucumber')

Then('exact-historical-replacement-eligibility: the superseded driver stays out of ordinary Go builds', function () {
  const file = path.join(__dirname, 'exact-historical-replacement-eligibility__driver/main.go')
  assert.equal(fs.readFileSync(file, 'utf8').split('\n')[0], '//go:build ignore')
})
