package agentclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const maxLimitWait = 60

type Client struct {
	url  string
	http *http.Client
}

func New(url string) *Client {
	return &Client{url: url, http: &http.Client{Timeout: time.Minute}}
}

func (c *Client) Customers(ctx context.Context) ([]domain.Customer, error) {
	var customers []domain.Customer
	err := c.do(ctx, http.MethodGet, "/customers", "", nil, &customers)
	return customers, err
}

func (c *Client) Login(ctx context.Context, customerID string) (string, error) {
	var login struct {
		Token string `json:"token"`
	}
	err := c.do(ctx, http.MethodPost, "/login", "", map[string]string{"customer_id": customerID}, &login)
	return login.Token, err
}

func (c *Client) Chat(ctx context.Context, token string, req *domain.ChatRequest) (*domain.ChatResponse, error) {
	resp := &domain.ChatResponse{}
	err := c.do(ctx, http.MethodPost, "/chat", token, req, resp)
	return resp, err
}

func (c *Client) do(ctx context.Context, method, path, token string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call agent, is it running? %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(resp.Body).Decode(out)
	case http.StatusBadGateway:
		return domain.ErrUnavailable
	case http.StatusTooManyRequests:
		seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
		if err != nil || seconds > maxLimitWait {
			return errors.New("the daily limit of this customer is used up, raise USER_TOKENS_PER_DAY or run make reset-demo-data")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(seconds) * time.Second):
			return c.do(ctx, method, path, token, in, out)
		}
	}
	return fmt.Errorf("agent replied %s to %s", resp.Status, path)
}
