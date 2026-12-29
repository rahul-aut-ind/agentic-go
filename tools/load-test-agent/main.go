package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/llm"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/pdf"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/postgres"
	"github.com/rahul-aut-ind/genkit-go/internal/app/knowledgebase"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/logger"
	"github.com/rahul-aut-ind/genkit-go/tools/internal/demodata"
)

const (
	database      = "shop_load"
	experiment    = "support-agent-load"
	address       = "127.0.0.1:8099"
	orderQuestion = "Which of my orders"
	noLimit       = "1000000000"
)

var client = &http.Client{Timeout: time.Minute, Transport: &http.Transport{MaxIdleConnsPerHost: 200}}

type result struct {
	seconds float64
	problem string
}

func main() {
	customers := flag.String("customers", "1,5,20,50", "customers chatting at the same time, one step after the other")
	duration := flag.Duration("step-duration", 10*time.Second, "length of each step")
	flag.Parse()
	log := logger.New()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, *customers, *duration)
	stop()
	if err != nil {
		log.Fatalf("load test: %v", err)
	}
}

func run(ctx context.Context, users string, duration time.Duration) error {
	var steps []int
	for _, text := range strings.Split(users, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || n < 1 {
			return fmt.Errorf("invalid number of customers %q", text)
		}
		steps = append(steps, n)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	gemini := &http.Server{Handler: simulatedGemini(), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = gemini.Serve(listener) }()
	defer func() { _ = gemini.Close() }()

	cfg.GeminiURL, cfg.FallbackEmbeddingModel = "http://"+listener.Addr().String(), ""
	drop, err := createDatabase(ctx, cfg)
	if err != nil {
		return err
	}
	defer drop()

	stop, err := startAgent(ctx, cfg)
	if err != nil {
		return err
	}
	defer stop()

	fmt.Printf("%9s %9s %9s %9s %9s %9s\n", "customers", "answers", "per sec", "p50", "p95", "failed")
	for _, n := range steps {
		if err := runStep(ctx, n, duration); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func createDatabase(ctx context.Context, cfg *config.Config) (func(), error) {
	db, err := pgx.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	drop := func() {
		_, _ = db.Exec(context.Background(), `DROP DATABASE IF EXISTS `+database+` WITH (FORCE)`)
		_ = db.Close(context.Background())
	}
	if _, err = db.Exec(ctx, `CREATE DATABASE `+database); err != nil {
		_ = db.Close(ctx)
		return nil, fmt.Errorf("create database %s, is another load test running? %w", database, err)
	}
	address, err := url.Parse(cfg.DatabaseURL)
	if err != nil {
		drop()
		return nil, err
	}
	address.Path = "/" + database
	cfg.DatabaseURL = address.String()
	if err := fillDatabase(ctx, cfg); err != nil {
		drop()
		return nil, err
	}
	return drop, nil
}

func fillDatabase(ctx context.Context, cfg *config.Config) error {
	db, err := pgx.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `CREATE EXTENSION vector`)
	err = errors.Join(err, db.Close(ctx))
	if err != nil {
		return err
	}
	store, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer store.Close()
	err = demodata.Reset(ctx, store)
	if err != nil {
		return err
	}
	files, err := pdf.ReadDir("knowledge-base")
	if err != nil {
		return err
	}
	reader, err := pdf.NewReader()
	if err != nil {
		return err
	}
	defer reader.Close()
	_, _, err = knowledgebase.New(store, llm.EmbeddingModels(cfg)...).IndexDocuments(ctx, reader, files)
	return err
}

func startAgent(ctx context.Context, cfg *config.Config) (func(), error) {
	dir, err := os.MkdirTemp("", "load-test-agent")
	if err != nil {
		return nil, err
	}
	binary := filepath.Join(dir, "support-agent")
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/support-agent").CombinedOutput(); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("build agent: %w: %s", err, out)
	}
	agent := exec.Command(binary)
	agent.Env = append(os.Environ(),
		"SUPPORT_AGENT_ADDR="+address, "DATABASE_URL="+cfg.DatabaseURL, "MLFLOW_EXPERIMENT="+experiment, "GEMINI_BASE_URL="+cfg.GeminiURL,
		"GEMINI_API_KEY=simulated", "PRIMARY_MODEL=googleai/gemini-3.1-flash-lite", "FALLBACK_MODEL=", "PRIMARY_DECISION_MODEL=simulated", "FALLBACK_DECISION_MODEL=", "FALLBACK_EMBEDDING_MODEL=", "OLLAMA_BACKUP_ENABLED=false", "EVALUATION_JUDGE_MODEL=@cf/unused",
		"GEMINI_REQUESTS_PER_MINUTE=1000000", "USER_REQUESTS_PER_MINUTE="+noLimit, "USER_TOKENS_PER_DAY="+noLimit,
	)
	if err := agent.Start(); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("start agent: %w", err)
	}
	stop := func() {
		_ = agent.Process.Signal(os.Interrupt)
		_ = agent.Wait()
		_ = os.RemoveAll(dir)
	}
	for range 40 {
		resp, err := client.Get("http://" + address + "/health")
		if err == nil {
			_ = resp.Body.Close()
			return stop, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	stop()
	return nil, errors.New("the agent did not start")
}

func runStep(ctx context.Context, users int, duration time.Duration) error {
	names := []string{"ananya", "jonas", "mia"}
	var mu sync.Mutex
	var results []result
	var group sync.WaitGroup
	start := time.Now()
	for user := range users {
		var login struct {
			Token string `json:"token"`
		}
		if err := send(ctx, "/login", "", map[string]string{"customer_id": names[user%len(names)]}, &login); err != nil {
			return fmt.Errorf("log in: %w", err)
		}
		group.Go(func() {
			for i := 0; time.Since(start) < duration && ctx.Err() == nil; i++ {
				r := chat(ctx, login.Token, message(users, user, i))
				mu.Lock()
				results = append(results, r)
				mu.Unlock()
			}
		})
	}
	group.Wait()
	printResults(users, results, time.Since(start))
	return nil
}

func message(users, user, i int) string {
	switch i % 5 {
	case 0:
		return "hi"
	case 1:
		return "Show my orders"
	case 2:
		return fmt.Sprintf("%s was the cheapest? Question %d of customer %d in group %d", orderQuestion, i, user, users)
	}
	return fmt.Sprintf("How long does delivery take? Question %d of customer %d in group %d", i, user, users)
}

func chat(ctx context.Context, token, text string) result {
	var out struct {
		Model   string `json:"model"`
		Blocked string `json:"blocked"`
	}
	start := time.Now()
	err := send(ctx, "/chat", token, map[string]string{"message": text}, &out)
	r := result{seconds: time.Since(start).Seconds()}
	switch {
	case err != nil:
		r.problem = err.Error()
	case domain.IsBackupModel(out.Model):
		r.problem = "answered by the backup model"
	case out.Blocked != "":
		r.problem = "blocked: " + out.Blocked
	}
	return r
}

func send(ctx context.Context, path, token string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+address+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return errors.New(resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func printResults(users int, results []result, took time.Duration) {
	if len(results) == 0 {
		return
	}
	seconds := make([]float64, len(results))
	problems := map[string]int{}
	failed := 0
	for i, r := range results {
		seconds[i] = r.seconds
		if r.problem != "" {
			failed++
			problems[r.problem]++
		}
	}
	slices.Sort(seconds)
	at := func(p float64) float64 { return seconds[int(math.Ceil(p*float64(len(seconds))))-1] }
	fmt.Printf("%9d %9d %9.1f %8.2fs %8.2fs %9d\n", users, len(results), float64(len(results))/took.Seconds(), at(0.5), at(0.95), failed)
	for problem, n := range problems {
		fmt.Printf("          %d x %s\n", n, problem)
	}
}
