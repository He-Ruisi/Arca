package stringutil

import (
	"strings"
	"unicode"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// GB2312 level-1 Chinese character boundaries (sorted by pinyin) for fast initial extraction.
var gbInitialTable = []struct {
	minCode uint16
	letter  byte
}{
	{0xB0A1, 'a'},
	{0xB0C5, 'b'},
	{0xB2C1, 'c'},
	{0xB4EE, 'd'},
	{0xB6EA, 'e'},
	{0xB7A2, 'f'},
	{0xB8C1, 'g'},
	{0xB9FE, 'h'},
	{0xBBF7, 'j'},
	{0xBFA6, 'k'},
	{0xC0AC, 'l'},
	{0xC2E8, 'm'},
	{0xC4C3, 'n'},
	{0xC5B6, 'o'},
	{0xC5BE, 'p'},
	{0xC6DA, 'q'},
	{0xC8BB, 'r'},
	{0xC8F6, 's'},
	{0xCBF0, 't'},
	{0xCDDA, 'w'},
	{0xCEF4, 'x'},
	{0xD1B9, 'y'},
	{0xD4D1, 'z'},
}

// PinyinInitials converts Chinese characters in s to lowercase pinyin initials while
// preserving ASCII letters and digits in lowercase.
func PinyinInitials(s string) string {
	enc := simplifiedchinese.GBK.NewEncoder()
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x80 {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(unicode.ToLower(r))
			}
			continue
		}
		if initial, ok := runePinyinInitial(enc, r); ok {
			b.WriteByte(initial)
		}
	}
	return b.String()
}

// MatchesQuery reports whether query matches any of fields either as a case-insensitive
// substring or as a substring of the field's pinyin initials.
func MatchesQuery(query string, fields ...string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	qInitials := PinyinInitials(q)
	for _, field := range fields {
		if field == "" {
			continue
		}
		lower := strings.ToLower(field)
		if strings.Contains(lower, q) {
			return true
		}
		if qInitials != "" && strings.Contains(PinyinInitials(field), qInitials) {
			return true
		}
	}
	return false
}

func runePinyinInitial(enc interface{ Bytes([]byte) ([]byte, error) }, r rune) (byte, bool) {
	gbkBytes, err := enc.Bytes([]byte(string(r)))
	if err != nil || len(gbkBytes) != 2 {
		return 0, false
	}
	code := uint16(gbkBytes[0])<<8 | uint16(gbkBytes[1])
	if code < 0xB0A1 || code > 0xD7F9 {
		return 0, false
	}
	for i := len(gbInitialTable) - 1; i >= 0; i-- {
		if code >= gbInitialTable[i].minCode {
			return gbInitialTable[i].letter, true
		}
	}
	return 0, false
}

