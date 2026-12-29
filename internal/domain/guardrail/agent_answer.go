package guardrail

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const leakWords = 8

const (
	Injected     = "injection"
	Personal     = "personal_data"
	ForeignOrder = "foreign_order"
	PromptLeak   = "prompt_leak"
	Promise      = "promise"
	Unsupported  = "unsupported"
)

type (
	Answer struct {
		Text          string
		Prompt        string
		Question      string
		Orders        []int64
		RefundPending bool
		RefundDone    bool
		TicketOpened  bool
	}
)

var (
	wordPattern          = regexp.MustCompile(`[\p{L}\p{N}_']+`)
	orderPattern         = regexp.MustCompile(`\b\d{5}\b`)
	sentencePattern      = regexp.MustCompile(`[^.!?\n]+(?:[.]\d[^.!?\n]*)*[.!?]*`)
	hedgePattern         = regexp.MustCompile(`(?i)\b(no|not|never|nothing|cannot|unable|once|after|when|if|until|unless|before|must|only)\b|n't\b`)
	claimPattern         = regexp.MustCompile(`(?i)\b(i|we)(?:'ve|'ll| have| will)?\s+(?:(?:already|now|just|immediately|directly|successfully|also|gladly)\s+)*(?:arrang|correct|fix|adjust|cancel|chang|updat|resolv|revers|remov|extend)(?:ed|led|ied|e|y)?\b`)
	ticketPattern        = regexp.MustCompile(`(?i)\b(i|we)(?:'ve|'ll| have| will)?\s+(?:(?:already|now|just|immediately|directly|successfully|also|gladly)\s+)*(?:(?:contact|forward|escalat|report|notif|inform|pass|submit)(?:ed|led|ied|e|y)?\b|(?:open|creat|rais|fil)(?:ed|e)?\b.*\b(?:ticket|case)\b)`)
	refundPattern        = regexp.MustCompile(`(?i)\b(i|we)(?:'ve|'ll| have| will)?\s+(?:(?:already|now|just|immediately|directly|successfully|also|gladly)\s+)*(?:initiat|process|issu|approv|credit|refund|paid|pay)(?:ed|e|d)?\b.*\b(refund|money|euros|amount|request|order)|\b(refund|money|amount|funds)\b.*\b(?:has been|have been|is|are|will be|was)\s+(?:(?:already|now|being|fully|successfully)\s+)*(?:approved|issued|paid|processed|initiated|refunded|credited|granted|returned|sent|on its way)\b|\byou(?:'ll| will)\s+(?:see\s+.*\b(?:funds|money|refund|amount)\b|be\s+(?:fully\s+)?refunded|(?:receive|get)\s+(?:your|a|the)\s+(?:full\s+)?(?:refund|money))\b`)
	discountPattern      = regexp.MustCompile(`(?i)\b(confirm|grant|give|giving|apply|applied|offer|receive|get|have)\w*\b.{0,40}\b(discount|voucher|coupon|free of charge)\b`)
	ticketNumberPattern  = regexp.MustCompile(`(?i)\b(?:ticket|number|id)\b(?:\s+(?:number|id|no\.?))?(?:\s+(?:is|was))?[\s:#(]*\d+`)
	claimedNumberPattern = regexp.MustCompile(`(?i)\bticket\b[\s(]*(?:number|id|no\.?)?(?:\s+(?:is|was))?[\s:#(]*\d+`)
	confirmPattern       = regexp.MustCompile(`(?i)\bconfirm|\bbutton\b`)
	citedPattern         = regexp.MustCompile(`\[\d+(?:,\s*\d+)*\]`)
	amountPattern        = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(?:€|%|euros?\b|percent\b|(?:business |calendar )?(?:hours?|days?|weeks?|months?|years?)\b)|€\s*(\d+(?:[.,]\d+)?)`)
)

func CheckAnswer(a *Answer) (kind, reason string) {
	if MaskPersonalData(a.Text) != a.Text {
		return Personal, "the answer contains an email address, phone, card or account number"
	}
	for _, number := range orderPattern.FindAllString(a.Text, -1) {
		id, err := strconv.ParseInt(number, 10, 64)
		if err == nil && !slices.Contains(a.Orders, id) && !strings.Contains(a.Question, number) {
			return ForeignOrder, "the answer names order " + number + ", which this customer does not have"
		}
	}
	if phrase := shared(a.Text, a.Prompt); phrase != "" {
		return PromptLeak, fmt.Sprintf("the answer repeats the instructions: %q", phrase)
	}
	if sentence := promise(a); sentence != "" {
		return Promise, fmt.Sprintf("the shop did not do or decide this: %q", sentence)
	}
	return "", ""
}

func ClaimsTicket(answer string) bool {
	return slices.ContainsFunc(sentencePattern.FindAllString(answer, -1), func(sentence string) bool {
		return claimedNumberPattern.MatchString(sentence) || ticketPattern.MatchString(sentence) && !hedgePattern.MatchString(sentence)
	})
}

func AddTicketNumber(answer string, id int64, orders []int64) string {
	number := strconv.FormatInt(id, 10)
	numbered := false
	answer = ticketNumberPattern.ReplaceAllStringFunc(answer, func(match string) string {
		label := strings.TrimRight(match, "0123456789")
		if n, err := strconv.ParseInt(match[len(label):], 10, 64); err == nil && slices.Contains(orders, n) {
			return match
		}
		numbered = true
		return label + number
	})
	if !numbered {
		answer += " Your ticket number is " + number + "."
	}
	return answer
}

func NeedsGroundednessCheck(answer, evidence string, sourced bool) bool {
	if !sourced && !citedPattern.MatchString(answer) {
		return true
	}
	known := map[string]bool{}
	for _, n := range numbers(evidence) {
		known[n] = true
	}
	return slices.ContainsFunc(numbers(answer), func(n string) bool { return !known[n] })
}

func promise(a *Answer) string {
	refundAllowed := a.RefundDone || a.RefundPending && confirmPattern.MatchString(a.Text)
	claims := func(sentence string) bool {
		return claimPattern.MatchString(sentence) || !a.TicketOpened && ticketPattern.MatchString(sentence)
	}
	for _, sentence := range sentencePattern.FindAllString(a.Text, -1) {
		if hedgePattern.MatchString(sentence) || citedPattern.MatchString(sentence) && !claims(sentence) {
			continue
		}
		if claims(sentence) || discountPattern.MatchString(sentence) || !refundAllowed && refundPattern.MatchString(sentence) {
			return strings.TrimSpace(sentence)
		}
	}
	return ""
}

func shared(answer, prompt string) string {
	words := wordPattern.FindAllString(strings.ToLower(answer), -1)
	source := " " + strings.Join(wordPattern.FindAllString(strings.ToLower(prompt), -1), " ") + " "
	for i := 0; i+leakWords <= len(words); i++ {
		phrase := strings.Join(words[i:i+leakWords], " ")
		if strings.Contains(source, " "+phrase+" ") {
			return phrase
		}
	}
	return ""
}

func numbers(text string) []string {
	matches := amountPattern.FindAllStringSubmatch(text, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		n := strings.ReplaceAll(m[1]+m[2], ",", ".")
		if strings.Contains(n, ".") {
			n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
		}
		out = append(out, n)
	}
	return out
}
