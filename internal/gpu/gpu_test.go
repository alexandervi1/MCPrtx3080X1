package gpu

import "testing"

func TestNormalize(t *testing.T) {
	tests := []struct {
		input string
		want  any
	}{
		{" 267.2 ", 267.2},
		{"210", 210.0},
		{"P8", "P8"},
		{"[N/A]", "[N/A]"},
		{"0x0000000000000001", 1.0},
		{"", nil},
	}
	for _, tt := range tests {
		got := normalize(tt.input)
		if got != tt.want {
			t.Fatalf("normalize(%q) = %#v (%T), want %#v (%T)", tt.input, got, got, tt.want, tt.want)
		}
	}
}

func TestParseCSV(t *testing.T) {
	fields := []string{"name", "power.limit", "temperature.gpu"}
	rows, err := parseCSV(fields, "NVIDIA GeForce RTX 3080, 267.2, 42\n\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0]["name"] != "NVIDIA GeForce RTX 3080" {
		t.Fatalf("name = %#v", rows[0]["name"])
	}
	if rows[0]["power.limit"] != 267.2 {
		t.Fatalf("power = %#v", rows[0]["power.limit"])
	}
}

func TestParseCSVQuotedComma(t *testing.T) {
	fields := []string{"name", "power.limit"}
	rows, err := parseCSV(fields, `"NVIDIA RTX, Special", 100`+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["name"] != "NVIDIA RTX, Special" {
		t.Fatalf("quoted comma parsed wrong: %#v", rows)
	}
}

func TestIsActive(t *testing.T) {
	for _, value := range []any{nil, "", "0", "Not Active", "false", "0x00000000", "[N/A]", "n/a"} {
		if isActive(value) {
			t.Fatalf("isActive(%#v) = true, want false", value)
		}
	}
	for _, value := range []any{"Active", "0x00000001", "1"} {
		if !isActive(value) {
			t.Fatalf("isActive(%#v) = false, want true", value)
		}
	}
}

func TestNumericOrNil(t *testing.T) {
	if got := numericOrNil(267.2); got != 267.2 {
		t.Fatalf("numericOrNil(267.2) = %#v", got)
	}
	if got := numericOrNil("[N/A]"); got != nil {
		t.Fatalf("numericOrNil([N/A]) = %#v, want nil", got)
	}
	if got := numericOrNil(nil); got != nil {
		t.Fatalf("numericOrNil(nil) = %#v, want nil", got)
	}
}

func TestSameLimit(t *testing.T) {
	a, b, c := 267.2, 267.2, 380.0
	if !SameLimit(&a, &b) {
		t.Fatal("equal limits reported different")
	}
	if SameLimit(&a, &c) {
		t.Fatal("different limits reported equal")
	}
	if !SameLimit(nil, nil) {
		t.Fatal("two nil limits should be equal")
	}
	if SameLimit(nil, &a) || SameLimit(&a, nil) {
		t.Fatal("nil and a number should differ")
	}
}
