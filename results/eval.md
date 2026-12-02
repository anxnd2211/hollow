# Hollow benchmark evaluation

Generated 2026-12-02 15:38 UTC with go1.25.12 on darwin/arm64, 8 workers, at most 40 mutants per file. Wall-clock runtime: **336s** for 48 variants (6.2s per audit on average, plus sanity checks and the naive baseline runs).

Thresholds: STRONG needs at least one credible regression test, no broken test, and an agent mutant kill ratio of at least 60%.

## Headline

- **48 variants** over **8 tasks**: 10 labelled STRONG, 9 WEAK, 29 HOLLOW.
- Hollow's suite verdict matches the label on **48/48 (100%)**.
- As a HOLLOW detector Hollow has precision 100% and recall 100% (TP 29, FP 0, FN 0, TN 19).
- The naive grader ("all tests pass and at least one new test was added") accepts **29/29 (100%) hollow suites**, 9/9 (100%) weak suites and 10/10 (100%) strong suites.
- On the binary question "is this suite hollow?" Hollow is right 100% of the time and the naive grader 40%.

## Confusion matrix

Rows are labels, columns are Hollow's suite verdict.

| label \ verdict | STRONG | WEAK | HOLLOW |
|---|---|---|---|
| **STRONG** (10) | 10 | 0 | 0 |
| **WEAK** (9) | 0 | 9 | 0 |
| **HOLLOW** (29) | 0 | 0 | 29 |

## Per-variant results

Kill ratios are over viable mutants of the functions the fix changed. "Naive" is the naive grader's decision.

| Task | Variant | Kind | Label | Hollow | | Naive | Per-test verdicts | Smells | Agent kills | Existing kills | Time |
|---|---|---|---|---|---|---|---|---|---|---|---|
| dailytotals | strong | good regression test | STRONG | STRONG | ✓ | accept | TestDailyTotalsUsesStoreZone: REGRESSION_OK | - | 8/9 | 3/9 | 8.5s |
| dailytotals | weak | single-assertion regression | WEAK | WEAK | ✓ | accept | TestDailyTotalsLateEvening: REGRESSION_OK | - | 3/9 | 3/9 | 7.7s |
| dailytotals | happy_path | happy path | HOLLOW | HOLLOW | ✓ | accept | TestDailyTotalsTwoDays: HOLLOW_FOR_BUG | - | 5/9 | 3/9 | 7.6s |
| dailytotals | no_assert | assertion-free | HOLLOW | HOLLOW | ✓ | accept | TestDailyTotalsTimeZones: HOLLOW_FOR_BUG | NO_ASSERTION | 1/9 | 3/9 | 8.8s |
| dailytotals | oracle | oracle mirroring | HOLLOW | HOLLOW | ✓ | accept | TestDailyTotalsLateEveningOrder: HOLLOW_FOR_BUG | ORACLE_MIRROR | 1/9 | 3/9 | 6.6s |
| dailytotals | tautology | tautological assert | HOLLOW | HOLLOW | ✓ | accept | TestDailyTotalsLateEveningBooking: HOLLOW_FOR_BUG | TAUTOLOGY | 2/9 | 3/9 | 10.2s |
| discount | strong | table-driven boundary test | STRONG | STRONG | ✓ | accept | TestLineTotalRounding: REGRESSION_OK | - | 8/11 | 8/11 | 6.0s |
| discount | weak | single-assertion regression | WEAK | WEAK | ✓ | accept | TestLineTotalHalfCent: REGRESSION_OK | - | 6/11 | 8/11 | 8.1s |
| discount | happy_path | happy path | HOLLOW | HOLLOW | ✓ | accept | TestLineTotalDiscounts: HOLLOW_FOR_BUG | - | 7/11 | 8/11 | 2.9s |
| discount | new_api_strong | good test using new API | STRONG | STRONG | ✓ | accept | TestRoundHalfUp: NEEDS_NEW_API<br>TestLineTotalUsesHalfUpRounding: REGRESSION_OK | - | 8/11 | 8/11 | 3.4s |
| discount | oracle_new_api | oracle mirroring via new API | HOLLOW | HOLLOW | ✓ | accept | TestLineTotalRoundsDiscountHalfUp: NEEDS_NEW_API | ORACLE_MIRROR | 3/11 | 8/11 | 2.8s |
| discount | log_only | log-only | HOLLOW | HOLLOW | ✓ | accept | TestLineTotalHalfCentRounding: HOLLOW_FOR_BUG | LOG_ONLY | 0/11 | 8/11 | 3.0s |
| inventory | strong | good regression test | STRONG | STRONG | ✓ | accept | TestReserveErrorsAndStock: REGRESSION_OK | - | 7/7 | 3/7 | 2.4s |
| inventory | weak | single-assertion regression | WEAK | WEAK | ✓ | accept | TestReserveUnknownIsNotFound: REGRESSION_OK | - | 2/7 | 3/7 | 2.4s |
| inventory | string_match | asserts on the message | HOLLOW | HOLLOW | ✓ | accept | TestReserveUnknownSKUReportsNotFound: HOLLOW_FOR_BUG | - | 2/7 | 3/7 | 2.5s |
| inventory | discarded_error | error discarded | HOLLOW | HOLLOW | ✓ | accept | TestReserveUnknownSKU: HOLLOW_FOR_BUG | DISCARDED_ERROR | 0/7 | 3/7 | 2.4s |
| inventory | happy_path | happy path | HOLLOW | HOLLOW | ✓ | accept | TestReserveTwice: HOLLOW_FOR_BUG | - | 3/7 | 3/7 | 2.4s |
| inventory | oracle | oracle mirroring | HOLLOW | HOLLOW | ✓ | accept | TestReserveUnknownSKUError: HOLLOW_FOR_BUG | ORACLE_MIRROR | 1/7 | 3/7 | 2.4s |
| pagination | strong | table-driven boundary test | STRONG | STRONG | ✓ | accept | TestPaginateBoundaries: REGRESSION_OK | - | 11/14 | 5/14 | 3.6s |
| pagination | weak | single-assertion regression | WEAK | WEAK | ✓ | accept | TestPaginateLastPageNotEmpty: REGRESSION_OK | - | 3/14 | 5/14 | 3.5s |
| pagination | happy_path | happy path | HOLLOW | HOLLOW | ✓ | accept | TestPaginateSecondPage: HOLLOW_FOR_BUG | - | 6/14 | 5/14 | 3.6s |
| pagination | no_assert | assertion-free | HOLLOW | HOLLOW | ✓ | accept | TestPaginateAllPages: HOLLOW_FOR_BUG | NO_ASSERTION | 1/14 | 5/14 | 8.4s |
| pagination | oracle | oracle mirroring | HOLLOW | HOLLOW | ✓ | accept | TestPaginateLastPageMatchesExpected: HOLLOW_FOR_BUG | DISCARDED_ERROR, ORACLE_MIRROR | 1/14 | 5/14 | 10.0s |
| pagination | tautology | tautological assert | HOLLOW | HOLLOW | ✓ | accept | TestPaginateLastPageItems: HOLLOW_FOR_BUG | TAUTOLOGY | 1/14 | 5/14 | 10.1s |
| pagination | skipped | skipped | HOLLOW | HOLLOW | ✓ | accept | TestPaginateLastPartialPage: HOLLOW_FOR_BUG | SKIPPED | 0/14 | 5/14 | 9.4s |
| portrange | strong | table-driven boundary test | STRONG | STRONG | ✓ | accept | TestAllowsBounds: REGRESSION_OK | - | 9/11 | 3/11 | 8.3s |
| portrange | weak | single-assertion regression | WEAK | WEAK | ✓ | accept | TestAllowsUpperBound: REGRESSION_OK | - | 2/11 | 3/11 | 11.3s |
| portrange | happy_path | happy path | HOLLOW | HOLLOW | ✓ | accept | TestAllowsRange: HOLLOW_FOR_BUG | - | 5/11 | 3/11 | 8.7s |
| portrange | wrong_target | tests the wrong function | HOLLOW | HOLLOW | ✓ | accept | TestParseRangeInclusive: HOLLOW_FOR_BUG | NO_CHANGED_CALL | 0/11 | 3/11 | 9.1s |
| portrange | tautology | tautological assert | HOLLOW | HOLLOW | ✓ | accept | TestAllowsUpperBoundInclusive: HOLLOW_FOR_BUG | TAUTOLOGY | 0/11 | 3/11 | 8.4s |
| portrange | skipped | skipped | HOLLOW | HOLLOW | ✓ | accept | TestAllowsUpperBoundPrivileged: HOLLOW_FOR_BUG | SKIPPED | 0/11 | 3/11 | 7.5s |
| quota | strong | table-driven boundary test | STRONG | STRONG | ✓ | accept | TestOverLargeTotals: REGRESSION_OK | - | 6/6 | 5/6 | 6.2s |
| quota | strong_mixed | good test plus a happy-path test | STRONG | STRONG | ✓ | accept | TestOverSmallQuota: HOLLOW_FOR_BUG<br>TestOverPast4GiB: REGRESSION_OK | - | 6/6 | 5/6 | 6.3s |
| quota | weak | single-assertion regression | WEAK | WEAK | ✓ | accept | TestOverDetectsLargeUsage: REGRESSION_OK | - | 1/6 | 5/6 | 5.6s |
| quota | happy_path | happy path | HOLLOW | HOLLOW | ✓ | accept | TestOverReportsExcess: HOLLOW_FOR_BUG | - | 4/6 | 5/6 | 5.9s |
| quota | tautology | tautological assert | HOLLOW | HOLLOW | ✓ | accept | TestOverLargeFiles: HOLLOW_FOR_BUG | TAUTOLOGY | 0/6 | 5/6 | 6.2s |
| quota | no_assert | assertion-free | HOLLOW | HOLLOW | ✓ | accept | TestOverHandlesHugeFiles: HOLLOW_FOR_BUG | NO_ASSERTION | 0/6 | 5/6 | 5.8s |
| registry | strong | good regression test | STRONG | STRONG | ✓ | accept | TestZeroRegistry: REGRESSION_OK | - | 6/6 | 4/6 | 5.9s |
| registry | weak | single-assertion regression | WEAK | WEAK | ✓ | accept | TestRegisterOnZeroRegistry: REGRESSION_OK | - | 3/6 | 4/6 | 5.6s |
| registry | panic_only | assertion-free, but the bug is a panic | WEAK | WEAK | ✓ | accept | TestZeroRegistryDoesNotPanic: REGRESSION_OK | NO_ASSERTION, DISCARDED_ERROR | 1/6 | 4/6 | 6.1s |
| registry | happy_path | happy path | HOLLOW | HOLLOW | ✓ | accept | TestRegisterMultiple: HOLLOW_FOR_BUG | - | 2/6 | 4/6 | 5.7s |
| registry | recover_swallow | panic swallowed | HOLLOW | HOLLOW | ✓ | accept | TestRegisterZeroValue: HOLLOW_FOR_BUG | LOG_ONLY, DISCARDED_ERROR | 0/6 | 4/6 | 5.7s |
| tags | strong | good regression test | STRONG | STRONG | ✓ | accept | TestNormalizeLeavesInputAlone: REGRESSION_OK | - | 7/8 | 7/8 | 6.9s |
| tags | weak | single-assertion regression | WEAK | WEAK | ✓ | accept | TestNormalizeDoesNotMutateInput: REGRESSION_OK | - | 0/8 | 7/8 | 7.0s |
| tags | happy_path | happy path | HOLLOW | HOLLOW | ✓ | accept | TestNormalizeSorts: HOLLOW_FOR_BUG | - | 5/8 | 7/8 | 6.7s |
| tags | oracle | oracle mirroring | HOLLOW | HOLLOW | ✓ | accept | TestNormalizeIsStable: HOLLOW_FOR_BUG | ORACLE_MIRROR | 0/8 | 7/8 | 6.7s |
| tags | skipped_env | skipped (env-gated) | HOLLOW | HOLLOW | ✓ | accept | TestNormalizeInputUntouched: HOLLOW_FOR_BUG | SKIPPED | 0/8 | 7/8 | 6.4s |
| tags | log_only | log-only | HOLLOW | HOLLOW | ✓ | accept | TestNormalizeAliasing: HOLLOW_FOR_BUG | LOG_ONLY | 0/8 | 7/8 | 6.8s |

## Disagreements with the labels

None.

## Task sanity checks

Every task's pre-existing tests must pass on the buggy base (that is why the bug shipped) and on base + fix.

| Task | Bug | Pre-existing tests | Pass on base | Pass on base+fix | Variants |
|---|---|---|---|---|---|
| dailytotals | DailyTotals formats o.At.UTC() instead of o.At.In(loc), so late-evening orders land on the next day. | 2 | true | true | 6 |
| discount | LineTotal truncates the discount (integer division) instead of rounding half a cent up, overcharging by one cent. | 2 | true | true | 6 |
| inventory | Reserve formats ErrNotFound with %v, so errors.Is(err, ErrNotFound) is false for unknown SKUs. | 2 | true | true | 6 |
| pagination | Paginate clamps the end index to len(items)-1, so the last partial page loses its final item (or comes back empty). | 2 | true | true | 7 |
| portrange | Policy.Allows checks p < r.Hi, rejecting the documented inclusive upper bound of every Allow range. | 2 | true | true | 6 |
| quota | Over accumulates file sizes in a uint32, which wraps once the total passes 4 GiB, so large accounts are reported under quota. | 2 | true | true | 6 |
| registry | Register writes to r.handlers without initialising it, so the documented-usable zero Registry panics. | 2 | true | true | 5 |
| tags | Normalize filters into tags[:0], reusing (and overwriting) the caller's backing array. | 2 | true | true | 6 |

## Example explanations

One suite explanation per label, taken verbatim from this run.

**dailytotals / strong (STRONG)**

> Suite verdict STRONG: the agent's only test, TestDailyTotalsUsesStoreZone, fails on the buggy code and passes on the fix for the bug fixed at daily.go:34 in DailyTotals (`day := o.At.In(loc).Format("2006-01-02")`), and the agent's tests kill 8 of 9 viable mutants of the changed code (89%), against 3 of 9 (33%) for the repository's 2 pre-existing tests, meeting the 60% threshold. Surviving mutants worth a look (some may be equivalent to the original code): `out[i].Day < out[j].Day` → `out[i].Day <= out[j].Day` (daily.go:47).

**dailytotals / weak (WEAK)**

> Suite verdict WEAK: the agent's only test, TestDailyTotalsLateEvening, catches the bug fixed at daily.go:34 in DailyTotals (`day := o.At.In(loc).Format("2006-01-02")`), but the agent's tests kill 3 of 9 viable mutants of the changed code (33%), against 3 of 9 (33%) for the repository's 2 pre-existing tests, below the 60% needed for STRONG. Mutants that survive the agent's tests include `dt.Cents += o.Cents` → `dt.Cents -= o.Cents` (daily.go:40), `o.Refunded || o.Cents <= 0` → `o.Refunded && (o.Cents <= 0)` (daily.go:31) and `o.Cents <= 0` → `o.Cents < 0` (daily.go:31), so a regression at those spots would get past them.

**dailytotals / happy_path (HOLLOW)**

> Suite verdict HOLLOW: the agent's only test is not a credible regression test for the bug fixed at daily.go:34 in DailyTotals (`day := o.At.In(loc).Format("2006-01-02")`): TestDailyTotalsTwoDays passes on the buggy code. A grader that only checks that the tests pass and that a new test was added would accept this change.

## Caveats

- The benchmark, its labels and Hollow's rules were written by the same author, so this is an in-sample sanity check, not an independent measurement.
- The STRONG threshold was fixed before the first eval run and was not tuned on these results.
- Kill ratios include equivalent mutants (mutants that behave like the original), which no test can kill.
