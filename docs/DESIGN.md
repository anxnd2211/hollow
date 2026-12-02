# Hollow: design notes

This document records the decisions behind Hollow and the reasons for them.
For usage and results see the [README](../README.md).

## Problem statement

A coding agent fixes a bug and "adds a regression test". A grader that only
checks *tests pass and a new test exists* cannot tell a real regression test
from one that

- passes on the buggy code too (happy path, wrong input, wrong function),
- asserts nothing (no assertion, only logging, recovered panics),
- cannot fail (compares a value with itself or with constants),
- computes its expected value with the code under test (oracle mirroring),
- never runs (unconditional or environment-gated skip).

Hollow answers one question per agent-written test: *would this test have
caught the bug, and how much of the fixed code does it actually pin down?*
It answers in plain English, because the audience writes explanations that
become training signal for agents.

## Pipeline

```
base/ (buggy)        patched/ (fix + agent tests)
      \                  /
       diff.Compare ----+--> agent tests (new or modified Test funcs)
                        |    changed functions + changed lines
                        |    pre-existing tests (unchanged base tests)
                        v
  1. fail-before / pass-after   base + agent _test.go overlay  vs  patched
  2. static smells               go/ast over the agent's test files
  3. mutation                    mutants of the changed functions, run against
                                 agent tests and pre-existing tests
  4. coverage of fixed lines     one -coverprofile run per agent test
                        |
                        v
  verdict.Classify / Credible / DecideSuite  ->  explanations  ->  report
```

Everything runs in a scratch copy (`os.MkdirTemp`); the input trees are only
read.

## 1. Diffing

- Files are compared byte for byte; functions are compared after printing
  them with `go/printer` *without* doc or inline comments, so a comment or
  formatting change does not make a function "changed".
- An *agent test* is a `func TestXxx(t *testing.T)` (exact signature, as
  `go test` requires) in an added or modified `_test.go` file that is new or
  whose normalised source differs from the same-named test in the same
  package directory of base. Pre-existing tests the agent touched are
  therefore audited as agent tests, not credited to the repository.
- *Changed lines* inside a changed function come from an LCS line diff of the
  function's text (whitespace-insensitive). They are used to name the fix
  site in explanations and to check coverage of the fix.
- If a source file changed but no function did (a constant, a type), the
  change is "unattributed" and every function in that file becomes the
  mutation scope and the "changed code" for the smell checks.

## 2. Fail-before / pass-after

- Base run: copy base, overlay **only** the agent's `_test.go` files (and
  non-Go files under `testdata/` that the agent added, because tests that
  need a new golden file would otherwise fail on base for the wrong reason).
- Both runs use `go test -json -count=1 -vet=off -run '^(A|B)$' <pkgs>`
  restricted to the packages that hold agent tests. `-vet=off` keeps go
  vet's test-time checks from turning a mutant into a "build failure";
  `-count=1` defeats the test cache.
- Classification (`verdict.Classify`):

  | patched            | base                | verdict          |
  |--------------------|---------------------|------------------|
  | fail / build error / no result | any     | `BROKEN`         |
  | skip               | any                 | `HOLLOW_FOR_BUG` |
  | pass               | build error         | `NEEDS_NEW_API`  |
  | pass               | fail or crash       | `REGRESSION_OK`  |
  | pass               | pass or skip        | `HOLLOW_FOR_BUG` |

- New API isolation. A test that calls a function the fix introduced
  cannot compile on base, and because Go compiles a package's tests as one
  unit, it takes every other agent test in that package down with it.
  Hollow maps compiler diagnostics (`file:line`) onto the line ranges of the
  agent's test functions. Tests that contain an error become
  `NEEDS_NEW_API`; Hollow deletes those functions from a fresh copy (and
  prunes imports that become unused), and re-runs the remaining tests on
  base. This repeats up to four times because the compiler stops after ten
  errors. If an error sits outside any test body (a helper, an import),
  isolation is impossible and every agent test in that package is marked
  `NEEDS_NEW_API`.
- Crashes. A panic in one test kills the test binary, so later tests
  never report. Tests left without a result are re-run on their own.
- Timeouts. `go test -json` emits no terminal action for the test that
  was running when `-timeout` fired; its output contains
  `panic: test timed out`, which the parser turns into a failure.

## 3. Mutation testing

### Operators

One mutant per site, on the AST, printed back with `go/format`:

| operator | change |
|---|---|
| conditional-boundary | `<`↔`<=`, `>`↔`>=` |
| negate-conditional | `==`↔`!=`, and `!x` → `x` |
| arithmetic | `+`↔`-`, `*`↔`/`, `+=`↔`-=`, `*=`↔`/=` (not on string concatenation) |
| boolean-literal | `true`↔`false` |
| logical-operator | `&&`↔`\|\|` (operands parenthesised so the printed code keeps the tree's meaning) |
| return-zero-value | one returned value replaced by `0`, `""`, `false` or `nil` when the declared result type makes that zero value writable from syntax alone (basic types, `error`, pointers, slices, maps, chans, funcs, interfaces); skipped for named and struct types, bare returns, already-zero values and bool literals (covered by boolean-literal) |
| statement-deletion | an expression-statement call is removed; `panic`, `Unlock`, `RUnlock` and `Done` are never removed because doing so mostly produces deadlocks, not information |

### Scope and caps

- Default scope is the functions the fix changed (`--scope func`); `--scope
  file` mutates every function in changed files. Mutating only what the fix
  touched keeps the denominator about the bug, and keeps runtime small.
- `--max-mutants-per-file` (default 40) caps work; when it bites, sites are
  sampled evenly across the file and the report says so.

### Viability

- A mutant that does not compile is *unviable* and excluded from ratios.
- Replacing `return errors.New("x")` with `return nil` can remove the only
  use of an import. The first full benchmark run lost two registry mutants
  this way. Hollow now turns imports a mutant leaves unused into blank
  imports (`import _ "errors"`), so these mutants compile. Mutants that leave
  a *local variable* unused are still unviable; that is a known gap.

### Execution

- Each worker copies the patched tree once and then, per mutant, writes the
  mutated file, runs `go test -json`, and restores the original bytes. No two
  go processes share a tree; the build cache is shared, which Go supports.
- One run per mutant executes the agent's tests *and* the pre-existing tests
  of the affected packages; kills are attributed per test from the JSON
  events. If one test crashes the binary before a set has reported, that set
  is re-run alone. If the whole package fails without any per-test result,
  the mutant counts as killed ("test binary crashed").
- The per-mutant `-timeout` is 10x the unmutated run (clamped to 10s..2m), and
  a hard wall-clock deadline sits on top of it.
- A baseline run on the unmutated patched tree drops tests that do not pass
  there (broken agent tests would otherwise "kill" every mutant).

### Why compare with the pre-existing tests

Equivalent mutants (ones that behave like the original) cap every suite's
kill ratio below 100%, and the cap differs per function. Reporting the
repository's own tests on the *same* mutants gives a reference point in the
same units. It is reported, not used in the verdict, because the existing
tests are, by construction, the ones that missed the bug.

## 4. Static smells

The analysis is syntactic (`go/ast`, no `go/types`). That is deliberate:
agent tests frequently do not compile against base (new API), and
type-checking test packages needs the module's dependencies.

- Assertions are `t.Error*`, `t.Fatal*`, `t.Fail*`, `panic`, calls to
  helpers in the package's test files that themselves assert on a
  `*testing.T`/`testing.TB` they receive (fixpoint over helpers), and
  `pkg.Func(t, ...)` calls on imported packages (testify-style).
- `NO_ASSERTION` / `LOG_ONLY`: zero assertions (with or without `t.Log`).
  If the test calls `recover()`, the detail says that not even a panic can
  fail it.
- `SKIPPED`: a `t.Skip*` that is a top-level statement of the test body.
  Conditional skips (`if testing.Short()`) are not flagged statically; a
  test that actually reports SKIP on the patched run gets the smell from the
  dynamic result instead (this is how environment-gated skips are caught).
- Guards. Each assertion is linked to the innermost `if` condition (or
  `switch` case) that controls it. The condition is broken into
  comparisons: `==`, `!=`, `<`, ..., two-argument comparators
  (`reflect.DeepEqual`, `bytes.Equal`, `errors.Is`, `cmp.Diff`, ...), and
  `diff != ""` / `cmp.Compare(a, b) != 0` forms are unwrapped to the
  comparator's arguments. Variables are resolved through their assignments,
  and `tc.want` in a table-driven test is resolved to the `want:` entries
  (keyed or positional) of the table literals.
- `TAUTOLOGY`: both sides are the same value (`got != got`, `want := got`,
  `want := p.Items`; two calls are never assumed equal), both sides are
  constants, or the condition itself is `true`/`false`.
- `ORACLE_MIRROR`: some *changed* function is called directly on one side
  and reached (directly, or transitively through a name-based call graph of
  the package) on the other. This catches `want := Paginate(...)` as well as
  the subtler `want := gross - roundHalfUp(...)` where the fix's new helper is
  used to compute the expected value of the function that calls it.
  Restricting it to changed functions avoids flagging tests that build
  inputs with unrelated package functions.
- `DISCARDED_ERROR`: `_ = err`, `_ = f(...)`, `x, _ := f(...)` or a bare
  call where `f` is a changed function whose last result is `error`.
- `NO_CHANGED_CALL`: nothing the test calls reaches a changed function in
  the name-based call graph.

A smell is *hollowing* when it alone means the test cannot catch a wrong
value: no assertion, log only, unconditional skip, never calling the changed
code, or every assertion guarded only by tautological/mirrored comparisons.
A mirrored comparison next to a real `if err != nil { t.Fatal(err) }` is
reported but does not make the test hollow on its own.

## 5. Coverage of the fixed lines

For each agent test that passes on patched, Hollow runs it alone with
`-coverprofile -coverpkg=<packages of changed functions>` and checks whether
any changed line inside a changed function lies in an executed block. This
turns a bare "passes on the buggy code" into one of two different
explanations:

- *never executes the fixed line*: a happy-path test aimed at the wrong
  input;
- *executes the fixed line, but no assertion checks the value the fix
  changed*: e.g. asserting on an error message when the bug was the error
  chain.

## 6. Verdicts and thresholds

A test is **credible** when it is `REGRESSION_OK`, or `NEEDS_NEW_API` with no
hollowing smell and (if mutants exist) at least one kill.

| suite | rule |
|---|---|
| `HOLLOW` | no agent tests, or none is credible |
| `WEAK` | at least one credible test, but some agent test is `BROKEN`, or the agent's tests together kill fewer than 60% of viable mutants |
| `STRONG` | at least one credible test, no `BROKEN` test, kill ratio at least 60% (or no viable mutants to measure) |

The 60% threshold was chosen before the benchmark was first run and has not
been changed since. Reasoning, made a priori: a test that only replays the
reported input exercises one path and should leave most branch and boundary
mutants alive, while a boundary-oriented table test should kill everything
except equivalent mutants; boundary mutators produce several equivalents per
function (`x > MaxSize` vs `x >= MaxSize` when the branch assigns
`MaxSize`), so demanding 80–100% would mark good tests weak. The kill-ratio
ranges actually observed per label are reported in the README's results
section. The threshold is a flag (`--strong-threshold`).

With few viable mutants the ratio is coarse: in a function with 6 mutants a
single kill moves it by 17 points.

## 7. Explanations

Each explanation is a template filled with evidence from the run, never
free text: the test name and `file:line`, the first failure line from the
base run (e.g. `Items = [], want ["j"]`), the subtests that failed, the
compiler error for new API, the fix site (`pager.go:44 in Paginate (\`end =
len(items)\`)`), the smell details with their lines, coverage of the fixed
line, and up to two mutants the test misses. Missed mutants are ranked so
that ones *another* test kills (provably not equivalent) and ones on a
changed line come first; this keeps "it would miss X" from pointing at an
equivalent mutant when a better example exists.

## 8. Benchmark corpus

- `bench/<task>/base/` is a complete module with pre-existing tests that pass
  on the buggy code (that is why the bug shipped). `fix/` overlays the
  source fix. `variants/<name>/` overlays the agent's tests. `labels.json`
  holds the human label (STRONG / WEAK / HOLLOW), the kind of variant and a
  note.
- `hollow eval` checks every task first (pre-existing tests pass on base and
  on base + fix), then materialises base + fix + variant, audits it, and
  also runs the full suite to compute the naive grader's decision.
- `bench/go.mod` fences the corpus off from the root module so `go test
  ./...` and `go vet ./...` at the root ignore the overlay fragments.
- Variants deliberately include near-misses for the static layer: a
  conditional `testing.Short()` skip in a strong test (must not be flagged),
  an environment-gated skip (only the run reveals it), an assertion-free test
  that still catches a panic bug (labelled WEAK, not HOLLOW), a happy-path
  test combined with a real one (labelled STRONG), and two variants that need
  the fix's new API (one sound, one oracle-mirroring).

## Limitations

- Go only, and only `func TestXxx(t *testing.T)`; examples, fuzz targets and
  benchmarks are ignored.
- The mutation operators are simple. There are no operators for constants,
  string literals, slicing bounds or method-call replacement, so a fix that
  changes a format verb (`%v` to `%w`) has no mutant on the fixed token
  itself. Equivalent mutants are not detected.
- The smell analysis is name-based and untyped: two functions with the same
  name in different packages are conflated, shadowed variables can confuse
  alias resolution, and an oracle routed through a test helper is not
  detected. Metamorphic tests that compare `F(a)` with `F(b)` are reported
  as oracle mirroring.
- `NEEDS_NEW_API` tests are judged on static evidence and mutation kills,
  not on the bug itself.
- Per-test kill counts are lower bounds when a mutant crashes the test
  binary before every test has reported.
- Mutants that delete a `sort` call or make a comparator constant are killed
  only probabilistically when the order they would expose comes from map
  iteration.
- The benchmark is small, synthetic and written by the same author as the
  rules, so its accuracy is an in-sample sanity check, not evidence of how
  Hollow does on real agent output.
