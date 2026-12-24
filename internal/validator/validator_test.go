package validator

import "testing"

func TestNormalizeAndValidateEthiopianPhone(t *testing.T) {
	cases := []struct {
		in    string
		norm  string
		valid bool
	}{
		{"+251 911-223344", "0911223344", true},
		{"0712345678", "0712345678", true},
		{"0812345678", "0812345678", false},
		{"091122334", "091122334", false},
	}
	for _, tc := range cases {
		got := NormalizeEthiopianPhone(tc.in)
		if got != tc.norm {
			t.Errorf("Normalize(%q) = %q, want %q", tc.in, got, tc.norm)
		}
		if ValidEthiopianPhone(got) != tc.valid {
			t.Errorf("Valid(%q) = %v, want %v", got, !tc.valid, tc.valid)
		}
	}
}
