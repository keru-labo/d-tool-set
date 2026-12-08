package main

import (
	"math"
	"testing"
)

func TestParseTimestampValid(t *testing.T) {
	tests := []struct {
		in   string
		want float64
	}{
		{"0", 0},
		{"0.0", 0},
		{"12", 12},
		{"12.5", 12.5},
		{"0.25", 0.25},
		{"3600.125", 3600.125},
		{"00:00:00", 0},
		{"00:00:00.000", 0},
		{"01:02:03", 3723},
		{"00:01:30.5", 90.5},
		{"00:59:59.999", 3599.999},
		{"100:00:01.25", 360001.25},
	}
	for _, tc := range tests {
		got, err := ParseTimestamp(tc.in)
		if err != nil {
			t.Errorf("ParseTimestamp(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("ParseTimestamp(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseTimestampInvalid(t *testing.T) {
	invalid := []string{
		"",
		" ",
		" 10",
		"10 ",
		"-1",
		"-0",
		"-0.5",
		"+1",
		"NaN",
		"nan",
		"Inf",
		"+Inf",
		"-Inf",
		"abc",
		"12.",
		".5",
		".",
		"1e3",
		"1_000",
		"0x10",
		"01:02",
		"01:02:03:04",
		"00:60:00",
		"00:00:60",
		"00:00:60.0",
		"00:00:59.99999999999999999",
		"-01:02:03",
		"+01:02:03",
		"01:2:03",
		"01:02:3",
		"01:02:03.",
		"01:02:.5",
		":02:03",
	}
	for _, in := range invalid {
		got, err := ParseTimestamp(in)
		if err == nil {
			t.Errorf("ParseTimestamp(%q) = %v, want error", in, got)
		}
	}
}

func TestRoundSeconds(t *testing.T) {
	if got := RoundSeconds(10.1 + 0.2); got != 10.3 {
		t.Errorf("RoundSeconds(10.1+0.2) = %v, want 10.3", got)
	}
	if got := RoundSeconds(1.2345); got != 1.235 {
		t.Errorf("RoundSeconds(1.2345) = %v, want 1.235", got)
	}
	zero := math.Copysign(0, -1)
	if got := RoundSeconds(zero); math.Signbit(got) || got != 0 {
		t.Errorf("RoundSeconds(-0.0) = %v (signbit=%v), want +0", got, math.Signbit(got))
	}
}
