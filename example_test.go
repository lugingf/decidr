package decidr_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"

	"github.com/lugingf/decidr"
)

func ExampleEngine_EvaluateFirst() {
	rules := []decidr.Rule{
		{
			ID:       "corp-ios",
			Priority: 10,
			Condition: decidr.RawCondition{
				Operator: decidr.OperatorAND,
				Conditions: []decidr.RawCondition{
					{Operator: decidr.OperatorEquals, Field: "source", Value: "intune"},
					{Operator: decidr.OperatorEquals, Field: "platform", Value: "ios"},
				},
			},
			Payload: map[string]string{"decision": "allow"},
		},
		{
			ID:       "fallback",
			Priority: 100,
			Condition: decidr.RawCondition{
				Operator: decidr.OperatorAlways,
			},
			Payload: map[string]string{"decision": "deny"},
		},
	}

	engine, err := decidr.NewEngine(rules)
	if err != nil {
		panic(err)
	}

	match, ok := engine.EvaluateFirst(decidr.Context{
		"source":   "INTUNE",
		"platform": "iOS",
	})
	if !ok {
		panic("expected a match")
	}

	fmt.Printf("rule=%s decision=%s\n", match.Rule.ID, match.Rule.Payload["decision"])
	// Output:
	// rule=corp-ios decision=allow
}

func ExampleEngine_EvaluateAll() {
	rules := []decidr.Rule{
		{
			ID:       "source-intune",
			Priority: 10,
			Condition: decidr.RawCondition{
				Operator: decidr.OperatorEquals,
				Field:    "source",
				Value:    "intune",
			},
		},
		{
			ID:       "mobile",
			Priority: 20,
			Condition: decidr.RawCondition{
				Operator: decidr.OperatorOR,
				Conditions: []decidr.RawCondition{
					{Operator: decidr.OperatorEquals, Field: "platform", Value: "ios"},
					{Operator: decidr.OperatorEquals, Field: "platform", Value: "android"},
				},
			},
		},
		{
			ID:       "not-blocked",
			Priority: 30,
			Condition: decidr.RawCondition{
				Operator: decidr.OperatorNOT,
				Condition: &decidr.RawCondition{
					Operator: decidr.OperatorEquals,
					Field:    "status",
					Value:    "blocked",
				},
			},
		},
	}

	engine, err := decidr.NewEngine(rules)
	if err != nil {
		panic(err)
	}

	matches := engine.EvaluateAll(decidr.Context{
		"source":   "intune",
		"platform": "android",
		"status":   "active",
	})

	ids := make([]string, 0, len(matches))
	for _, match := range matches {
		ids = append(ids, match.Rule.ID)
	}

	fmt.Println(strings.Join(ids, ","))
	// Output:
	// source-intune,mobile,not-blocked
}

func ExampleParseConditionString() {
	expr := `((source == "intune" AND platform == "ios") OR tenant == "*") AND NOT status == "blocked"`

	condition, err := decidr.ParseConditionString(expr)
	if err != nil {
		panic(err)
	}

	ok, err := decidr.EvaluateCondition(condition, decidr.Context{
		"source":   "intune",
		"platform": "ios",
		"status":   "active",
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(ok)
	// Output:
	// true
}

func ExampleParseConditionString_buildRulesForEngine() {
	buildRule := func(id string, priority int, expr string, payload map[string]string) (decidr.Rule, error) {
		cond, err := decidr.ParseConditionString(expr)
		if err != nil {
			return decidr.Rule{}, err
		}

		return decidr.Rule{
			ID:        id,
			Priority:  priority,
			Condition: cond,
			Payload:   payload,
		}, nil
	}

	allowRule, err := buildRule(
		"allow-mobile",
		10,
		`(source == "intune" AND (platform == "ios" OR platform == "android")) AND NOT status == "blocked"`,
		map[string]string{"decision": "allow"},
	)
	if err != nil {
		panic(err)
	}

	fallbackRule, err := buildRule("fallback", 100, `ALWAYS`, map[string]string{"decision": "deny"})
	if err != nil {
		panic(err)
	}

	rules := []decidr.Rule{
		allowRule,
		fallbackRule,
	}

	engine, err := decidr.NewEngine(rules)
	if err != nil {
		panic(err)
	}

	match, ok := engine.EvaluateFirst(decidr.Context{
		"source":   "intune",
		"platform": "android",
		"status":   "active",
	})
	if !ok {
		panic("expected a match")
	}

	fmt.Printf("rule=%s decision=%s\n", match.Rule.ID, match.Rule.Payload["decision"])
	// Output:
	// rule=allow-mobile decision=allow
}

func ExampleNewEngine_withLogger() {
	rules := []decidr.Rule{
		{
			ID:       "allow",
			Priority: 1,
			Condition: decidr.RawCondition{
				Operator: decidr.OperatorAlways,
			},
		},
	}

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	engine, err := decidr.NewEngine(rules, decidr.WithLogger(logger))
	if err != nil {
		panic(err)
	}

	_, _ = engine.EvaluateFirst(decidr.Context{})

	// Demonstrate that debug logging emits build and evaluation events.
	fmt.Println(strings.Contains(logs.String(), "building engine"))
	fmt.Println(strings.Contains(logs.String(), "evaluate first matched"))
	// Output:
	// true
	// true
}
