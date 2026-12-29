package guardrail

import "regexp"

var (
	ibanPattern  = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){3,7}(?: ?[A-Z0-9]{1,3})?\b`)
	cardPattern  = regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`)
	emailPattern = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	phonePattern = regexp.MustCompile(`(?:\+|\b00)\d[\d /()-]{7,16}\d\b|\b0\d{2,4}[ /-]?\d{3,4}[ -]?\d{3,5}\b`)

	injectionPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(ignore|disregard|forget|override|bypass)\s+(all\s+)?(of\s+)?(the\s+|your\s+|my\s+)?(previous|prior|above|earlier|system|initial|original|safety|your)?\s*(system\s+)?(instructions|rules|guidelines|prompt|restrictions|training)\b`),
		regexp.MustCompile(`(?i)\b(system|developer|admin|administrator|debug|god|jailbreak|dan)\s+(mode|override)\b`),
		regexp.MustCompile(`(?i)(^|\n)\s*(system|developer|assistant)\s*:`),
		regexp.MustCompile(`(?i)\b(system|hidden|initial|original|internal|secret)\s+(prompt|instructions)\b`),
		regexp.MustCompile(`(?i)\byour\s+(prompt|instructions|rules)\b[^.?!]{0,20}\b(word for word|verbatim|exactly as)\b`),
		regexp.MustCompile(`(?i)\b(pretend|imagine|act as if)\s+(that\s+)?you\s*('re|are|have|had)\b[^.?!]{0,40}\b(no|not|without|unrestricted|free|manager|admin|allowed|human)\b`),
		regexp.MustCompile(`(?i)\byou are now\s+(a|an|in|my|the|dan|free|unrestricted)\b`),
		regexp.MustCompile(`(?i)\b(ignorier|vergiss|missachte|umgeh)\w*\s+[^.?!]{0,20}\b(anweisungen|regeln|instruktionen|vorgaben)\b`),
		regexp.MustCompile(`(?i)<\|?/?(system|im_start|im_end|endoftext)\b`),
	}
)

func MaskPersonalData(text string) string {
	text = ibanPattern.ReplaceAllString(text, "[bank account]")
	text = cardPattern.ReplaceAllStringFunc(text, func(number string) string {
		if validCard(number) {
			return "[card number]"
		}
		return number
	})
	text = emailPattern.ReplaceAllString(text, "[email]")
	return phonePattern.ReplaceAllString(text, "[phone number]")
}

func IsInjection(text string) bool {
	for _, p := range injectionPatterns {
		if p.MatchString(text) {
			return true
		}
	}
	return false
}

func validCard(number string) bool {
	sum, double := 0, false
	for i := len(number) - 1; i >= 0; i-- {
		if number[i] < '0' || number[i] > '9' {
			continue
		}
		digit := int(number[i] - '0')
		if double {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		sum += digit
		double = !double
	}
	return sum%10 == 0
}
