package decidr

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestNewEngine_UnknownOperator(t *testing.T) {
	rules := []Rule{
		{
			Condition: RawCondition{Operator: "foobar"},
		},
	}
	_, err := NewEngine(rules)
	if err == nil || !strings.Contains(err.Error(), "unknown operator") {
		t.Fatalf("expected unknown operator error, got %v", err)
	}
}

func TestValidateCondition_NotRequiresNestedCondition(t *testing.T) {
	err := ValidateCondition(RawCondition{
		Operator: OperatorNOT,
	})
	if err == nil || !strings.Contains(err.Error(), "missing nested condition") {
		t.Fatalf("expected missing nested condition error, got %v", err)
	}
}

func TestValidateCondition_OperatorConstraints(t *testing.T) {
	tests := []RawCondition{
		{Operator: OperatorEquals, Value: "x"},
		{Operator: OperatorExists},
		{Operator: OperatorAND},
		{Operator: OperatorOR},
		{Operator: OperatorAlways, Field: "x"},
	}

	for _, tc := range tests {
		if err := ValidateCondition(tc); err == nil {
			t.Fatalf("expected validation error for %#v", tc)
		}
	}
}

func TestEngine_EvaluateFirst_Priority(t *testing.T) {
	rules := []Rule{
		{
			ID:       "fallback",
			Priority: 100,
			Condition: RawCondition{
				Operator: OperatorAlways,
			},
		},
		{
			ID:       "strict",
			Priority: 10,
			Condition: RawCondition{
				Operator: OperatorAND,
				Conditions: []RawCondition{
					{Operator: OperatorEquals, Field: "source", Value: "intune"},
					{Operator: OperatorEquals, Field: "platform", Value: "ios"},
				},
			},
		},
	}

	engine, err := NewEngine(rules)
	if err != nil {
		t.Fatalf("unexpected NewEngine error: %v", err)
	}

	match, ok := engine.EvaluateFirst(Context{
		"source":   "INTUNE",
		"platform": "iOS",
	})
	if !ok {
		t.Fatal("expected a match")
	}
	if match.Rule.ID != "strict" {
		t.Fatalf("expected strict rule, got %q", match.Rule.ID)
	}
}

func TestEngine_EvaluateAll(t *testing.T) {
	rules := []Rule{
		{
			ID:       "rule-1",
			Priority: 1,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "A",
				Value:    "x",
			},
		},
		{
			ID:       "rule-2",
			Priority: 2,
			Condition: RawCondition{
				Operator: OperatorOR,
				Conditions: []RawCondition{
					{Operator: OperatorEquals, Field: "B", Value: "y"},
					{Operator: OperatorEquals, Field: "C", Value: "z"},
				},
			},
		},
		{
			ID:       "rule-3",
			Priority: 3,
			Condition: RawCondition{
				Operator: OperatorNOT,
				Condition: &RawCondition{
					Operator: OperatorEquals,
					Field:    "D",
					Value:    "blocked",
				},
			},
		},
	}

	engine, err := NewEngine(rules)
	if err != nil {
		t.Fatalf("unexpected NewEngine error: %v", err)
	}

	matches := engine.EvaluateAll(Context{
		"A": "x",
		"B": "n",
		"C": "z",
		"D": "ok",
	})
	if len(matches) != 3 {
		t.Fatalf("expected 3 matches, got %d", len(matches))
	}
	if matches[0].Rule.ID != "rule-1" || matches[1].Rule.ID != "rule-2" || matches[2].Rule.ID != "rule-3" {
		t.Fatalf("unexpected matched order: %q, %q, %q", matches[0].Rule.ID, matches[1].Rule.ID, matches[2].Rule.ID)
	}
}

func TestEvaluateCondition_WildcardValue(t *testing.T) {
	condition := RawCondition{
		Operator: OperatorEquals,
		Field:    "tenant",
		Value:    "*",
	}
	ok, err := EvaluateCondition(condition, Context{"tenant": "acme"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("expected condition to be true")
	}
}

func TestEvaluateCondition_InvalidCondition(t *testing.T) {
	condition := RawCondition{
		Operator: OperatorNOT,
	}
	_, err := EvaluateCondition(condition, Context{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestEvaluateCondition_Exists(t *testing.T) {
	condition := RawCondition{
		Operator: OperatorExists,
		Field:    "tenant",
	}
	ok, err := EvaluateCondition(condition, Context{"Tenant": "acme"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("expected exists condition to be true")
	}
}

func TestEvaluateCondition_FieldLookupCaseInsensitive(t *testing.T) {
	condition := RawCondition{
		Operator: OperatorEquals,
		Field:    "tenantid",
		Value:    "acme",
	}
	ok, err := EvaluateCondition(condition, Context{"TenantID": "ACME"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("expected case-insensitive field/value match")
	}
}

func TestEvaluateCondition_NoMatchAndNoCaseInsensitiveKey(t *testing.T) {
	condition := RawCondition{
		Operator: OperatorEquals,
		Field:    "tenant",
		Value:    "acme",
	}
	ok, err := EvaluateCondition(condition, Context{"another": "acme"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatal("expected false")
	}
}

func TestEngine_StableOrderForSamePriority(t *testing.T) {
	rules := []Rule{
		{
			ID:       "first",
			Priority: 10,
			Condition: RawCondition{
				Operator: OperatorAlways,
			},
		},
		{
			ID:       "second",
			Priority: 10,
			Condition: RawCondition{
				Operator: OperatorAlways,
			},
		},
	}

	engine, err := NewEngine(rules)
	if err != nil {
		t.Fatalf("unexpected NewEngine error: %v", err)
	}

	matches := engine.EvaluateAll(Context{})
	if len(matches) != 2 {
		t.Fatalf("expected 2 matches, got %d", len(matches))
	}
	if matches[0].Rule.ID != "first" || matches[1].Rule.ID != "second" {
		t.Fatalf("expected stable rule order, got %q then %q", matches[0].Rule.ID, matches[1].Rule.ID)
	}
}

func TestEngine_PayloadImmutability(t *testing.T) {
	rules := []Rule{
		{
			ID:       "rule",
			Priority: 1,
			Condition: RawCondition{
				Operator: OperatorAlways,
			},
			Payload: map[string]string{"decision": "allow"},
		},
	}

	engine, err := NewEngine(rules)
	if err != nil {
		t.Fatalf("unexpected NewEngine error: %v", err)
	}

	match, ok := engine.EvaluateFirst(Context{})
	if !ok {
		t.Fatal("expected a match")
	}

	match.Rule.Payload["decision"] = "deny"

	match2, ok := engine.EvaluateFirst(Context{})
	if !ok {
		t.Fatal("expected a match")
	}
	if match2.Rule.Payload["decision"] != "allow" {
		t.Fatalf("engine payload was mutated via returned match: got %q", match2.Rule.Payload["decision"])
	}
}

func TestEngine_ConditionImmutability(t *testing.T) {
	rules := []Rule{
		{
			ID:       "rule",
			Priority: 1,
			Condition: RawCondition{
				Operator: OperatorAND,
				Conditions: []RawCondition{
					{Operator: OperatorEquals, Field: "tenant", Value: "acme"},
					{Operator: OperatorEquals, Field: "status", Value: "active"},
				},
			},
		},
	}

	engine, err := NewEngine(rules)
	if err != nil {
		t.Fatalf("unexpected NewEngine error: %v", err)
	}

	match, ok := engine.EvaluateFirst(Context{"tenant": "acme", "status": "active"})
	if !ok {
		t.Fatal("expected a match")
	}

	match.Rule.Condition.Conditions[0].Value = "other"

	match2, ok := engine.EvaluateFirst(Context{"tenant": "acme", "status": "active"})
	if !ok {
		t.Fatal("expected a match")
	}
	if match2.Rule.Condition.Conditions[0].Value != "acme" {
		t.Fatalf("engine condition was mutated via returned match: got %q", match2.Rule.Condition.Conditions[0].Value)
	}
}

func TestEngine_WithLogger_DebugEvents(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	engine, err := NewEngine([]Rule{
		{
			ID:       "rule",
			Priority: 1,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "source",
				Value:    "intune",
			},
		},
	}, WithLogger(logger))
	if err != nil {
		t.Fatalf("unexpected NewEngine error: %v", err)
	}

	_, ok := engine.EvaluateFirst(Context{"source": "intune"})
	if !ok {
		t.Fatal("expected match")
	}

	logs := buf.String()
	if !strings.Contains(logs, "building engine") {
		t.Fatalf("expected build log, got: %s", logs)
	}
	if !strings.Contains(logs, "evaluate first matched") {
		t.Fatalf("expected evaluate log, got: %s", logs)
	}
}

func TestConditionString_ANDNot(t *testing.T) {
	rawCond := RawCondition{
		Operator: OperatorAND,
		Conditions: []RawCondition{
			{
				Operator: OperatorOR,
				Conditions: []RawCondition{
					{
						Operator: OperatorAND,
						Conditions: []RawCondition{
							{Operator: OperatorEquals, Field: "A", Value: "foo"},
							{Operator: OperatorEquals, Field: "B", Value: "bar"},
						},
					},
					{
						Operator: OperatorAND,
						Conditions: []RawCondition{
							{Operator: OperatorEquals, Field: "B", Value: "bar"},
							{Operator: OperatorEquals, Field: "C", Value: "baz"},
						},
					},
				},
			},
			{
				Operator:  OperatorNOT,
				Condition: &RawCondition{Operator: OperatorEquals, Field: "E", Value: "qux"},
			},
		},
	}

	cond, err := CompileCondition(rawCond)
	if err != nil {
		t.Fatalf("CompileCondition failed: %v", err)
	}

	got := cond.String()
	want := `(((A == "foo" AND B == "bar") OR (B == "bar" AND C == "baz")) AND NOT E == "qux")`
	if got != want {
		t.Errorf("Condition.String() = %q, want %q", got, want)
	}
}

func TestConditionString_ExistsAndAlways(t *testing.T) {
	c1, err := CompileCondition(RawCondition{Operator: OperatorExists, Field: "tenant"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := c1.String(); got != "EXISTS(tenant)" {
		t.Fatalf("unexpected exists string: %q", got)
	}

	c2, err := CompileCondition(RawCondition{Operator: OperatorAlways})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := c2.String(); got != "ALWAYS" {
		t.Fatalf("unexpected always string: %q", got)
	}
}

func TestAndOrEvaluationBranches(t *testing.T) {
	andCond, err := CompileCondition(RawCondition{
		Operator: OperatorAND,
		Conditions: []RawCondition{
			{Operator: OperatorEquals, Field: "a", Value: "1"},
			{Operator: OperatorEquals, Field: "b", Value: "2"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if andCond.Eval(Context{"a": "1", "b": "2"}) != true {
		t.Fatal("expected and true")
	}
	if andCond.Eval(Context{"a": "1", "b": "x"}) != false {
		t.Fatal("expected and false")
	}

	orCond, err := CompileCondition(RawCondition{
		Operator: OperatorOR,
		Conditions: []RawCondition{
			{Operator: OperatorEquals, Field: "a", Value: "1"},
			{Operator: OperatorEquals, Field: "b", Value: "2"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if orCond.Eval(Context{"a": "x", "b": "2"}) != true {
		t.Fatal("expected or true")
	}
	if orCond.Eval(Context{"a": "x", "b": "y"}) != false {
		t.Fatal("expected or false")
	}
}

func TestEngine_EvaluateFirst_NoMatch(t *testing.T) {
	engine, err := NewEngine([]Rule{
		{
			ID:       "rule",
			Priority: 1,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "source",
				Value:    "intune",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected NewEngine error: %v", err)
	}

	_, ok := engine.EvaluateFirst(Context{"source": "other"})
	if ok {
		t.Fatal("expected no match")
	}
}

func TestEngine_EvaluateFirstIndex(t *testing.T) {
	engine, err := NewEngine([]Rule{
		{
			ID:       "fallback",
			Priority: 100,
			Condition: RawCondition{
				Operator: OperatorAlways,
			},
		},
		{
			ID:       "strict",
			Priority: 10,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "source",
				Value:    "intune",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected NewEngine error: %v", err)
	}

	idx, ok := engine.EvaluateFirstIndex(Context{"source": "intune"})
	if !ok {
		t.Fatal("expected a match")
	}
	if idx != 1 {
		t.Fatalf("unexpected index: got %d want %d", idx, 1)
	}
}

func TestEngine_EvaluateAllIndexes(t *testing.T) {
	engine, err := NewEngine([]Rule{
		{
			ID:       "r1",
			Priority: 2,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "source",
				Value:    "intune",
			},
		},
		{
			ID:       "r2",
			Priority: 1,
			Condition: RawCondition{
				Operator: OperatorAlways,
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected NewEngine error: %v", err)
	}

	buf := make([]int, 0, 4)
	indexes := engine.EvaluateAllIndexes(Context{"source": "intune"}, buf)
	if len(indexes) != 2 {
		t.Fatalf("unexpected indexes len: %d", len(indexes))
	}
	if indexes[0] != 1 || indexes[1] != 0 {
		t.Fatalf("unexpected indexes order: %v", indexes)
	}
}

func TestConditionRoundTrip(t *testing.T) {
	expr := `(((A == "foo" AND B == "bar") OR (B == "bar" AND C == "baz")) AND NOT E == "q ux")`

	raw, err := parseRawConditionString(expr)
	if err != nil {
		t.Fatalf("parseRawConditionString failed: %v", err)
	}

	cond, err := CompileCondition(raw)
	if err != nil {
		t.Fatalf("CompileCondition failed: %v", err)
	}

	got := cond.String()
	if got != expr {
		t.Errorf("round-trip mismatch:\n got = %q\n want= %q", got, expr)
	}
}
