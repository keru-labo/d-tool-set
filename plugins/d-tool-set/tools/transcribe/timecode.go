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
	if strings.Contains(s, ":") {
		return parseHMS(s)
	}
	return parseDecimalSeconds(s)
}

func parseHMS(s string) (float64, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, fmt.Errorf("invalid timestamp %q: expected HH:MM:SS or decimal seconds", s)
	}
	hhStr, mmStr, ssStr := parts[0], parts[1], parts[2]
	if !isASCIIUnsignedInt(hhStr) {
		return 0, fmt.Errorf("invalid timestamp %q: invalid hours", s)
	}
	if len(mmStr) != 2 || !isASCIIUnsignedInt(mmStr) {
		return 0, fmt.Errorf("invalid timestamp %q: invalid minutes", s)
	}
	mm, err := strconv.Atoi(mmStr)
	if err != nil || mm >= 60 {
		return 0, fmt.Errorf("invalid timestamp %q: minutes must be < 60", s)
	}
	hh, err := strconv.ParseInt(hhStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid timestamp %q: hours out of range", s)
	}

	secIntStr, secFracStr, hasDot := strings.Cut(ssStr, ".")
	if len(secIntStr) != 2 || !isASCIIUnsignedInt(secIntStr) {
		return 0, fmt.Errorf("invalid timestamp %q: invalid seconds", s)
	}
	if hasDot && !isASCIIUnsignedInt(secFracStr) {
		return 0, fmt.Errorf("invalid timestamp %q: invalid fractional seconds", s)
	}
	secInt, err := strconv.Atoi(secIntStr)
	if err != nil || secInt >= 60 {
		return 0, fmt.Errorf("invalid timestamp %q: seconds must be < 60", s)
	}
	sec, err := strconv.ParseFloat(ssStr, 64)
	if err != nil || math.IsNaN(sec) || math.IsInf(sec, 0) || sec >= 60 {
		return 0, fmt.Errorf("invalid timestamp %q: invalid seconds", s)
	}

	total := float64(hh)*3600 + float64(mm)*60 + sec
	if math.IsNaN(total) || math.IsInf(total, 0) {
		return 0, fmt.Errorf("invalid timestamp %q: value out of range", s)
	}
	return total, nil
}

func parseDecimalSeconds(s string) (float64, error) {
	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if !isASCIIUnsignedInt(intPart) {
		return 0, fmt.Errorf("invalid timestamp %q: expected non-negative decimal seconds", s)
	}
	if hasDot && !isASCIIUnsignedInt(fracPart) {
		return 0, fmt.Errorf("invalid timestamp %q: expected non-negative decimal seconds", s)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, fmt.Errorf("invalid timestamp %q: expected non-negative decimal seconds", s)
	}
	return v, nil
}

func isASCIIUnsignedInt(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
