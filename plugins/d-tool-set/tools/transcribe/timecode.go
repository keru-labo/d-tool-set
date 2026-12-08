package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func RoundSeconds(s float64) float64 {
	r := math.Round(s*1000) / 1000
	if r == 0 {
		return 0
	}
	return r
}

func ParseTimestamp(s string) (float64, error) {
	if s == "" {
		return 0, fmt.Errorf("timestamp must not be empty")
	}
	hhStr, rest, hasColon := strings.Cut(s, ":")
	if !hasColon {
		v, _, ok := parseDecimal(s)
		if !ok {
			return 0, fmt.Errorf("invalid timestamp %q: expected non-negative decimal seconds", s)
		}
		return v, nil
	}

	mmStr, ssStr, ok := strings.Cut(rest, ":")
	if !ok || strings.Contains(ssStr, ":") {
		return 0, fmt.Errorf("invalid timestamp %q: expected HH:MM:SS or decimal seconds", s)
	}
	if !isASCIIDigits(hhStr) {
		return 0, fmt.Errorf("invalid timestamp %q: invalid hours", s)
	}
	hh, err := strconv.ParseInt(hhStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid timestamp %q: hours out of range", s)
	}
	if len(mmStr) != 2 || !isASCIIDigits(mmStr) {
		return 0, fmt.Errorf("invalid timestamp %q: invalid minutes", s)
	}
	mm := int(mmStr[0]-'0')*10 + int(mmStr[1]-'0')
	if mm >= 60 {
		return 0, fmt.Errorf("invalid timestamp %q: minutes must be < 60", s)
	}
	sec, intLen, ok := parseDecimal(ssStr)
	if !ok || intLen != 2 || sec >= 60 {
		return 0, fmt.Errorf("invalid timestamp %q: invalid seconds", s)
	}
	return float64(hh)*3600 + float64(mm)*60 + sec, nil
}

func parseDecimal(s string) (float64, int, bool) {
	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if !isASCIIDigits(intPart) || (hasDot && !isASCIIDigits(fracPart)) {
		return 0, 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, 0, false
	}
	return v, len(intPart), true
}

func isASCIIDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
