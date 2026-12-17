package main

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// CalcOp is a pending binary operator. The byte value is its ASCII glyph so it
// can be drawn directly with the ASCII font (no CJK glyph needed).
type CalcOp byte

const (
	opNone CalcOp = 0
	opAdd  CalcOp = '+'
	opSub  CalcOp = '-'
	opMul  CalcOp = '*'
	opDiv  CalcOp = '/'
)

func (o CalcOp) String() string {
	switch o {
	case opAdd, opSub, opMul, opDiv:
		return string(byte(o))
	}
	return ""
}

func isOpByte(b byte) bool {
	return b == '+' || b == '-' || b == '*' || b == '/'
}

var errBadValue = errors.New("invalid number")

// Calculator is a conventional four-function state machine. In addition to
// the numeric state it keeps Expr: the literal sequence of keys the user has
// pressed. The UI shows that expression in full, so nothing is hidden or
// truncated as the calculation grows.
type Calculator struct {
	Expr     string  // literal input, e.g. "12+3.5*2="
	ShowResult bool  // '=' (or an error) has been pressed: show result line

	Display  string  // current entry / last result (engine + result line)
	Accum    float64 // left operand / last result
	Pending  CalcOp  // operator waiting for the right operand
	NewEntry bool    // the next digit starts a fresh number
	LastOp   CalcOp  // operator from the last '=' (for repeated '=')
	LastArg  float64 // right operand from the last '='
	Error    bool    // an error state is showing; only Clear leaves it
}

func NewCalculator() *Calculator {
	return &Calculator{Display: "0", NewEntry: true}
}

// Locked reports whether the result is currently locked. After '=' (or an
// error) every input key is ignored until Clear is pressed, so the displayed
// complete expression and its result cannot be altered by further taps.
func (c *Calculator) Locked() bool {
	return c.ShowResult
}

// appendExpr records a key in the literal expression. A hard cap keeps a
// runaway input from growing without bound; it is far beyond a screenful.
func (c *Calculator) appendExpr(s string) {
	c.Expr += s
	if len(c.Expr) > 200 {
		c.Expr = c.Expr[len(c.Expr)-200:]
	}
	// Any new input retires the previous result line (except Clear/Backspace,
	// which manage the flag themselves).
	c.ShowResult = false
}

// Digit appends a decimal digit to the current entry and to the expression.
func (c *Calculator) Digit(d byte) {
	if c.Locked() || d < '0' || d > '9' {
		return
	}
	if c.NewEntry {
		c.Display = string(d)
		c.appendExpr(string(d))
		c.NewEntry = false
		return
	}
	if c.Display == "0" {
		// A leading zero is replaced, not kept ("0" then "5" is "5").
		c.Display = string(d)
		if strings.HasSuffix(c.Expr, "0") {
			c.Expr = c.Expr[:len(c.Expr)-1] + string(d)
			c.ShowResult = false
		} else {
			c.appendExpr(string(d))
		}
		return
	}
	if len(c.Display) >= 14 {
		return
	}
	c.Display += string(d)
	c.appendExpr(string(d))
}

// Decimal inserts a decimal point, creating "0." on a fresh entry.
func (c *Calculator) Decimal() {
	if c.Locked() {
		return
	}
	if c.NewEntry {
		c.Display = "0."
		c.appendExpr("0.")
		c.NewEntry = false
		return
	}
	if !strings.Contains(c.Display, ".") && len(c.Display) < 14 {
		c.Display += "."
		c.appendExpr(".")
	}
}

// Operator handles +, -, * and /. Pressing an operator after a number either
// stores the left operand or completes a pending chain (5 + 3 * becomes 8 *).
func (c *Calculator) Operator(op CalcOp) {
	if c.Locked() || op == opNone {
		return
	}
	if c.Pending != opNone && !c.NewEntry {
		v, err := c.value()
		if err != nil {
			c.setError()
			return
		}
		r, ok := apply(c.Accum, v, c.Pending)
		if !ok {
			c.setError()
			return
		}
		c.Accum = r
		c.Display = formatNumber(r)
	} else if !c.NewEntry {
		v, err := c.value()
		if err != nil {
			c.setError()
			return
		}
		c.Accum = v
	}
	c.Pending = op
	c.NewEntry = true
	c.appendExpr(op.String())
}

// Equals completes a pending operation. With no pending operator it repeats
// the last operation (standard calculator behaviour). The literal '=' is
// appended to the expression and the result is shown beneath it.
func (c *Calculator) Equals() {
	if c.Locked() {
		return
	}
	c.appendExpr("=")
	// Lock immediately: a bare number, a completed operation and an error
	// must all end up in the same locked result state.
	c.ShowResult = true
	if c.Pending != opNone {
		arg := c.Accum
		if !c.NewEntry {
			v, err := c.value()
			if err != nil {
				c.setError()
				return
			}
			arg = v
		}
		r, ok := apply(c.Accum, arg, c.Pending)
		if !ok {
			c.setError()
			return
		}
		c.LastOp, c.LastArg = c.Pending, arg
		c.Pending = opNone
		c.Accum = r
		c.Display = formatNumber(r)
		c.NewEntry = true
		return
	}
	if c.LastOp != opNone {
		r, ok := apply(c.Accum, c.LastArg, c.LastOp)
		if !ok {
			c.setError()
			return
		}
		c.Accum = r
		c.Display = formatNumber(r)
		c.NewEntry = true
	}
}

// Clear resets the whole calculation, including the expression.
func (c *Calculator) Clear() {
	c.Expr = ""
	c.ShowResult = false
	c.Display = "0"
	c.Accum = 0
	c.Pending = opNone
	c.NewEntry = true
	c.LastOp = opNone
	c.LastArg = 0
	c.Error = false
}

// Backspace removes the last key from the expression and keeps the numeric
// state consistent. Removing '=' steps back to the pre-result state; removing
// an operator drops the pending operation.
func (c *Calculator) Backspace() {
	if c.Locked() {
		return
	}
	if len(c.Expr) == 0 {
		return
	}
	last := c.Expr[len(c.Expr)-1]
	c.Expr = c.Expr[:len(c.Expr)-1]
	c.ShowResult = false

	switch {
	case last == '=':
		// While locked this is unreachable; keep the state sane if reached.
		c.Display = "0"
		c.NewEntry = true
	case isOpByte(last):
		c.Pending = opNone
		c.NewEntry = false
	default: // digit or '.'
		s := c.Display
		if len(s) > 0 {
			s = s[:len(s)-1]
		}
		if s == "" || s == "-" || s == "+" || s == "0" {
			s = "0"
			c.NewEntry = true
		} else {
			c.NewEntry = false
		}
		c.Display = s
	}
	if len(c.Expr) == 0 {
		c.Display = "0"
		c.NewEntry = true
		c.ShowResult = false
	}
}

// Expression returns the complete literal input for the UI and logs.
func (c *Calculator) Expression() string {
	return c.Expr
}

func (c *Calculator) value() (float64, error) {
	v, err := strconv.ParseFloat(c.Display, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errBadValue
	}
	return v, nil
}

func (c *Calculator) setError() {
	c.Display = "Error"
	c.Error = true
	c.NewEntry = true
	c.Pending = opNone
	c.LastOp = opNone
	c.ShowResult = true
}

func apply(a, b float64, op CalcOp) (float64, bool) {
	switch op {
	case opAdd:
		return a + b, true
	case opSub:
		return a - b, true
	case opMul:
		return a * b, true
	case opDiv:
		if b == 0 || math.IsNaN(b) {
			return 0, false
		}
		return a / b, true
	}
	return 0, false
}

// formatNumber produces a short, display-friendly decimal string. Exponents
// are used only for very large or very small magnitudes, and are ASCII so the
// ASCII font can render them.
func formatNumber(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "Error"
	}
	av := math.Abs(v)
	var s string
	if av != 0 && (av >= 1e11 || av < 1e-6) {
		s = strconv.FormatFloat(v, 'e', 5, 64)
		if i := strings.IndexByte(s, 'e'); i > 0 {
			mant := strings.TrimRight(strings.TrimRight(s[:i], "0"), ".")
			s = mant + s[i:]
		}
	} else {
		s = strconv.FormatFloat(v, 'f', 9, 64)
		if strings.Contains(s, ".") {
			s = strings.TrimRight(s, "0")
			s = strings.TrimRight(s, ".")
		}
	}
	if s == "" || s == "-0" {
		s = "0"
	}
	if len(s) > 13 {
		s = strconv.FormatFloat(v, 'g', 8, 64)
	}
	return s
}
