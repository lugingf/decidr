package decidr

import (
	"fmt"
	"testing"
)

func BenchmarkEngineEvaluateFirst_MatchFirst(b *testing.B) {
	engine := mustNewEngineForBench([]Rule{
		{
			ID:       "first",
			Priority: 1,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "source",
				Value:    "intune",
			},
		},
		{
			ID:       "fallback",
			Priority: 100,
			Condition: RawCondition{
				Operator: OperatorAlways,
			},
		},
	})

	ctx := Context{"source": "intune"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := engine.EvaluateFirst(ctx); !ok {
			b.Fatal("expected a match")
		}
	}
}

func BenchmarkEngineEvaluateFirst_MatchLast1000Rules(b *testing.B) {
	rules := make([]Rule, 0, 1000)
	for i := 0; i < 999; i++ {
		rules = append(rules, Rule{
			ID:       fmt.Sprintf("r-%d", i),
			Priority: i,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "source",
				Value:    "other",
			},
		})
	}
	rules = append(rules, Rule{
		ID:       "last",
		Priority: 999,
		Condition: RawCondition{
			Operator: OperatorEquals,
			Field:    "source",
			Value:    "intune",
		},
	})

	engine := mustNewEngineForBench(rules)
	ctx := Context{"source": "intune"}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := engine.EvaluateFirst(ctx); !ok {
			b.Fatal("expected a match")
		}
	}
}

func BenchmarkEngineEvaluateAll_1000Rules(b *testing.B) {
	rules := make([]Rule, 0, 1000)
	for i := 0; i < 1000; i++ {
		rules = append(rules, Rule{
			ID:       fmt.Sprintf("r-%d", i),
			Priority: i,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "source",
				Value:    "intune",
			},
		})
	}

	engine := mustNewEngineForBench(rules)
	ctx := Context{"source": "intune"}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		matches := engine.EvaluateAll(ctx)
		if len(matches) != 1000 {
			b.Fatalf("unexpected matches len: %d", len(matches))
		}
	}
}

func BenchmarkEngineEvaluateFirstIndex_MatchLast1000Rules(b *testing.B) {
	rules := make([]Rule, 0, 1000)
	for i := 0; i < 999; i++ {
		rules = append(rules, Rule{
			ID:       fmt.Sprintf("r-%d", i),
			Priority: i,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "source",
				Value:    "other",
			},
		})
	}
	rules = append(rules, Rule{
		ID:       "last",
		Priority: 999,
		Condition: RawCondition{
			Operator: OperatorEquals,
			Field:    "source",
			Value:    "intune",
		},
	})

	engine := mustNewEngineForBench(rules)
	ctx := Context{"source": "intune"}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := engine.EvaluateFirstIndex(ctx); !ok {
			b.Fatal("expected a match")
		}
	}
}

func BenchmarkEngineEvaluateAllIndexes_1000Rules(b *testing.B) {
	rules := make([]Rule, 0, 1000)
	for i := 0; i < 1000; i++ {
		rules = append(rules, Rule{
			ID:       fmt.Sprintf("r-%d", i),
			Priority: i,
			Condition: RawCondition{
				Operator: OperatorEquals,
				Field:    "source",
				Value:    "intune",
			},
		})
	}

	engine := mustNewEngineForBench(rules)
	ctx := Context{"source": "intune"}
	buf := make([]int, 0, 1000)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		indexes := engine.EvaluateAllIndexes(ctx, buf)
		if len(indexes) != 1000 {
			b.Fatalf("unexpected indexes len: %d", len(indexes))
		}
	}
}

func BenchmarkParseConditionString_Complex(b *testing.B) {
	expr := `((source == "intune" AND (platform == "ios" OR platform == "android")) AND NOT status == "blocked") OR EXISTS(tenant)`

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		raw, err := ParseConditionString(expr)
		if err != nil {
			b.Fatal(err)
		}
		if _, err = CompileCondition(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func mustNewEngineForBench(rules []Rule) *Engine {
	engine, err := NewEngine(rules)
	if err != nil {
		panic(err)
	}
	return engine
}
