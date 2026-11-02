// Package expr evaluates the comparison view's arithmetic expressions.
//
// Every value is a vector. Operators work element-wise, and a length-1 vector
// broadcasts. Supported: + - * / ^ < <= > >= == != ( ), variables (including
// $name), log ceil floor (element-wise), avg max min (aggregate), random().
package expr

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

// Vars maps variable names to their vectors.
type Vars map[string][]float64

// Expr is a parsed expression.
type Expr struct{ root node }

// Eval evaluates the expression.
func (e Expr) Eval(vars Vars) ([]float64, error) { return e.root.eval(vars) }

type node interface {
	eval(Vars) ([]float64, error)
}

type number float64

func (n number) eval(Vars) ([]float64, error) { return []float64{float64(n)}, nil }

type variable string

func (v variable) eval(vars Vars) ([]float64, error) {
	value, ok := vars[string(v)]
	if !ok {
		return nil, fmt.Errorf("未知の変数です: %s", string(v))
	}
	return value, nil
}

type negate struct{ operand node }

func (n negate) eval(vars Vars) ([]float64, error) {
	value, err := n.operand.eval(vars)
	if err != nil {
		return nil, err
	}
	return mapValues(value, func(a float64) (float64, error) { return -a, nil })
}

type binaryOp func(a, b float64) (float64, error)

type binary struct {
	op          binaryOp
	left, right node
}

func (b binary) eval(vars Vars) ([]float64, error) {
	left, err := b.left.eval(vars)
	if err != nil {
		return nil, err
	}
	right, err := b.right.eval(vars)
	if err != nil {
		return nil, err
	}
	switch {
	case len(left) == 1:
		return mapValues(right, func(v float64) (float64, error) { return b.op(left[0], v) })
	case len(right) == 1:
		return mapValues(left, func(v float64) (float64, error) { return b.op(v, right[0]) })
	case len(left) != len(right):
		return nil, fmt.Errorf("配列の長さが一致しません: %d と %d", len(left), len(right))
	}
	result := make([]float64, len(left))
	for i := range left {
		if result[i], err = b.op(left[i], right[i]); err != nil {
			return nil, err
		}
	}
	return result, nil
}

type call struct {
	fn  func([]float64) ([]float64, error)
	arg node
}

func (c call) eval(vars Vars) ([]float64, error) {
	arg, err := c.arg.eval(vars)
	if err != nil {
		return nil, err
	}
	return c.fn(arg)
}

type randomCall struct{}

func (randomCall) eval(Vars) ([]float64, error) { return []float64{rand.Float64()}, nil }

func mapValues(values []float64, op func(float64) (float64, error)) ([]float64, error) {
	result := make([]float64, len(values))
	for i, v := range values {
		var err error
		if result[i], err = op(v); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func boolValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

var binaryOps = map[string]binaryOp{
	"+": func(a, b float64) (float64, error) { return a + b, nil },
	"-": func(a, b float64) (float64, error) { return a - b, nil },
	"*": func(a, b float64) (float64, error) { return float64(a * b), nil },
	"/": func(a, b float64) (float64, error) {
		if b == 0 {
			return 0, errors.New("0 で除算しました")
		}
		return a / b, nil
	},
	"^":  func(a, b float64) (float64, error) { return math.Pow(a, b), nil },
	"<":  func(a, b float64) (float64, error) { return boolValue(a < b), nil },
	"<=": func(a, b float64) (float64, error) { return boolValue(a <= b), nil },
	">":  func(a, b float64) (float64, error) { return boolValue(a > b), nil },
	">=": func(a, b float64) (float64, error) { return boolValue(a >= b), nil },
	"==": func(a, b float64) (float64, error) { return boolValue(a == b), nil },
	"!=": func(a, b float64) (float64, error) { return boolValue(a != b), nil },
}

func elementWise(op func(float64) (float64, error)) func([]float64) ([]float64, error) {
	return func(values []float64) ([]float64, error) { return mapValues(values, op) }
}

func aggregate(name string, op func([]float64) float64) func([]float64) ([]float64, error) {
	return func(values []float64) ([]float64, error) {
		if len(values) == 0 {
			return nil, fmt.Errorf("%s() には空でない配列が必要です", name)
		}
		return []float64{op(values)}, nil
	}
}

var functions = map[string]func([]float64) ([]float64, error){
	"log": elementWise(func(a float64) (float64, error) {
		if a <= 0 {
			return 0, errors.New("log() には正の値が必要です")
		}
		return math.Log(a), nil
	}),
	"ceil":  elementWise(func(a float64) (float64, error) { return math.Ceil(a), nil }),
	"floor": elementWise(func(a float64) (float64, error) { return math.Floor(a), nil }),
	"avg": aggregate("avg", func(values []float64) float64 {
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		return sum / float64(len(values))
	}),
	"max": aggregate("max", func(values []float64) float64 { return slices.Max(values) }),
	"min": aggregate("min", func(values []float64) float64 { return slices.Min(values) }),
}

// Parse parses an expression. Unknown functions are syntax errors; unknown
// variables are only found at evaluation, since they depend on the data.
func Parse(source string) (Expr, error) {
	tokens, err := tokenize(source)
	if err != nil {
		return Expr{}, err
	}
	p := parser{tokens: tokens}
	root, err := p.comparison()
	if err != nil {
		return Expr{}, err
	}
	if p.peek().kind != tokenEOF {
		return Expr{}, fmt.Errorf("予期しないトークンです: %s", p.peek().text)
	}
	return Expr{root: root}, nil
}

// IsValid reports whether the expression parses. A blank expression is valid.
func IsValid(source string) bool {
	if strings.TrimSpace(source) == "" {
		return true
	}
	_, err := Parse(source)
	return err == nil
}

type tokenKind int

const (
	tokenEOF tokenKind = iota
	tokenNumber
	tokenIdent
	tokenOperator
	tokenLParen
	tokenRParen
)

type token struct {
	kind tokenKind
	text string
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isIdentStart(c byte) bool { return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

func tokenize(source string) ([]token, error) {
	tokens := []token{}
	for i := 0; i < len(source); {
		c := source[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case isDigit(c):
			start := i
			for i < len(source) && (isDigit(source[i]) || source[i] == '.') {
				i++
			}
			tokens = append(tokens, token{tokenNumber, source[start:i]})
		case c == '$' || isIdentStart(c):
			start := i
			i++
			if c == '$' && (i == len(source) || !isIdentStart(source[i])) {
				return nil, errors.New("$ の後には変数名が必要です")
			}
			for i < len(source) && (isIdentStart(source[i]) || isDigit(source[i])) {
				i++
			}
			tokens = append(tokens, token{tokenIdent, source[start:i]})
		case c == '<' || c == '>' || c == '=' || c == '!':
			start := i
			i++
			if i < len(source) && source[i] == '=' {
				i++
			}
			text := source[start:i]
			if text == "=" || text == "!" {
				return nil, fmt.Errorf("不正な演算子です: %s", text)
			}
			tokens = append(tokens, token{tokenOperator, text})
		case strings.IndexByte("+-*/^", c) >= 0:
			tokens = append(tokens, token{tokenOperator, string(c)})
			i++
		case c == '(':
			tokens = append(tokens, token{tokenLParen, "("})
			i++
		case c == ')':
			tokens = append(tokens, token{tokenRParen, ")"})
			i++
		default:
			return nil, fmt.Errorf("予期しない文字です: %c", c)
		}
	}
	return append(tokens, token{kind: tokenEOF}), nil
}

type parser struct {
	tokens []token
	pos    int
}

func (p *parser) peek() token { return p.tokens[p.pos] }

func (p *parser) acceptOperator(operators ...string) (string, bool) {
	t := p.peek()
	if t.kind == tokenOperator && slices.Contains(operators, t.text) {
		p.pos++
		return t.text, true
	}
	return "", false
}

func (p *parser) leftAssociative(next func() (node, error), operators ...string) (node, error) {
	left, err := next()
	if err != nil {
		return nil, err
	}
	for {
		op, ok := p.acceptOperator(operators...)
		if !ok {
			return left, nil
		}
		right, err := next()
		if err != nil {
			return nil, err
		}
		left = binary{op: binaryOps[op], left: left, right: right}
	}
}

func (p *parser) comparison() (node, error) {
	return p.leftAssociative(p.addSub, "<", "<=", ">", ">=", "==", "!=")
}

func (p *parser) addSub() (node, error) { return p.leftAssociative(p.mulDiv, "+", "-") }

func (p *parser) mulDiv() (node, error) { return p.leftAssociative(p.power, "*", "/") }

// power is right associative and binds looser than unary: -2^2 is (-2)^2.
func (p *parser) power() (node, error) {
	left, err := p.unary()
	if err != nil {
		return nil, err
	}
	if _, ok := p.acceptOperator("^"); !ok {
		return left, nil
	}
	right, err := p.power()
	if err != nil {
		return nil, err
	}
	return binary{op: binaryOps["^"], left: left, right: right}, nil
}

func (p *parser) unary() (node, error) {
	op, ok := p.acceptOperator("+", "-")
	if !ok {
		return p.primary()
	}
	operand, err := p.unary()
	if err != nil {
		return nil, err
	}
	if op == "-" {
		return negate{operand}, nil
	}
	return operand, nil
}

func (p *parser) primary() (node, error) {
	t := p.peek()
	switch t.kind {
	case tokenNumber:
		p.pos++
		value, err := strconv.ParseFloat(t.text, 64)
		if err != nil {
			return nil, fmt.Errorf("不正な数値です: %s", t.text)
		}
		return number(value), nil
	case tokenIdent:
		p.pos++
		if p.peek().kind == tokenLParen {
			p.pos++
			return p.functionCall(t.text)
		}
		return variable(t.text), nil
	case tokenLParen:
		p.pos++
		inner, err := p.comparison()
		if err != nil {
			return nil, err
		}
		return inner, p.closeParen()
	case tokenEOF:
		return nil, errors.New("式が途中で終わっています")
	}
	return nil, fmt.Errorf("予期しないトークンです: %s", t.text)
}

func (p *parser) functionCall(name string) (node, error) {
	if name == "random" {
		return randomCall{}, p.closeParen()
	}
	fn, ok := functions[name]
	if !ok {
		return nil, fmt.Errorf("未知の関数です: %s", name)
	}
	arg, err := p.comparison()
	if err != nil {
		return nil, err
	}
	return call{fn: fn, arg: arg}, p.closeParen()
}

func (p *parser) closeParen() error {
	if p.peek().kind != tokenRParen {
		return errors.New("閉じ括弧がありません")
	}
	p.pos++
	return nil
}
