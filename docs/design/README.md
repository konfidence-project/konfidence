# Konfidence redesign workspace

This folder collects requirements and decisions for the Konfidence redesign.
It is for engineers who take part in the design discussions.
Read it to find the active stage, the settled decisions, and the place to record new ones.

The pitch, the films, and the UI drafts stay outside the repository (D-163).

## The work ends with a pitch, a diagram, and UI drafts

Everything in this folder exists to produce three deliverables:

- A pitch for the rough product (D-029).
- A drawn architecture diagram.
- First UI drafts in Figma.

## Six files hold the state of the design

| File | Holds |
|------|-------|
| `requirements.md` | What Konfidence must do; every entry has an ID plus a source |
| `decisions.md` | Settled decisions, each with the alternatives it rejected |
| `open-questions.md` | Questions without an answer, each tied to a stage |
| `glossary.md` | The one term for each thing, with its definition |
| `stages/<NN>-<name>.md` | Working notes for one stage, created when the stage starts |
| `build-plan.md` | The phases that build the v2 branch, with their status |

`decisions.md` is authoritative.
If a stage note and `decisions.md` disagree, `decisions.md` wins.

Use the terms of `glossary.md` in every file of this folder.

## The design runs top-down in eleven stages

Each stage answers one question.
Stages 1 to 3 define what the system knows.
Stages 4 to 7 define how state moves.
Stages 8 to 10 turn the result into the deliverables.

| Stage | Question the stage answers | Output |
|-------|----------------------------|--------|
| 0 Frame | What is Konfidence, who uses it, and what is out of scope? | Positioning, personas, scale numbers, non-goals, carry-over from the October design |
| 1 Domain model | Which entities exist and how do they relate? | `glossary.md`, entity diagram |
| 2 Tenancy and identity | How are projects isolated, and how does each actor prove who it is? | Isolation model, human access model, workload identity with SPIFFE, Vault integration |
| 3 Git workflow | How does a commit become intended state? | Repository contract, credential model, change detection, Git-versus-database authority split |
| 4 Control plane | Which services run centrally, and what does the database hold? | Service map, schema boundaries, API shape, availability model |
| 5 Cluster connection | How does a cluster join and stay connected? | Enrolment flow, trust model, transport, connection scaling |
| 6 Sync | How does intended state reach a cluster, and how does status return? | Delivery protocol, apply mechanism, status and drift model, rollback |
| 7 Rollout | How does a change move across the fleet? | Targeting, waves, gates, pause, abort |
| 8 Control view | What does an operator see and do? | Screen list, navigation, Figma drafts |
| 9 Failure and security | What breaks, who attacks, and how does the system degrade? | Threat model, failure modes, upgrade and compatibility rules, audit |
| 10 Synthesis | Does the design hold together? | Pitch, architecture diagram |

Stage 8 runs twice.
A wireframe pass follows stage 1 and tests the domain model against the control view.
The full pass follows stage 7.

## Each stage follows the same loop

1. One person states their position on the stage question.
2. The others ask questions and name trade-offs, risks, and conflicts with earlier decisions.
3. The group settles each point or parks it.
4. Settled points go to `decisions.md`, new requirements to `requirements.md`, parked points to `open-questions.md`.

A stage closes when its question has an answer and no open question blocks the next stage.
A closed stage reopens only through a new entry in `decisions.md` that names the decision it replaces.

## Entries carry stable IDs

Requirements use `R-001`, decisions `D-001`, and open questions `Q-001`.
IDs never change and never get reused.
A replaced decision stays in the log and links to its successor.
