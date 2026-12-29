package supportagent

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/circuitbreaker"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

const (
	failureLimit = 2
	pause        = 30 * time.Second
	maxPause     = 10 * time.Minute
)

type (
	Tools interface {
		ListOrders(ctx context.Context, in domain.ListOrdersInput) ([]domain.OrderView, error)
		GetOrder(ctx context.Context, in domain.OrderInput) ([]domain.OrderView, error)
		RequestRefund(ctx context.Context, in domain.RefundInput) (domain.RefundOutput, error)
		ContactSupport(ctx context.Context, in domain.TicketInput) (domain.TicketOutput, error)
	}

	Model interface {
		WriteAnswer(ctx context.Context, p *domain.Prompt, tools Tools, progress func(string)) (*domain.Completion, error)
		CheckGroundedness(ctx context.Context, prompt string, progress func(string)) (*domain.Verdict, int, error)
	}

	Decider interface {
		Model() string
		Decide(ctx context.Context, input string, questions map[string]string) (*domain.Decision, error)
	}

	Knowledge interface {
		Search(ctx context.Context, question, mode string, limit int) ([]domain.Passage, error)
	}

	Cache interface {
		PolicyVersion(ctx context.Context) (string, error)
		CachedAnswer(ctx context.Context, key *domain.CacheKey, traceID string) (*domain.CachedAnswer, error)
		SaveCachedAnswer(ctx context.Context, key *domain.CacheKey, traceID string, answer *domain.CachedAnswer) error
		RemoveCachedAnswer(ctx context.Context, traceID string) error
	}

	Shop interface {
		RequestRefund(ctx context.Context, r *domain.NewRefund, damagedOrWrong bool) (domain.RefundOutput, error)
		DecideRefund(ctx context.Context, customerID string, id int64, status string) (*domain.Refund, error)
		OpenTicket(ctx context.Context, t *domain.NewTicket) (int64, error)
		DecideTicket(ctx context.Context, t *domain.Ticket, staffID, traceID, decision, note string) error
	}

	Store interface {
		Customer(ctx context.Context, id string) (*domain.Customer, error)
		Orders(ctx context.Context, customerID string) ([]domain.Order, error)
		Order(ctx context.Context, customerID string, id int64) (*domain.Order, error)
		PreparedRefund(ctx context.Context, customerID, traceID string) (*domain.Refund, error)
		TicketUpdates(ctx context.Context, customerID, sessionID string) (*domain.TicketUpdates, error)
		ChatHistory(ctx context.Context, customerID, sessionID string, limit int) ([]domain.Message, error)
		SaveMessages(ctx context.Context, customerID, sessionID, traceID string, messages ...domain.Message) error
		SaveFeedback(ctx context.Context, customerID, traceID string, helpful bool) error
	}

	Usage interface {
		RegisterRequest(ctx context.Context, customerID string, perMinute int) (int64, time.Duration, error)
		SaveTokens(ctx context.Context, id int64, tokens int) error
		TokensUsedSince(ctx context.Context, customerID string, since time.Time) (int, error)
	}

	Assessor interface {
		Assess(ctx context.Context, traceID string, a *domain.Assessment) error
	}

	DecisionModel struct {
		Decider
		PassScore float64
		breaker   *circuitbreaker.Breaker
	}

	Options struct {
		Model          Model
		DecisionModels []DecisionModel
		Knowledge      Knowledge
		Cache          Cache
		Shop           Shop
		Store          Store
		Usage          Usage
		Assessor       Assessor

		InjectionBlockScore    float64
		GroundednessBlockScore float64
		RequestsPerMinute      int
		TokensPerDay           int
	}

	Service struct {
		Options
		tracer trace.Tracer
	}
)

var promptVersion = fmt.Sprintf("%.4x", sha256.Sum256([]byte(domain.AgentSystemPrompt+domain.AgentPrompt)))

func New(o *Options) *Service {
	s := &Service{Options: *o, tracer: otel.Tracer("support-agent")}
	for i := range s.DecisionModels {
		s.DecisionModels[i].breaker = circuitbreaker.New(failureLimit, pause, maxPause)
	}
	return s
}
