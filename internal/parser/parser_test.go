package parser

import (
	"testing"
)

func TestPytestParser(t *testing.T) {
	raw := `============================= test session starts ==============================
collected 10 items
tests/test_math.py ........FF [100%]
=================================== FAILURES ===================================
__________________________________ test_add ____________________________________
tests/test_math.py:12: in test_add
    assert add(2, 2) == 5
E   AssertionError: assert 4 == 5
__________________________________ test_div ____________________________________
tests/test_math.py:18: in test_div
    assert div(1, 0) == 0
E   ZeroDivisionError: division by zero
=========================== short test summary info ============================
FAILED tests/test_math.py::test_add - AssertionError: assert 4 == 5
FAILED tests/test_math.py::test_div - ZeroDivisionError: division by zero
========================= 2 failed, 8 passed in 0.12s ==========================`

	res := AutoParse("pytest -q", raw, 1)
	if res.ParserName != "pytest" {
		t.Fatalf("expected pytest parser, got %s", res.ParserName)
	}
	if res.PassedCount != 8 || res.FailedCount != 2 || len(res.Items) != 2 {
		t.Fatalf("unexpected counts: passed=%d failed=%d items=%d", res.PassedCount, res.FailedCount, len(res.Items))
	}
	if res.Items[0].File != "tests/test_math.py" || res.Items[0].Line != 12 {
		t.Fatalf("unexpected file/line: %s:%d", res.Items[0].File, res.Items[0].Line)
	}
}

func TestGoTestParser(t *testing.T) {
	raw := `=== RUN   TestPass
--- PASS: TestPass (0.00s)
=== RUN   TestAuth
--- FAIL: TestAuth (0.02s)
    auth_test.go:42: expected 200, got 401
FAIL
FAIL	example.com/app/auth	0.03s`

	res := AutoParse("go test ./...", raw, 1)
	if res.ParserName != "gotest" {
		t.Fatalf("expected gotest, got %s", res.ParserName)
	}
	if res.PassedCount != 1 || res.FailedCount != 1 || len(res.Items) != 1 {
		t.Fatalf("unexpected counts: passed=%d failed=%d items=%d", res.PassedCount, res.FailedCount, len(res.Items))
	}
	if res.Items[0].Key != "gotest::TestAuth" {
		t.Fatalf("unexpected key: %s", res.Items[0].Key)
	}
}

func TestJestVitestParser(t *testing.T) {
	raw := `FAIL src/cart.test.ts
  ● Cart › applies coupon
    expect(received).toBe(expected)
    Expected: 90
    Received: 100
      at Object.<anonymous> (src/cart.test.ts:27:19)

Test Suites: 1 failed, 2 passed, 3 total
Tests:       1 failed, 9 passed, 10 total`

	res := AutoParse("npx jest", raw, 1)
	if res.ParserName != "jest/vitest" {
		t.Fatalf("expected jest/vitest, got %s", res.ParserName)
	}
	if res.FailedCount != 1 || res.PassedCount != 9 || len(res.Items) != 1 {
		t.Fatalf("unexpected counts: %+v", res)
	}
}

func TestCargoParser(t *testing.T) {
	raw := `error[E0308]: mismatched types
 --> src/main.rs:14:21
  |
14 |     let x: i32 = "hello";
  |                  ^^^^^^^ expected i32, found &str

warning: unused variable: y
 --> src/main.rs:9:9
  |
9 |     let y = 10;
  |         ^

error: could not compile foo due to 1 previous error; 1 warning emitted`

	res := AutoParse("cargo check", raw, 101)
	if res.ParserName != "cargo" {
		t.Fatalf("expected cargo, got %s", res.ParserName)
	}
	if res.FailedCount != 1 || res.WarningCount != 1 || len(res.Items) != 2 {
		t.Fatalf("unexpected counts: fail=%d warn=%d items=%d", res.FailedCount, res.WarningCount, len(res.Items))
	}
}

func TestCompilerParser(t *testing.T) {
	raw := `src/api.ts(18,5): error TS2322: Type 'number' is not assignable to type 'string'.
src/api.ts(42,10): error TS2339: Property 'foo' does not exist on type 'User'.`

	res := AutoParse("npx tsc --noEmit", raw, 2)
	if res.ParserName != "compiler/lint" {
		t.Fatalf("expected compiler/lint, got %s", res.ParserName)
	}
	if len(res.Items) != 2 || res.FailedCount != 2 {
		t.Fatalf("expected 2 errors, got %d", len(res.Items))
	}
}

func TestGenericParserLineFolding(t *testing.T) {
	raw := "2026-12-26T10:00:01Z ERROR: connection refused\n2026-12-26T10:00:02Z ERROR: connection refused\n2026-12-26T10:00:03Z ERROR: connection refused\n"
	res := AutoParse("./deploy.sh", raw, 1)
	if res.ParserName != "generic" {
		t.Fatalf("expected generic, got %s", res.ParserName)
	}
	if len(res.Items) != 1 {
		t.Fatalf("expected 3 identical errors folded into 1 item, got %d", len(res.Items))
	}
}
