package telemetry

import (
	"context"
	"fmt"
	"time"

	"github.com/firebase/genkit/go/core/tracing"
	"github.com/firebase/genkit/go/plugins/otelgenai"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func StartTracing(ctx context.Context, mlflowURL, experimentID string) (*sdktrace.TracerProvider, error) {
	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL(mlflowURL+"/v1/traces"),
		otlptracehttp.WithHeaders(map[string]string{"x-mlflow-experiment-id": experimentID}),
	)
	if err != nil {
		return nil, fmt.Errorf("create trace exporter: %w", err)
	}

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(time.Second)),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "support-agent"))),
	)
	otel.SetTracerProvider(provider)
	tracing.SetInstrumentation(otelgenai.New(&otelgenai.Options{
		ContentCapturingMode: otelgenai.SpanOnly,
		EmitToolSpans:        true,
		DisableMetrics:       true,
	}))
	return provider, nil
}
