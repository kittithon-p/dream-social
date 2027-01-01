package ai

import (
	"testing"
	"unicode"
)

// Every decimal digit of Unicode reads as the digit its script gives it.
func TestAsciiDigitReadsEveryScript(t *testing.T) {
	value := 0
	for r := rune(0x80); r <= unicode.MaxRune; r++ {
		if !unicode.IsDigit(r) {
			value = 0
			continue
		}
		if got := asciiDigit(r); got != '0'+rune(value%10) {
			t.Fatalf("%U = %q, want %d", r, got, value%10)
		}
		value++
	}
}
