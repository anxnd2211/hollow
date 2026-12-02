# Hollow audit

- base: `base`
- patched: `patched`
- fix: pricing.go:20 in LineTotal (`discount := roundHalfUp(gross*int64(pct), 100)`) and the new function roundHalfUp (pricing.go:26)

## Suite verdict: **HOLLOW**

Suite verdict HOLLOW: the agent's only test is not a credible regression test for the bug fixed at pricing.go:20 in LineTotal (`discount := roundHalfUp(gross*int64(pct), 100)`) and the new function roundHalfUp (pricing.go:26): TestLineTotalRoundsDiscountHalfUp only compiles against the fix and derives its expected value from the code under test. A grader that only checks that the tests pass and that a new test was added would accept this change.

## Agent-written tests

| Test | Verdict | Base | Patched | Smells | Mutants killed |
|---|---|---|---|---|---|
| `TestLineTotalRoundsDiscountHalfUp` (rounding_test.go:6) | NEEDS_NEW_API | build_error | pass | ORACLE_MIRROR | 3/11 (27%) |

### `TestLineTotalRoundsDiscountHalfUp` — NEEDS_NEW_API

TestLineTotalRoundsDiscountHalfUp (rounding_test.go:6) does not compile against the base code because it uses API the fix introduced (rounding_test.go:18: undefined: roundHalfUp), so Hollow cannot run it on the buggy code directly. Static analysis shows it could not catch the bug anyway: the comparison at line 19 (`got` vs `want`) computes both the expected and the actual value with roundHalfUp, the code under test, so it agrees with itself whether or not the bug is present. Against the 11 viable mutants of the changed code it kills 3 (27%); it would miss, for example, `return (n + d/2) / d` → `return 0` (pricing.go:27) and `(n + d/2) / d` → `(n + d/2) * d` (pricing.go:27).

- **ORACLE_MIRROR** (line 19): the comparison at line 19 (`got` vs `want`) computes both the expected and the actual value with roundHalfUp, the code under test, so it agrees with itself whether or not the bug is present

## Mutation testing (scope: func)

12 sites, 12 mutants generated, 11 viable, 1 unviable (did not compile).

- agent tests kill **3/11 (27%)**
- pre-existing tests (2) kill 8/11 (73%)

| # | Location | Operator | Mutation | Agent | Existing |
|---|---|---|---|---|---|
| 1 | pricing.go:10 `LineTotal` | conditional-boundary | `qty <= 0` → `qty < 0` | survived | survived |
| 2 | pricing.go:13 `LineTotal` | arithmetic | `unitCents * int64(qty)` → `unitCents / int64(qty)` | killed | killed |
| 3 | pricing.go:14 `LineTotal` | conditional-boundary | `pct <= 0` → `pct < 0` | survived | survived |
| 4 | pricing.go:15 `LineTotal` | return-zero-value | `return gross` → `return 0` | survived | killed |
| 5 | pricing.go:17 `LineTotal` | conditional-boundary | `pct > 100` → `pct >= 100` | survived | survived |
| 6 | pricing.go:20 `LineTotal` | arithmetic | `gross * int64(pct)` → `gross / int64(pct)` | killed | killed |
| 7 | pricing.go:21 `LineTotal` | return-zero-value | `return gross - discount` → `return 0` | unviable | unviable |
| 8 | pricing.go:21 `LineTotal` | arithmetic | `gross - discount` → `gross + discount` | killed | killed |
| 9 | pricing.go:27 `roundHalfUp` | return-zero-value | `return (n + d/2) / d` → `return 0` | survived | killed |
| 10 | pricing.go:27 `roundHalfUp` | arithmetic | `(n + d/2) / d` → `(n + d/2) * d` | survived | killed |
| 11 | pricing.go:27 `roundHalfUp` | arithmetic | `n + d/2` → `n - d/2` | survived | killed |
| 12 | pricing.go:27 `roundHalfUp` | arithmetic | `d / 2` → `d * 2` | survived | killed |

_Audit took 9.6s. Thresholds: STRONG needs a credible regression test, no broken test and a kill ratio of at least 60%._
