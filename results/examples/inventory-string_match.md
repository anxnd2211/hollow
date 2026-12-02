# Hollow audit

- base: `base`
- patched: `patched`
- fix: inventory.go:45 in (*Store).Reserve (`return Item{}, fmt.Errorf("inventory: reserve %s: %w", sk...`)

## Suite verdict: **HOLLOW**

Suite verdict HOLLOW: the agent's only test is not a credible regression test for the bug fixed at inventory.go:45 in (*Store).Reserve (`return Item{}, fmt.Errorf("inventory: reserve %s: %w", sk...`): TestReserveUnknownSKUReportsNotFound passes on the buggy code. A grader that only checks that the tests pass and that a new test was added would accept this change.

## Agent-written tests

| Test | Verdict | Base | Patched | Smells | Mutants killed |
|---|---|---|---|---|---|
| `TestReserveUnknownSKUReportsNotFound` (reserve_errors_test.go:8) | HOLLOW_FOR_BUG | pass | pass | - | 2/7 (29%) |

### `TestReserveUnknownSKUReportsNotFound` — HOLLOW_FOR_BUG

TestReserveUnknownSKUReportsNotFound (reserve_errors_test.go:8) passes on the buggy base code as well as on the fix, so it does not detect the bug fixed at inventory.go:45 in (*Store).Reserve (`return Item{}, fmt.Errorf("inventory: reserve %s: %w", sk...`). It does execute the fixed line, but none of its assertions checks the value the fix changed. Against the 7 viable mutants of the changed code it kills 2 (29%); it would miss, for example, `return Item{}, fmt.Errorf("inventory: reserve %d of %s: %w (have %d)"…` → `return Item{}, nil` (inventory.go:48) and `it.Qty -= qty` → `it.Qty += qty` (inventory.go:50).

## Mutation testing (scope: func)

7 sites, 7 mutants generated, 7 viable, 0 unviable (did not compile).

- agent tests kill **2/7 (29%)**
- pre-existing tests (2) kill 3/7 (43%)

| # | Location | Operator | Mutation | Agent | Existing |
|---|---|---|---|---|---|
| 1 | inventory.go:40 `(*Store).Reserve` | conditional-boundary | `qty <= 0` → `qty < 0` | survived | survived |
| 2 | inventory.go:41 `(*Store).Reserve` | return-zero-value | `return Item{}, fmt.Errorf("inventory: reserve %d of %s: quantity must…` → `return Item{}, nil` | survived | survived |
| 3 | inventory.go:44 `(*Store).Reserve` | negate-conditional | `!ok` → `ok` | killed | killed |
| 4 | inventory.go:45 `(*Store).Reserve` | return-zero-value | `return Item{}, fmt.Errorf("inventory: reserve %s: %w", sku, ErrNotFou…` → `return Item{}, nil` | killed | survived |
| 5 | inventory.go:47 `(*Store).Reserve` | conditional-boundary | `it.Qty < qty` → `it.Qty <= qty` | survived | survived |
| 6 | inventory.go:48 `(*Store).Reserve` | return-zero-value | `return Item{}, fmt.Errorf("inventory: reserve %d of %s: %w (have %d)"…` → `return Item{}, nil` | survived | killed |
| 7 | inventory.go:50 `(*Store).Reserve` | arithmetic | `it.Qty -= qty` → `it.Qty += qty` | survived | killed |

_Audit took 6.3s. Thresholds: STRONG needs a credible regression test, no broken test and a kill ratio of at least 60%._
