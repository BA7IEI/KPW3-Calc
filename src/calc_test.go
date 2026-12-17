package main

import (
	"math"
	"testing"
)

// typeDigits feeds a key sequence into a calculator. 'C' clears, '<' backs
// up one key, '.' is the decimal point and '=' completes an expression.
func typeDigits(c *Calculator, s string) {
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch >= '0' && ch <= '9':
			c.Digit(ch)
		case ch == '.':
			c.Decimal()
		case ch == '+':
			c.Operator(opAdd)
		case ch == '-':
			c.Operator(opSub)
		case ch == '*':
			c.Operator(opMul)
		case ch == '/':
			c.Operator(opDiv)
		case ch == '=':
			c.Equals()
		case ch == 'C':
			c.Clear()
		case ch == '<':
			c.Backspace()
		}
	}
}

func TestFourFunctions(t *testing.T) {
	cases := []struct {
		seq  string
		want string
	}{
		{"12+7=", "19"},
		{"12-7=", "5"},
		{"12*7=", "84"},
		{"12/4=", "3"},
		{"1.5+2.25=", "3.75"},
		{"9/2=", "4.5"},
		{"0*5=", "0"},
	}
	for _, tc := range cases {
		c := NewCalculator()
		typeDigits(c, tc.seq)
		if c.Display != tc.want {
			t.Errorf("%s: result got %q, want %q", tc.seq, c.Display, tc.want)
		}
		if c.Expr != tc.seq {
			t.Errorf("%s: expression got %q, want %q", tc.seq, c.Expr, tc.seq)
		}
		if !c.ShowResult {
			t.Errorf("%s: ShowResult should be true after '='", tc.seq)
		}
	}
}

func TestChainedOperations(t *testing.T) {
	c := NewCalculator()
	typeDigits(c, "2+3*4=")
	if c.Display != "20" {
		t.Errorf("2+3*4= => %q, want 20 (left-to-right)", c.Display)
	}
	if c.Expr != "2+3*4=" {
		t.Errorf("2+3*4= expression => %q", c.Expr)
	}

	c.Clear()
	typeDigits(c, "10-2+3=")
	if c.Display != "11" {
		t.Errorf("10-2+3= => %q, want 11", c.Display)
	}
	if c.Expr != "10-2+3=" {
		t.Errorf("10-2+3= expression => %q", c.Expr)
	}
}

func TestRepeatedEquals(t *testing.T) {
	c := NewCalculator()
	typeDigits(c, "5+2==") // second '=' is ignored while locked
	if c.Display != "7" {
		t.Errorf("5+2==: got %q, want 7 (result locked)", c.Display)
	}
	if c.Expr != "5+2=" {
		t.Errorf("5+2== expression => %q, want 5+2=", c.Expr)
	}
	c.Clear()
	typeDigits(c, "8/2===") // 4, extra '=' ignored
	if c.Display != "4" {
		t.Errorf("8/2===: got %q, want 4 (result locked)", c.Display)
	}
	if c.Expr != "8/2=" {
		t.Errorf("8/2=== expression => %q, want 8/2=", c.Expr)
	}
}

func TestClearAndBackspace(t *testing.T) {
	c := NewCalculator()
	typeDigits(c, "123<")
	if c.Display != "12" || c.Expr != "12" {
		t.Errorf("123<: display=%q expr=%q, want 12/12", c.Display, c.Expr)
	}
	typeDigits(c, "<<<")
	if c.Display != "0" || c.Expr != "" || !c.NewEntry {
		t.Errorf("backspace to empty: display=%q expr=%q newEntry=%v", c.Display, c.Expr, c.NewEntry)
	}

	// Backspace must not eat a pending operator's left operand.
	c.Clear()
	typeDigits(c, "12+34<=")
	if c.Display != "15" || c.Expr != "12+3=" {
		t.Errorf("12+34<=: display=%q expr=%q, want 15 / 12+3=", c.Display, c.Expr)
	}

	// Backspacing an operator drops the pending op but keeps the number.
	c.Clear()
	typeDigits(c, "12+<")
	if c.Expr != "12" || c.Pending != opNone || c.Display != "12" {
		t.Errorf("12+<: expr=%q pending=%c display=%q", c.Expr, c.Pending, c.Display)
	}

	// Clear wipes everything, including the expression and pending operator.
	c.Clear()
	typeDigits(c, "7*9C")
	if c.Display != "0" || c.Expr != "" || c.Pending != opNone || c.LastOp != opNone || c.Error || c.ShowResult {
		t.Errorf("clear from mid-expression left stale state: %+v", c)
	}
	typeDigits(c, "3+4=")
	if c.Display != "7" || c.Expr != "3+4=" {
		t.Errorf("calc after clear: display=%q expr=%q", c.Display, c.Expr)
	}
}

func TestResultLockAndUnlock(t *testing.T) {
	c := NewCalculator()
	typeDigits(c, "12+7=")
	if c.Display != "19" || c.Expr != "12+7=" || !c.ShowResult {
		t.Fatalf("before backspace: %+v", c)
	}
	// Digits, decimal point, operators, '=' and backspace must all be no-ops.
	typeDigits(c, "8.9+=/<")
	if c.Expr != "12+7=" || c.Display != "19" || !c.Locked() {
		t.Errorf("input after '=' changed the locked result: expr=%q display=%q locked=%v",
			c.Expr, c.Display, c.Locked())
	}
	// Clear is the only unlock: it wipes both the expression and the result.
	typeDigits(c, "C")
	if c.Expr != "" || c.Display != "0" || c.Locked() || c.Error {
		t.Errorf("C should unlock: %+v", c)
	}
	typeDigits(c, "3+4=")
	if c.Display != "7" || c.Expr != "3+4=" || !c.Locked() {
		t.Errorf("fresh calculation after unlock: display=%q expr=%q", c.Display, c.Expr)
	}
}

func TestDivideByZero(t *testing.T) {
	c := NewCalculator()
	typeDigits(c, "5/0=")
	if !c.Error || c.Display != "Error" || c.Expr != "5/0=" || !c.ShowResult {
		t.Errorf("5/0=: expr=%q display=%q error=%v showResult=%v",
			c.Expr, c.Display, c.Error, c.ShowResult)
	}
	// Error is a locked result too: no key except C changes it.
	typeDigits(c, "9.<+<")
	if c.Expr != "5/0=" || c.Display != "Error" || !c.Error || !c.Locked() {
		t.Errorf("error state should be locked: expr=%q display=%q error=%v", c.Expr, c.Display, c.Error)
	}
	typeDigits(c, "C9")
	if c.Display != "9" || c.Expr != "9" || c.Error || c.Locked() {
		t.Errorf("C should unlock an error: expr=%q display=%q error=%v", c.Expr, c.Display, c.Error)
	}
}

func TestDecimalEdgeCases(t *testing.T) {
	c := NewCalculator()
	typeDigits(c, ".5+.5=")
	if c.Display != "1" {
		t.Errorf(".5+.5=: got %q, want 1", c.Display)
	}
	if c.Expr != "0.5+0.5=" {
		t.Errorf(".5+.5= expression: got %q, want 0.5+0.5=", c.Expr)
	}
	c.Clear()
	typeDigits(c, "5..")
	if c.Display != "5." || c.Expr != "5." {
		t.Errorf("duplicate decimal point: display=%q expr=%q", c.Display, c.Expr)
	}
}

func TestFullExpression(t *testing.T) {
	c := NewCalculator()
	typeDigits(c, "12+7")
	if got := c.Expression(); got != "12+7" || c.ShowResult {
		t.Errorf("expression hint: got %q showResult=%v, want '12+7' + false", got, c.ShowResult)
	}
	typeDigits(c, "=")
	if got := c.Expression(); got != "12+7=" || !c.ShowResult {
		t.Errorf("after '=': expr=%q showResult=%v", got, c.ShowResult)
	}
}

func TestBareEqualsAlsoLocks(t *testing.T) {
	c := NewCalculator()
	typeDigits(c, "5=")
	if c.Expr != "5=" || c.Display != "5" || !c.Locked() {
		t.Fatalf("bare '=' should show and lock: expr=%q display=%q locked=%v",
			c.Expr, c.Display, c.Locked())
	}
	typeDigits(c, "2")
	if c.Expr != "5=" || c.Display != "5" {
		t.Errorf("digit after bare '=' changed result: expr=%q display=%q", c.Expr, c.Display)
	}
}

func TestFormatNumber(t *testing.T) {
	cases := []struct {
		v    float64
		want string
	}{
		{0, "0"},
		{19, "19"},
		{4.5, "4.5"},
		{-3, "-3"},
		{1e12, "1e+12"},
		{math.Round(1.0 / 3.0 * 1e9) / 1e9, "0.333333333"},
	}
	for _, tc := range cases {
		if got := formatNumber(tc.v); got != tc.want {
			t.Errorf("formatNumber(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}
}
