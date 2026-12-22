export const meta = {
  name: 'feature-delivery-build',
  description: 'Write the failing tests of a plan, implement its tasks, and loop until lint and tests pass',
  whenToUse: 'Step 4 of the feature-delivery skill, with the approved plan of one slice as args',
  phases: [
    { title: 'Tests', detail: 'opus writes the failing tests of each test group', model: 'opus' },
    { title: 'Implement', detail: 'sonnet implements the tasks in waves of their dependencies', model: 'sonnet' },
    { title: 'Gate', detail: 'sonnet runs lint and tests and lists forbidden edits', model: 'sonnet' },
    { title: 'Fix', detail: 'one sonnet fixer per task with failures, then the gate again, at most maxPasses passes', model: 'sonnet' },
  ],
}

// args is the JSON of the section "Workflow input" of the plan.
const { slice, checkout, plan, scope, testGroups, tasks } = args
const maxPasses = args.maxPasses ?? 5
// Answers to the questions of an earlier stop (D-595): { for: 'all' | <task ID>, text }.
// An answer for one task leaves the prompts of the others alone, so a resume reuses their results.
const answers = args.answers ?? []
const answersFor = id => {
  const own = answers.filter(a => a.for === 'all' || a.for === id || id === 'all')
  return own.length ? `\nThese answers hold beside the plan:\n${own.map(a => `- ${a.text}`).join('\n')}\n` : ''
}
const maxAgentsPerPass = 20 // D-565

// Mechanical checks of the plan. A violation stops the run before any agent starts.
function assertDisjoint(items, what) {
  const owner = new Map()
  for (const item of items) {
    for (const f of item.files) {
      if (owner.has(f)) throw new Error(`${what} ${owner.get(f)} and ${item.id} share ${f}`)
      owner.set(f, item.id)
    }
  }
}
assertDisjoint(testGroups, 'test groups')
assertDisjoint(tasks, 'tasks')
if (testGroups.length > maxAgentsPerPass) throw new Error(`${testGroups.length} test groups exceed ${maxAgentsPerPass} agents per pass; split the slice`)

const ids = new Set(tasks.map(t => t.id))
const waves = []
let placed = new Set()
let remaining = [...tasks]
while (remaining.length) {
  for (const t of remaining) {
    for (const d of t.dependsOn ?? []) {
      if (!ids.has(d)) throw new Error(`task ${t.id} depends on unknown task ${d}`)
    }
  }
  const wave = remaining.filter(t => (t.dependsOn ?? []).every(d => placed.has(d)))
  if (!wave.length) throw new Error(`circular dependencies among ${remaining.map(t => t.id).join(', ')}`)
  if (wave.length > maxAgentsPerPass) throw new Error(`a wave of ${wave.length} tasks exceeds ${maxAgentsPerPass} agents per pass; split the slice`)
  waves.push(wave)
  placed = new Set([...placed, ...wave.map(t => t.id)])
  remaining = remaining.filter(t => !wave.includes(t))
}

const RULES = `
You work on the feature slice "${slice}" of Konfidence v2.
- Work only inside the checkout ${checkout}, on its current branch. Use absolute paths.
- Run every task through the runner: mise exec -C ${checkout} -- task <target>. Build, test, and lint only through task. Never call raw go or golangci-lint (the Taskfile carries the build tags and flags).
- The plan is ${plan}. Read it and the specs your item names before you write anything.
- Never edit a SPEC.md, an AGENTS.md, or anything under docs/design/.
- Never commit, unless your prompt tells you to.
- A gap or a contradiction in a spec is a question for the operator. Report it and stop. Never guess a rule.`

const LIST = { type: 'array', items: { type: 'string' } }
const TESTS_SCHEMA = {
  type: 'object',
  properties: { files: LIST, questions: LIST },
  required: ['files', 'questions'],
}
const TASK_SCHEMA = {
  type: 'object',
  properties: { status: { type: 'string', enum: ['done', 'blocked'] }, files: LIST, questions: LIST },
  required: ['status', 'files', 'questions'],
}
const GATE_SCHEMA = {
  type: 'object',
  properties: { passed: { type: 'boolean' }, failures: LIST, forbiddenEdits: LIST },
  required: ['passed', 'failures', 'forbiddenEdits'],
}

phase('Tests')
const written = await parallel(testGroups.map(g => () => agent(`${RULES}

Write the tests of test group ${g.id}: cases ${g.cases.join(', ')} of the plan.
Write only these files: ${g.files.join(', ')}.
Specs: ${g.specs.join(', ')}.
- Each test states one business outcome in the terms of docs/design/glossary.md (TC-33 to TC-39a of docs/specs/toolchain/SPEC.md).
- The code under test does not exist yet. Take its API from the spec. The tests MUST fail now.
- Write no production code. Test helpers stay inside your files.
Return the files you wrote and every question about the spec.`,
  { label: `tests:${g.id}`, phase: 'Tests', schema: TESTS_SCHEMA, model: 'opus' })))

const testQuestions = written.filter(Boolean).flatMap(r => r.questions)
// The orchestrator reviews and corrects the tests itself, so answers never reach the test agents.
if (written.some(r => !r) || (testQuestions.length && !answers.length)) {
  return { stage: 'tests', questions: testQuestions, failedGroups: testGroups.filter((g, i) => !written[i]).map(g => g.id) }
}

await agent(`${RULES}

Commit the test files of the slice, and nothing else.
Files: ${written.flatMap(r => r.files).join(', ')}.
Run: git -C ${checkout} add <those files>, then git -C ${checkout} commit -m "test(${scope}): failing tests for ${slice}".
Add no trailer to the message. Return the commit ID.`,
  { label: 'tests:commit', phase: 'Tests', model: 'sonnet', effort: 'low' })

phase('Implement')
const blocked = []
for (const [i, wave] of waves.entries()) {
  log(`wave ${i + 1} of ${waves.length}: ${wave.map(t => t.id).join(', ')}`)
  const results = await parallel(wave.map(t => () => agent(`${RULES}
${answersFor(t.id)}
Implement task ${t.id} of the plan.
Write only these files: ${t.files.join(', ')}.
Specs: ${t.specs.join(', ')}. Rules: ${t.rules}
- Never edit a test file, such as *_test.go, *.test.ts, *.test.tsx, or anything under testdata/.
- A file outside your list that you need is a question. Report status "blocked".
Return your status, the files you wrote, and every question.`,
    { label: `impl:${t.id}`, phase: 'Implement', schema: TASK_SCHEMA, model: 'sonnet', effort: 'low' })))
  results.forEach((r, j) => {
    if (!r || r.status === 'blocked') blocked.push({ task: wave[j].id, questions: r ? r.questions : ['the agent died'] })
  })
  // A later wave builds on this one, so a blocked task stops the run here.
  if (blocked.length) return { stage: 'implement', wave: i + 1, blocked }
}

const gatePrompt = `${RULES}

Run the gate of the slice and report what you saw. Change no file.
1. Run: mise exec -C ${checkout} -- task lint test
2. Run: git -C ${checkout} diff --name-only HEAD, and git -C ${checkout} ls-files --others --exclude-standard
3. List as forbidden edits every path from step 2 that is a test file (*_test.go, *.test.ts, *.test.tsx, testdata/), a SPEC.md, an AGENTS.md, or under docs/design/.
Report at most 30 failures, each as file:line and the message.
passed is true only when lint and tests passed and no forbidden edit exists.`

// A failure belongs to the task that owns its file. The rest goes to one fixer that runs alone.
function ownerOf(failure) {
  const t = tasks.find(t => t.files.some(f => failure.includes(f)))
  return t ? t.id : null
}

const fixRules = `
- Never edit a test file, such as *_test.go, *.test.ts, *.test.tsx, or anything under testdata/.
- A failure that needs a spec change, or a test that contradicts its spec, is a question. Report status "blocked".
Return your status, the files you changed, and every question.`

let gate = null
for (let pass = 0; pass <= maxPasses; pass++) {
  gate = await agent(gatePrompt, { label: `gate:${pass}`, phase: 'Gate', schema: GATE_SCHEMA, model: 'sonnet', effort: 'low' })
  if (!gate) return { stage: 'gate', pass, error: 'the gate agent died' }
  if (gate.passed) return { stage: 'done', passes: pass, gate }
  if (gate.forbiddenEdits.length) return { stage: 'gate', pass, gate, error: 'an agent edited a test, a spec, or a design file' }
  if (pass === maxPasses) break

  const byTask = new Map()
  const loose = []
  for (const f of gate.failures) {
    const id = ownerOf(f)
    if (id) byTask.set(id, [...(byTask.get(id) ?? []), f])
    else loose.push(f)
  }

  let fixes
  if (loose.length) {
    // An unowned failure may need any file, so its fixer runs alone and sees every failure.
    log(`pass ${pass + 1}: ${loose.length} failures outside the task files, one fixer`)
    fixes = [await agent(`${RULES}
${answersFor('all')}
The gate failed. Fix these failures in production code:
${gate.failures.join('\n')}${fixRules}`,
      { label: `fix:${pass + 1}:all`, phase: 'Fix', schema: TASK_SCHEMA, model: 'sonnet', effort: 'low' })]
  } else {
    log(`pass ${pass + 1}: fixers for ${[...byTask.keys()].join(', ')}`)
    const owners = [...byTask.entries()].slice(0, maxAgentsPerPass)
    fixes = await parallel(owners.map(([id, failures]) => () => {
      const t = tasks.find(t => t.id === id)
      return agent(`${RULES}
${answersFor(id)}
The gate failed in task ${id}. Fix these failures:
${failures.join('\n')}
Write only these files: ${t.files.join(', ')}.${fixRules}`,
        { label: `fix:${pass + 1}:${id}`, phase: 'Fix', schema: TASK_SCHEMA, model: 'sonnet', effort: 'low' })
    }))
  }
  const stuck = fixes.filter(r => !r || r.status === 'blocked')
  if (stuck.length) return { stage: 'fix', pass: pass + 1, questions: stuck.flatMap(r => (r ? r.questions : ['the agent died'])), gate }
}
return { stage: 'gate', passes: maxPasses, gate, error: 'the gate is still red after the last pass' }
