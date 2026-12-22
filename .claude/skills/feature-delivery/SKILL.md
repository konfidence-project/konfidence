---
name: feature-delivery
description: Deliver one feature slice of Konfidence v2 from its specs to a pull request into v2. Use it to plan, build, review, or ship a slice, such as P1 or a plan in docs/plans/. It covers the spec gate, the plan and its adversary, the build workflow, the final adversary, and the pull request.
compatibility: Requires Claude Code (Agent and Workflow tools)
---

# Deliver a feature slice

A slice goes from its specs to a pull request into `v2` in six steps (D-561).
The operator signs off twice: on the reviewed plan, and on the final findings (D-562).

```text
1 spec gate ─► 2 plan ─► 3 plan adversary ─► gate A ─► 4 build workflow ─► 5 final adversary ─► gate B ─► 6 pull request
```

These placeholders hold through the whole skill:

| Placeholder | Value |
| --- | --- |
| `<CHECKOUT>` | the root of the checkout where the operator started the session: `git rev-parse --show-toplevel` |
| `<SLICE>` | the kebab-case name of the slice, such as `core-skeleton` |
| `<NN>` | the two-digit number of the plan, in order, such as `01` |

The slice works in `<CHECKOUT>` and creates no worktree (D-563).
If the start folder is no checkout of `konfidence-project/konfidence`, ask the operator for the checkout.

## Four rules hold in every step

- Specs define correct. Nobody edits a spec or a test to get green. A spec change is its own stated decision and commit.
- The strongest model writes specs, tests, and adversary reviews. Section 8 names the model of each role.
- Done means `mise exec -C <CHECKOUT> -- task lint test` ran and passed. Reading code proves nothing.
- A test covers only a case whose failure a user, an operator, or a calling system notices (TC-39).

## 1. The spec gate runs before any plan

1. List every spec the slice implements, with its version.
2. List every rule the slice needs that no spec holds yet.
3. List the Figma frame of every page and state the slice builds or changes (D-816). A page without a frame goes to the operator.
4. Ask the operator each open point as a numbered list, with one recommendation per item.
5. Record the answers in `docs/design/decisions.md`.
6. Write each missing spec from `docs/specs/TEMPLATE.md`, and commit it on `v2` on its own.

A plan MUST NOT start while a rule it needs lives in no spec.

## 2. The plan is the contract of the slice

1. Check that `git -C <CHECKOUT> status --short` prints nothing. Otherwise ask the operator what happens to the changes.
2. Create the branch of the slice from the local `v2`, and start the Postgres of the checkout:

   ```sh
   git -C <CHECKOUT> switch -c feat/<SLICE> v2
   mise exec -C <CHECKOUT> -- task postgres:start
   ```

3. Copy `plan-template.md` of this skill to `<CHECKOUT>/docs/plans/<NN>-<SLICE>.md` (D-564).
4. Fill every section. The section "Workflow input" holds the JSON that step 4 passes to the workflow.

The plan obeys these rules:

- Every test case comes from a spec. A case that no spec lists goes to the operator as a question.
- Two tasks MUST NOT share a file. Two test groups MUST NOT share a file either.
- One task owns the protobuf files and runs `task generate`. Every task that uses generated code depends on it.
- Each task names the spec rules it implements, by section.
- Test groups plus the largest wave of tasks stay at 20 or fewer, the agents of one pass (D-565). A larger slice splits.
- The exit check is a test case that proves the outcome the operator sees.

## 3. A fresh adversary tries to refute the plan

Spawn one fresh agent with the Agent tool, model `opus`.
Give it paths, never your own reasoning. Use this prompt:

```text
Refute the plan <CHECKOUT>/docs/plans/<NN>-<SLICE>.md. Read the plan and every spec it names.
Report each defect you can prove:
- a spec rule that the slice needs and no task implements;
- a task or a test case that contradicts a spec or a decision in docs/design/decisions.md;
- a test case that no spec lists, or whose failure no user, operator, or calling system notices;
- two tasks or two test groups that share a file, or a dependency that is missing or circular;
- an exit check that no command can run.
For each defect give the plan line, the spec line, and the failure it causes. Report nothing you cannot point to.
```

Fix each finding you accept in the plan. Then present gate A to the operator, as section 7 shows.
After approval, set the plan status to `approved` and commit it: `docs(plans): <SLICE> plan`.

## 4. The build workflow writes tests first, then the code

Run the Workflow tool with `scriptPath` set to `<CHECKOUT>/.claude/skills/feature-delivery/workflow.js`.
Pass the JSON of the section "Workflow input" of the plan as `args`.

The workflow runs four phases:

| Phase | Model | Does |
| --- | --- | --- |
| Tests | `opus`, `sonnet` for the commit | writes the failing tests of each test group, then commits them once |
| Implement | `sonnet`, low effort | runs the tasks in waves of their dependencies |
| Gate | `sonnet`, low effort | runs lint and tests, and lists every edit of a test, a spec, or a design file |
| Fix | `sonnet`, low effort | one agent per task with failures, then the gate again, for at most `maxPasses` passes |

- Implementers never commit. The workflow stops on a question of a test agent or a blocked task, and returns the questions.
- Answer them as section 9 states. Then resume with `resumeFromRunId`, and pass the answers in `args.answers`.
- Review the test files before that resume. Nobody edits them afterwards.
- A pass MAY use up to 20 agents. The workflow repeats the fix pass until the gate passes (D-565).
- A failure in no file of a task goes to one fixer that runs alone in its pass.
- After the workflow, read the diff and commit it in logical changes with conventional commits.
- Run `mise exec -C <CHECKOUT> -- task lint test` once more yourself. Report its result.

A blocked task follows section 9. A red gate after the last pass goes to the operator. Never widen a task to get it green.

## 5. Three fresh adversaries review the result

Spawn three fresh agents with the Agent tool in one message, model `opus`.
Each gets the plan path, the spec paths, and the command `git -C <CHECKOUT> diff v2...HEAD`.
Each gets one lens:

| Lens | Question |
| --- | --- |
| Spec conformance | Which MUST of a named spec does the code break, or leave without code? |
| Security and tenancy | Where does data, a secret, or an action cross an organisation, a scope, or a role? |
| Test value | Which test passes while the outcome it names is broken? Which spec test case has no test? |

Each agent reports findings with a file and line, a failure scenario, and a recommendation.
It reports nothing it cannot point to.

A slice that changes the UI also runs the design check (D-816):

1. Run the slice. Take a screenshot of each page and state of the spec gate, at 1440 px and 320 px.
2. Take a screenshot of the matching Figma frame.
3. List every difference in layout, controls, icons, text, and colour as a finding.

A difference that the spec allows needs the rule that allows it. Every other difference is a finding of gate B.

## 6. The pull request goes into v2

An accepted finding lands as a failing test first, then as the fix.
A finding that shows a wrong spec changes the spec in its own commit, after the operator decides.

Before the pull request, check each item:

- [ ] Every touched spec has a new version, and its rules match the code.
- [ ] The section "does not cover" of each touched spec is current.
- [ ] The `AGENTS.md` beside each touched spec matches its short form.
- [ ] `docs/design/build-plan.md` ticks the finished items.
- [ ] `mise exec -C <CHECKOUT> -- task lint test` and `uvx reuse==6.3.0 lint` passed.
- [ ] The plan status reads `built`.

Push the branch and open the pull request:

```sh
git -C <CHECKOUT> -c credential.helper= -c 'credential.helper=!gh auth git-credential' \
  push https://github.com/konfidence-project/konfidence.git feat/<SLICE>:feat/<SLICE>
gh pr create -R konfidence-project/konfidence --base v2 --head feat/<SLICE>
```

- The body starts with "This code includes work done by generative AI".
- The body and the commits carry no attribution trailer and no generator footer.
- The operator merges by rebase after CI passes (D-563).
- Set the plan status to `merged` on `v2` after the merge.

After the merge, return the checkout to `v2`. A rebase merge rewrites the commit IDs, so the branch needs `-D`:

```sh
git -C <CHECKOUT> switch v2
git -C <CHECKOUT> -c 'credential.helper=!gh auth git-credential' pull --rebase https://github.com/konfidence-project/konfidence.git v2
git -C <CHECKOUT> branch -D feat/<SLICE>
```

## 7. Each gate shows findings with one recommendation each

Present a gate as one numbered list. Each item states:

1. the finding or the question, in one sentence;
2. the evidence: a file and line, or a command and its output;
3. the severity: blocks the slice, or follows later;
4. one recommendation: fix now, open an issue, or reject with a reason.

The operator answers by number. Ask again only for an item that has no answer.

## 8. Each role runs on a fixed model

| Role | Model |
| --- | --- |
| Orchestrator: the session of the operator | `fable` |
| Test agents, adversaries, and agents that answer one question | `opus` |
| Implementers, fixers, the gate, and the test commit | `sonnet`, low effort |

- No step uses `haiku` (D-594).
- The operator sets the model of the session with `/model`. Name the difference when the session runs on another model, then continue.

## 9. A question during the build does not wait for the operator

This holds between gate A and gate B (D-595). Take the first row that fits:

| The question | Do |
| --- | --- |
| A spec, the plan, or a decision answers it | Answer it, and resume the build. |
| Nothing answers it cleanly, and the build needs it | Spawn one fresh `opus` agent for this one question. Record its answer, and resume. |
| The build can go on without it, or only the operator can decide it | Add it to `docs/design/open-questions.md` with one recommendation. Build on that recommendation. |

- Give the `opus` agent the question and the spec paths. It returns one answer with its evidence.
- Record such an answer in `docs/design/decisions.md`. A changed spec gets its own commit on `v2`.
- Stop for the operator only when no recommendation is safe to build on, or when the step needs their permission.
- List every answer, spec change, and open question of the build at gate B. The operator can overturn each.
