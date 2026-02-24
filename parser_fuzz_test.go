package decidr

import "testing"

func FuzzParseConditionString(f *testing.F) {
	seeds := []string{
		`ALWAYS`,
		`source == "intune"`,
		`(source == "intune" AND platform == "ios") OR tenant == "*"`,
		`NOT status == "blocked"`,
		`source = "broken"`,
		`(((`,
		`name == "vpn \"corp\""`,
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, expr string) {
		raw, err := ParseConditionString(expr)
		if err != nil {
			return
		}

		if _, err = CompileCondition(raw); err != nil {
			t.Fatalf("parsed condition failed to compile: %v", err)
		}
	})
}
