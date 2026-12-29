package messagerouting

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const (
	Greeting = "greeting"
	Orders   = "order_lookup"
	Cache    = "cache"
	Model    = "model"
)

const (
	hello    = "hello"
	thanks   = "thanks"
	goodbye  = "goodbye"
	list     = "list"
	where    = "where"
	received = "received"
	deadline = "deadline"
	total    = "total"
)

const staleTracking = 5 * 24 * time.Hour

type (
	Intent struct {
		Route   string
		Action  string
		Subject string
	}

	rule struct {
		action  string
		pattern *regexp.Regexp
	}
)

var (
	greetings = []rule{
		{hello, regexp.MustCompile(`^(?:hi|hello|hey|good (?:morning|afternoon|evening|day))(?: there| again)?$`)},
		{thanks, regexp.MustCompile(`^(?:(?:ok|okay|great|perfect|super) )?(?:thanks|thank you|thx)(?: (?:so much|very much|a lot|again|for (?:the|your) help))?$`)},
		{goodbye, regexp.MustCompile(`^(?:bye|bye bye|goodbye|see you|have a nice day)$`)},
	}
	lookups = []rule{
		{list, regexp.MustCompile(`^(?:what did i (?:order|buy)(?: recently| lately)?|(?:show|list|show me)(?: all)?(?: of)? my (?:recent )?orders|what are my (?:recent )?orders)$`)},
		{where, regexp.MustCompile(`^(?:where is|where's|track|what is the status of|what's the status of|status of) (.+)$`)},
		{received, regexp.MustCompile(`^when (?:was (.+) delivered|did (.+) arrive)$`)},
		{deadline, regexp.MustCompile(`^(?:until when|how long) can i (?:return|send back) (.+)$`)},
		{total, regexp.MustCompile(`^how much did i pay for (.+?)(?: including shipping| in total)?$`)},
	}

	opening       = regexp.MustCompile(`^(?:hi|hello|hey|good (?:morning|afternoon|evening))(?: there)? `)
	closing       = regexp.MustCompile(` (?:please|thanks|thank you)$`)
	determiner    = regexp.MustCompile(`^(?:my|the) `)
	punctuation   = regexp.MustCompile(`[\s,.!?]+`)
	numberPattern = regexp.MustCompile(`^(?:order )?(?:number )?#?(\d{5})$`)
)

func Classify(message string) Intent {
	text := strings.TrimSpace(punctuation.ReplaceAllString(strings.ToLower(strings.ReplaceAll(message, "’", "'")), " "))
	for _, r := range greetings {
		if r.pattern.MatchString(text) {
			return Intent{Route: Greeting, Action: r.action}
		}
	}
	text = closing.ReplaceAllString(opening.ReplaceAllString(text, ""), "")
	for _, r := range lookups {
		if m := r.pattern.FindStringSubmatch(text); m != nil {
			return Intent{Route: Orders, Action: r.action, Subject: determiner.ReplaceAllString(strings.Join(m[1:], ""), "")}
		}
	}
	return Intent{Route: Model}
}

func AnswerGreeting(action, name string) string {
	switch action {
	case thanks:
		return "You're welcome, " + name + "! Is there anything else I can help you with?"
	case goodbye:
		return "Goodbye, " + name + ", and have a nice day!"
	}
	return "Hello " + name + "! I can help you with your orders, refunds and our policies. What would you like to know?"
}

func AnswerOrderQuestion(in Intent, orders []domain.OrderView, followUp bool) string {
	if in.Action == list {
		return overview(orders)
	}
	if m := numberPattern.FindStringSubmatch(in.Subject); m != nil {
		i := slices.IndexFunc(orders, func(o domain.OrderView) bool { return strconv.FormatInt(o.OrderID, 10) == m[1] })
		if i < 0 {
			return "I cannot find order " + m[1] + " on this account. Please check the number."
		}
		return describe(in.Action, &orders[i])
	}
	var found *domain.OrderView
	for i := range orders {
		o := &orders[i]
		match := named(in.Subject, o.Item)
		if in.Subject == "order" {
			match = !followUp && in.Action == where && o.DeliveredOn == ""
		}
		if !match {
			continue
		}
		if found != nil {
			return ""
		}
		found = o
	}
	if found == nil {
		return ""
	}
	return describe(in.Action, found)
}

func named(subject, item string) bool {
	words := strings.Fields(strings.ToLower(item))
	for _, w := range strings.Fields(subject) {
		if !slices.Contains(words, w) {
			return false
		}
	}
	return subject != ""
}

func describe(action string, o *domain.OrderView) string {
	if o.RefundStatus != "" {
		return ""
	}
	name := fmt.Sprintf("Your order %d (%s)", o.OrderID, o.Item)
	switch action {
	case where:
		return location(name, o)
	case received:
		if o.DeliveredOn != "" {
			return name + " was delivered on " + day(o.DeliveredOn) + "."
		}
	case deadline:
		switch {
		case o.ReturnUntil == "" || o.FinalSale:
			return ""
		case o.ReturnUntil < time.Now().Format(time.DateOnly):
			return "The return window for order " + strconv.FormatInt(o.OrderID, 10) + " (" + o.Item + ") ended on " + day(o.ReturnUntil) + "."
		}
		return name + " can be returned until " + day(o.ReturnUntil) + "."
	case total:
		return fmt.Sprintf("%s cost %s in total: %s for the item and %s for shipping.", name, o.Total, o.Price, o.ShippingFee)
	}
	return ""
}

func location(name string, o *domain.OrderView) string {
	switch {
	case o.Status == "processing":
		return name + " is being processed and has not been shipped yet. You ordered it on " + day(o.OrderedOn) + "."
	case o.Status == "shipped" && o.TrackingUpdatedOn > time.Now().Add(-staleTracking).Format(time.DateOnly):
		return name + " has been shipped but not delivered yet. The tracking was last updated on " + day(o.TrackingUpdatedOn) + "."
	case o.Status == "delivered" && o.DeliveredOn != "":
		return name + " was delivered on " + day(o.DeliveredOn) + ". If you did not receive it, please tell me."
	}
	return ""
}

func overview(orders []domain.OrderView) string {
	if len(orders) == 0 {
		return "There are no orders on this account."
	}
	var b strings.Builder
	b.WriteString("These are your orders:")
	for i := range orders {
		o := &orders[i]
		fmt.Fprintf(&b, "\n- %d: %s, ordered on %s, %s", o.OrderID, o.Item, day(o.OrderedOn), o.Status)
	}
	return b.String()
}

func day(date string) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return t.Format("2 January 2006")
}
