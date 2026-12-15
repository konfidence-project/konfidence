# Template for a SPEC.md

Copy this file to `SPEC.md` next to the code that implements the concept.
Replace every `<…>` placeholder, and delete the guidance in italics.
Keep the section order, and drop a section only when it has nothing to say.

```markdown
# <Concept> specification

**Version:** 0.1.0 · **Status:** draft · **Decisions:** D-<NNN>
**Implementation plan:** `<path or none>`

<Two or three sentences: what the concept is, who reads this spec, which package implements it.>

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `<module path>`. "A caller" means <who>.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| <term> | <one sentence> |

## 3. <A statement about the flow>

<One diagram in a text block that shows the mechanism, with labelled edges.>

## 4. to N. <One claim per section>

<Go signatures first, then the rules as a list of MUST, SHOULD, and MAY sentences.>
<Tables for fields, constraints, errors, and outcomes.>

## N+1. Conformance is tested <how>

<Which violation fails where, and which test double callers use.>

## N+2. A <thing> changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |

## N+3. Version 0.1.0 does not cover these cases

- <open point>

## Appendix A. Example: <a real use>

<Code from the repository, not invented code.>
```
