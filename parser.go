package decidr

import (
	"fmt"
	"strconv"
	"strings"
)

type token struct {
	typ string
	val string
}

type parser struct {
	tokens []token
	pos    int
}

const (
	tokenEOF    = "EOF"
	tokenIdent  = "IDENT"
	tokenString = "STRING"
	tokenEq     = "EQ"
	tokenLParen = "LPAREN"
	tokenRParen = "RPAREN"
	tokenAND    = "AND"
	tokenOR     = "OR"
	tokenNOT    = "NOT"
	tokenALWAYS = "ALWAYS"
)

// ParseConditionString parses a textual boolean expression into RawCondition.
// Supported syntax includes AND/OR/NOT, ALWAYS, EXISTS(field), parentheses, and ==.
func ParseConditionString(input string) (RawCondition, error) {
	toks, err := tokenize(input)
	if err != nil {
		return RawCondition{}, err
	}

	p := &parser{tokens: toks}
	cond, err := p.parseOr(1)
	if err != nil {
		return RawCondition{}, err
	}

	if p.pos < len(p.tokens) {
		return RawCondition{}, fmt.Errorf("unexpected token %q at pos %d", p.tokens[p.pos].val, p.pos)
	}

	return cond, nil
}

func parseRawConditionString(input string) (RawCondition, error) {
	return ParseConditionString(input)
}

func tokenize(input string) ([]token, error) {
	tokens := make([]token, 0, len(input))
	for i := 0; i < len(input); {
		switch ch := input[i]; {
		case isSpace(ch):
			i++

		case ch == '(':
			tokens = append(tokens, token{typ: tokenLParen, val: "("})
			i++

		case ch == ')':
			tokens = append(tokens, token{typ: tokenRParen, val: ")"})
			i++

		case ch == '=':
			if i+1 >= len(input) || input[i+1] != '=' {
				return nil, fmt.Errorf("expected '==' at pos %d", i)
			}
			tokens = append(tokens, token{typ: tokenEq, val: "=="})
			i += 2

		case ch == '"':
			start := i
			i++
			escaped := false
			for i < len(input) {
				if input[i] == '\\' && !escaped {
					escaped = true
					i++
					continue
				}
				if input[i] == '"' && !escaped {
					break
				}
				escaped = false
				i++
			}
			if i >= len(input) || input[i] != '"' {
				return nil, fmt.Errorf("unterminated string literal at pos %d", start)
			}
			raw := input[start : i+1]
			value, err := strconv.Unquote(raw)
			if err != nil {
				return nil, fmt.Errorf("invalid string literal at pos %d: %w", start, err)
			}
			tokens = append(tokens, token{typ: tokenString, val: value})
			i++

		default:
			start := i
			for i < len(input) {
				if isSpace(input[i]) || input[i] == '(' || input[i] == ')' {
					break
				}
				if input[i] == '=' {
					break
				}
				i++
			}
			if start == i {
				return nil, fmt.Errorf("unexpected character %q at pos %d", input[i], i)
			}

			word := input[start:i]
			upper := strings.ToUpper(word)
			switch upper {
			case tokenAND, tokenOR, tokenNOT:
				tokens = append(tokens, token{typ: upper, val: word})
			case tokenALWAYS:
				tokens = append(tokens, token{typ: tokenALWAYS, val: word})
			default:
				tokens = append(tokens, token{typ: tokenIdent, val: word})
			}
		}
	}

	return tokens, nil
}

func (p *parser) peek() token {
	if p.pos >= len(p.tokens) {
		return token{typ: tokenEOF}
	}

	return p.tokens[p.pos]
}

func (p *parser) next() token {
	t := p.peek()
	p.pos++

	return t
}

// OR: expr := andExpr { OR andExpr }
func (p *parser) parseOr(depth int) (RawCondition, error) {
	if depth > MaxConditionDepth {
		return RawCondition{}, fmt.Errorf("condition exceeds max depth %d", MaxConditionDepth)
	}

	left, err := p.parseAnd(depth)
	if err != nil {
		return RawCondition{}, err
	}

	var parts []RawCondition
	parts = append(parts, left)

	for p.peek().typ == tokenOR {
		p.next()
		right, err := p.parseAnd(depth)
		if err != nil {
			return RawCondition{}, err
		}
		parts = append(parts, right)
	}

	if len(parts) == 1 {
		return left, nil
	}

	return RawCondition{Operator: OperatorOR, Conditions: parts}, nil
}

// AND: andExpr := factor { AND factor }
func (p *parser) parseAnd(depth int) (RawCondition, error) {
	if depth > MaxConditionDepth {
		return RawCondition{}, fmt.Errorf("condition exceeds max depth %d", MaxConditionDepth)
	}

	left, err := p.parseFactor(depth)
	if err != nil {
		return RawCondition{}, err
	}

	var parts []RawCondition
	parts = append(parts, left)

	for p.peek().typ == tokenAND {
		p.next()
		right, err := p.parseFactor(depth)
		if err != nil {
			return RawCondition{}, err
		}
		parts = append(parts, right)
	}

	if len(parts) == 1 {
		return left, nil
	}

	return RawCondition{Operator: OperatorAND, Conditions: parts}, nil
}

// Factor: NOT factor | "(" expr ")" | atom
func (p *parser) parseFactor(depth int) (RawCondition, error) {
	if depth > MaxConditionDepth {
		return RawCondition{}, fmt.Errorf("condition exceeds max depth %d", MaxConditionDepth)
	}

	if p.peek().typ == tokenNOT {
		p.next()
		inner, err := p.parseFactor(depth + 1)
		if err != nil {
			return RawCondition{}, err
		}

		return RawCondition{Operator: OperatorNOT, Condition: &inner}, nil
	}

	if p.peek().typ == tokenLParen {
		p.next()
		inside, err := p.parseOr(depth + 1)
		if err != nil {
			return RawCondition{}, err
		}
		if p.peek().typ != tokenRParen {
			return RawCondition{}, fmt.Errorf("expected ')'")
		}

		p.next()
		return inside, nil
	}

	if p.peek().typ == tokenALWAYS {
		p.next()
		return RawCondition{Operator: OperatorAlways}, nil
	}

	if p.peek().typ == tokenIdent && strings.EqualFold(p.peek().val, "EXISTS") {
		return p.parseExists()
	}

	return p.parseAtom()
}

func (p *parser) parseExists() (RawCondition, error) {
	p.next()

	if p.peek().typ != tokenLParen {
		return RawCondition{}, fmt.Errorf("expected '(' after EXISTS")
	}
	p.next()

	field := p.next()
	if field.typ != tokenIdent {
		return RawCondition{}, fmt.Errorf("expected field in EXISTS(...)")
	}

	if p.peek().typ != tokenRParen {
		return RawCondition{}, fmt.Errorf("expected ')' after EXISTS field")
	}
	p.next()

	return RawCondition{
		Operator: OperatorExists,
		Field:    field.val,
	}, nil
}

// Atom: IDENT "==" (IDENT | STRING)
func (p *parser) parseAtom() (RawCondition, error) {
	fld := p.next()
	if fld.typ != tokenIdent {
		return RawCondition{}, fmt.Errorf("expected field, got %q", fld.val)
	}

	eq := p.next()
	if eq.typ != tokenEq {
		return RawCondition{}, fmt.Errorf("expected '==', got %q", eq.val)
	}

	val := p.next()
	if val.typ != tokenIdent && val.typ != tokenString {
		return RawCondition{}, fmt.Errorf("expected value, got %q", val.val)
	}

	return RawCondition{
		Operator: OperatorEquals,
		Field:    fld.val,
		Value:    val.val,
	}, nil
}

func isSpace(ch byte) bool {
	switch ch {
	case ' ', '\t', '\n', '\r':
		return true
	default:
		return false
	}
}
