package decidr

import (
	"strings"
	"testing"
)

func TestParseConditionString_Always(t *testing.T) {
	raw, err := ParseConditionString("ALWAYS")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if raw.Operator != OperatorAlways {
		t.Fatalf("expected %q operator, got %q", OperatorAlways, raw.Operator)
	}
}

func TestParseConditionString_Exists(t *testing.T) {
	raw, err := ParseConditionString(`EXISTS(tenant)`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if raw.Operator != OperatorExists || raw.Field != "tenant" {
		t.Fatalf("unexpected parsed exists condition: %+v", raw)
	}
}

func TestParseConditionString_ExistsErrors(t *testing.T) {
	cases := []string{
		`EXISTS tenant)`,
		`EXISTS()`,
		`EXISTS(tenant`,
	}
	for _, expr := range cases {
		if _, err := ParseConditionString(expr); err == nil {
			t.Fatalf("expected error for %q", expr)
		}
	}
}

func TestParseConditionString_InvalidSyntax(t *testing.T) {
	_, err := ParseConditionString(`source = "intune"`)
	if err == nil {
		t.Fatal("expected parser error")
	}
	if !strings.Contains(err.Error(), "expected '=='") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseConditionString_AtomErrors(t *testing.T) {
	cases := []string{
		`== "x"`,
		`field ==`,
	}
	for _, expr := range cases {
		if _, err := ParseConditionString(expr); err == nil {
			t.Fatalf("expected parser error for %q", expr)
		}
	}
}

func TestParseConditionString_EscapedString(t *testing.T) {
	raw, err := ParseConditionString(`note == "vpn \"corp\" profile"`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cond, err := CompileCondition(raw)
	if err != nil {
		t.Fatalf("unexpected compile error: %v", err)
	}

	got := cond.String()
	want := `note == "vpn \"corp\" profile"`
	if got != want {
		t.Fatalf("unexpected condition string: got %q want %q", got, want)
	}
}

func TestParseConditionString_MaxDepth(t *testing.T) {
	var b strings.Builder
	for i := 0; i < MaxConditionDepth+1; i++ {
		b.WriteString("(")
	}
	b.WriteString(`x == "1"`)
	for i := 0; i < MaxConditionDepth+1; i++ {
		b.WriteString(")")
	}

	_, err := ParseConditionString(b.String())
	if err == nil {
		t.Fatal("expected max depth error")
	}
	if !strings.Contains(err.Error(), "max depth") {
		t.Fatalf("unexpected error: %v", err)
	}
}
