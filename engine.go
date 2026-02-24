package decidr

import (
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
)

const (
	// OperatorEquals checks whether a context field equals a string value.
	OperatorEquals = "equals"
	// OperatorExists checks whether a context field is present.
	OperatorExists = "exists"
	// OperatorAND evaluates to true when all nested conditions are true.
	OperatorAND = "and"
	// OperatorOR evaluates to true when at least one nested condition is true.
	OperatorOR = "or"
	// OperatorNOT negates a single nested condition.
	OperatorNOT = "not"
	// OperatorAlways always evaluates to true.
	OperatorAlways = "always"
)

const (
	// MaxConditionDepth limits recursion depth for validation, parsing, and compilation.
	MaxConditionDepth = 128
)

// Context is an input document used for condition evaluation.
// Keys are matched case-insensitively.
type Context map[string]string

// RawCondition is a JSON-friendly AST node of a boolean condition.
type RawCondition struct {
	Operator   string         `json:"operator"`
	Field      string         `json:"field,omitempty"`
	Value      string         `json:"value,omitempty"`
	Conditions []RawCondition `json:"conditions,omitempty"`
	Condition  *RawCondition  `json:"condition,omitempty"`
}

// Rule describes one prioritized decision branch.
type Rule struct {
	ID        string            `json:"id,omitempty"`
	Priority  int               `json:"priority"`
	Condition RawCondition      `json:"condition"`
	Payload   map[string]string `json:"payload,omitempty"`
}

// Condition is a compiled evaluable condition tree.
type Condition interface {
	Eval(data Context) bool
	String() string
}

// Match stores the matched rule and its original index in the input slice.
type Match struct {
	Rule  Rule
	Index int
}

// Engine stores compiled rules and evaluates them against a Context.
type Engine struct {
	rules  []compiledRule
	logger *slog.Logger
}

type compiledRule struct {
	rule  Rule
	cond  Condition
	index int
}

// Option configures Engine construction behavior.
type Option func(*engineOptions)

type engineOptions struct {
	logger *slog.Logger
}

// WithLogger injects an external slog logger.
// If not provided, Engine uses a no-op logger.
func WithLogger(logger *slog.Logger) Option {
	return func(opts *engineOptions) {
		if logger != nil {
			opts.logger = logger
		}
	}
}

// NewEngine validates and compiles rules, then sorts them by ascending priority.
func NewEngine(rules []Rule, opts ...Option) (*Engine, error) {
	options := engineOptions{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	compiled := make([]compiledRule, 0, len(rules))
	options.logger.Debug("building engine", "rules_count", len(rules))
	for i, rule := range rules {
		if err := ValidateRule(rule); err != nil {
			options.logger.Debug("rule validation failed", "rule_index", i, "error", err)
			return nil, fmt.Errorf("rule[%d]: %w", i, err)
		}

		cond, err := compileCondition(rule.Condition)
		if err != nil {
			options.logger.Debug("rule compile failed", "rule_index", i, "error", err)
			return nil, fmt.Errorf("rule[%d]: %w", i, err)
		}

		compiled = append(compiled, compiledRule{
			rule: Rule{
				ID:        rule.ID,
				Priority:  rule.Priority,
				Condition: cloneRawCondition(rule.Condition),
				Payload:   cloneStringMap(rule.Payload),
			},
			cond:  cond,
			index: i,
		})
	}

	sort.SliceStable(compiled, func(i, j int) bool {
		return compiled[i].rule.Priority < compiled[j].rule.Priority
	})

	options.logger.Debug("engine built", "rules_count", len(compiled))
	return &Engine{rules: compiled, logger: options.logger}, nil
}

// EvaluateFirst returns the first matched rule by priority order.
func (e *Engine) EvaluateFirst(data Context) (Match, bool) {
	e.logger.Debug("evaluate first started", "rules_count", len(e.rules))
	for _, rule := range e.rules {
		if rule.cond.Eval(data) {
			e.logger.Debug("evaluate first matched", "rule_id", rule.rule.ID, "rule_index", rule.index, "priority", rule.rule.Priority)
			return Match{
				Rule: Rule{
					ID:        rule.rule.ID,
					Priority:  rule.rule.Priority,
					Condition: cloneRawCondition(rule.rule.Condition),
					Payload:   cloneStringMap(rule.rule.Payload),
				},
				Index: rule.index,
			}, true
		}
	}

	e.logger.Debug("evaluate first no match")
	return Match{}, false
}

// EvaluateFirstIndex returns the original index of the first matched rule.
// This method avoids returning rule payload copies and is intended for hot paths.
func (e *Engine) EvaluateFirstIndex(data Context) (int, bool) {
	for _, rule := range e.rules {
		if rule.cond.Eval(data) {
			e.logger.Debug("evaluate first index matched", "rule_id", rule.rule.ID, "rule_index", rule.index, "priority", rule.rule.Priority)
			return rule.index, true
		}
	}

	e.logger.Debug("evaluate first index no match")
	return 0, false
}

// EvaluateAll returns all matched rules in priority order.
func (e *Engine) EvaluateAll(data Context) []Match {
	e.logger.Debug("evaluate all started", "rules_count", len(e.rules))
	out := make([]Match, 0, len(e.rules))
	for _, rule := range e.rules {
		if rule.cond.Eval(data) {
			out = append(out, Match{
				Rule: Rule{
					ID:        rule.rule.ID,
					Priority:  rule.rule.Priority,
					Condition: cloneRawCondition(rule.rule.Condition),
					Payload:   cloneStringMap(rule.rule.Payload),
				},
				Index: rule.index,
			})
		}
	}

	e.logger.Debug("evaluate all finished", "matches_count", len(out))
	return out
}

// EvaluateAllIndexes appends original indexes of matched rules into dst and returns dst[:n].
// This method is allocation-friendly when dst has enough capacity.
func (e *Engine) EvaluateAllIndexes(data Context, dst []int) []int {
	e.logger.Debug("evaluate all indexes started", "rules_count", len(e.rules), "dst_cap", cap(dst))
	out := dst[:0]
	for _, rule := range e.rules {
		if rule.cond.Eval(data) {
			out = append(out, rule.index)
		}
	}

	e.logger.Debug("evaluate all indexes finished", "matches_count", len(out))
	return out
}

// EvaluateCondition validates, compiles, and evaluates a single raw condition.
func EvaluateCondition(condition RawCondition, data Context) (bool, error) {
	compiled, err := CompileCondition(condition)
	if err != nil {
		return false, err
	}

	return compiled.Eval(data), nil
}

// ValidateRule validates rule condition syntax and structure.
func ValidateRule(rule Rule) error {
	return validateConditionAtDepth(rule.Condition, 1)
}

// ValidateCondition validates raw condition syntax and structure.
func ValidateCondition(condition RawCondition) error {
	return validateConditionAtDepth(condition, 1)
}

func validateConditionAtDepth(condition RawCondition, depth int) error {
	if depth > MaxConditionDepth {
		return fmt.Errorf("condition exceeds max depth %d", MaxConditionDepth)
	}

	switch strings.ToLower(condition.Operator) {
	case OperatorEquals:
		if strings.TrimSpace(condition.Field) == "" {
			return fmt.Errorf("%s: field is required", OperatorEquals)
		}
		if condition.Condition != nil {
			return fmt.Errorf("%s: condition must be empty", OperatorEquals)
		}
		if len(condition.Conditions) > 0 {
			return fmt.Errorf("%s: conditions must be empty", OperatorEquals)
		}
		return nil

	case OperatorExists:
		if strings.TrimSpace(condition.Field) == "" {
			return fmt.Errorf("%s: field is required", OperatorExists)
		}
		if condition.Value != "" || condition.Condition != nil || len(condition.Conditions) > 0 {
			return fmt.Errorf("%s: only field is allowed", OperatorExists)
		}
		return nil

	case OperatorAND, OperatorOR:
		if strings.TrimSpace(condition.Field) != "" || condition.Value != "" || condition.Condition != nil {
			return fmt.Errorf("%s: only nested conditions are allowed", condition.Operator)
		}
		if len(condition.Conditions) == 0 {
			return fmt.Errorf("%s: conditions must not be empty", condition.Operator)
		}
		for i, sub := range condition.Conditions {
			if err := validateConditionAtDepth(sub, depth+1); err != nil {
				return fmt.Errorf("%s.conditions[%d]: %w", condition.Operator, i, err)
			}
		}
		return nil

	case OperatorNOT:
		if strings.TrimSpace(condition.Field) != "" || condition.Value != "" || len(condition.Conditions) > 0 {
			return fmt.Errorf("%s: only single nested condition is allowed", OperatorNOT)
		}
		if condition.Condition == nil {
			return fmt.Errorf("%s: missing nested condition", OperatorNOT)
		}
		if err := validateConditionAtDepth(*condition.Condition, depth+1); err != nil {
			return fmt.Errorf("%s.condition: %w", condition.Operator, err)
		}
		return nil

	case OperatorAlways:
		if strings.TrimSpace(condition.Field) != "" || condition.Value != "" || condition.Condition != nil || len(condition.Conditions) > 0 {
			return fmt.Errorf("%s: does not accept operands", OperatorAlways)
		}
		return nil

	default:
		return fmt.Errorf("unknown operator %q", condition.Operator)
	}
}

// CompileCondition validates and compiles a raw condition to executable form.
func CompileCondition(condition RawCondition) (Condition, error) {
	if err := ValidateCondition(condition); err != nil {
		return nil, err
	}

	return compileCondition(condition)
}

func compileCondition(condition RawCondition) (Condition, error) {
	switch strings.ToLower(condition.Operator) {
	case OperatorEquals:
		return fieldEqualsCondition{
			Field:     condition.Field,
			FieldFold: strings.ToLower(condition.Field),
			Value:     condition.Value,
		}, nil

	case OperatorExists:
		return fieldExistsCondition{
			Field:     condition.Field,
			FieldFold: strings.ToLower(condition.Field),
		}, nil

	case OperatorAND:
		parts := make([]Condition, len(condition.Conditions))
		for i, sub := range condition.Conditions {
			compiled, err := compileCondition(sub)
			if err != nil {
				return nil, err
			}
			parts[i] = compiled
		}
		return andCondition{Parts: parts}, nil

	case OperatorOR:
		parts := make([]Condition, len(condition.Conditions))
		for i, sub := range condition.Conditions {
			compiled, err := compileCondition(sub)
			if err != nil {
				return nil, err
			}
			parts[i] = compiled
		}
		return orCondition{Parts: parts}, nil

	case OperatorNOT:
		part, err := compileCondition(*condition.Condition)
		if err != nil {
			return nil, err
		}
		return notCondition{Part: part}, nil

	case OperatorAlways:
		return alwaysCondition{}, nil

	default:
		return nil, fmt.Errorf("unknown operator %q", condition.Operator)
	}
}

type fieldEqualsCondition struct {
	Field     string
	FieldFold string
	Value     string
}

func (f fieldEqualsCondition) Eval(data Context) bool {
	actual, ok := lookupContextField(data, f.Field, f.FieldFold)
	if !ok {
		return false
	}
	if f.Value == "*" {
		return true
	}

	return strings.EqualFold(actual, f.Value)
}

func (f fieldEqualsCondition) String() string {
	return fmt.Sprintf("%s == %q", f.Field, f.Value)
}

type fieldExistsCondition struct {
	Field     string
	FieldFold string
}

func (f fieldExistsCondition) Eval(data Context) bool {
	_, ok := lookupContextField(data, f.Field, f.FieldFold)
	return ok
}

func (f fieldExistsCondition) String() string {
	return fmt.Sprintf("EXISTS(%s)", f.Field)
}

type andCondition struct {
	Parts []Condition
}

func (a andCondition) Eval(data Context) bool {
	for _, c := range a.Parts {
		if !c.Eval(data) {
			return false
		}
	}
	return true
}

func (a andCondition) String() string {
	parts := make([]string, len(a.Parts))
	for i, p := range a.Parts {
		parts[i] = p.String()
	}
	return "(" + strings.Join(parts, " AND ") + ")"
}

type orCondition struct {
	Parts []Condition
}

func (o orCondition) Eval(data Context) bool {
	for _, c := range o.Parts {
		if c.Eval(data) {
			return true
		}
	}
	return false
}

func (o orCondition) String() string {
	parts := make([]string, len(o.Parts))
	for i, p := range o.Parts {
		parts[i] = p.String()
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

type notCondition struct {
	Part Condition
}

func (n notCondition) Eval(data Context) bool {
	return !n.Part.Eval(data)
}

func (n notCondition) String() string {
	return fmt.Sprintf("NOT %s", n.Part.String())
}

type alwaysCondition struct{}

func (alwaysCondition) Eval(_ Context) bool {
	return true
}

func (alwaysCondition) String() string {
	return "ALWAYS"
}

func lookupContextField(data Context, originalField string, foldedField string) (string, bool) {
	if v, ok := data[originalField]; ok {
		return v, true
	}

	if v, ok := data[foldedField]; ok {
		return v, true
	}

	for key, value := range data {
		if strings.EqualFold(key, originalField) {
			return value, true
		}
	}

	return "", false
}

func cloneStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}

	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}

	return out
}

func cloneRawCondition(in RawCondition) RawCondition {
	out := RawCondition{
		Operator: in.Operator,
		Field:    in.Field,
		Value:    in.Value,
	}

	if in.Condition != nil {
		inner := cloneRawCondition(*in.Condition)
		out.Condition = &inner
	}

	if len(in.Conditions) > 0 {
		out.Conditions = make([]RawCondition, len(in.Conditions))
		for i := range in.Conditions {
			out.Conditions[i] = cloneRawCondition(in.Conditions[i])
		}
	}

	return out
}
