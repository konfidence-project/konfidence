# Plan <NN>: <OUTCOME_THE_OPERATOR_SEES>

**Slice:** <SLICE> · **Branch:** `feat/<SLICE>` · **Status:** draft
**Specs:** <SPEC_PATH> <VERSION>, … · **Decisions:** D-…

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: <ONE_SENTENCE_A_PERSON_NOTICES>
- Exit check: test case <T-ID>, run by `mise exec -C <CHECKOUT> -- task lint test`.

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `<SPEC_PATH>` | <VERSION> | <SECTIONS> |

## The slice leaves these cases out

- <CASE>, which slice <LATER_SLICE> covers.

## These test cases prove the slice

Copy each case from its spec. A case that no spec lists goes to the open questions.

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-1 | <CASE_FROM_SPEC> | `<SPEC_PATH>` §<N> | G-1 |

## The tasks run in waves of their dependencies

Two tasks never share a file. The task that owns the protobuf files runs `task generate`.

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-1 | `<PATH>` | none | `<SPEC_PATH>` §<N> |

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "<SLICE>",
  "checkout": "<CHECKOUT>",
  "plan": "<CHECKOUT>/docs/plans/<NN>-<SLICE>.md",
  "scope": "<COMMIT_SCOPE>",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-1",
      "cases": ["T-1"],
      "files": ["<TEST_FILE_PATH>"],
      "specs": ["<SPEC_PATH>"]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": ["<PATH>"],
      "dependsOn": [],
      "specs": ["<SPEC_PATH>"],
      "rules": "<SECTIONS_AND_WHAT_TO_BUILD>"
    }
  ]
}
```

## Open questions

1. <QUESTION> Recommendation: <ANSWER>.
