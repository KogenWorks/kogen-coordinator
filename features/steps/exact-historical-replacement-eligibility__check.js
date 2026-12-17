const {execFileSync} = require('node:child_process')
function observe(args) {
  return execFileSync('go', ['run', './features/steps/exact-historical-replacement-eligibility__driver', ...args], {encoding:'utf8', stdio:['ignore','pipe','pipe']}).trim()
}
if (require.main === module) {
  const got = observe([process.argv[2]])
  console.log(got)
  if (got !== 'exact mixed replacement and all refusals verified') process.exitCode = 1
} else {
  require('@cucumber/cucumber').Then('exact-historical-replacement-eligibility: the coordinator reports {string}', {timeout:120000}, function (expected) {
    require('node:assert/strict').equal(observe([]), expected)
  })
}
