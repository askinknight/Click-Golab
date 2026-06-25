package observability

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"
)

func Logger(component string) *slog.Logger {
	return slog.Default().With(slog.String("service.component", component))
}

func TraceAttrs(ctx context.Context) []slog.Attr {
	spanContext := oteltrace.SpanContextFromContext(ctx)
	if !spanContext.IsValid() {
		return nil
	}

	return []slog.Attr{
		slog.String("trace_id", spanContext.TraceID().String()),
		slog.String("span_id", spanContext.SpanID().String()),
	}
}

func StartLogicalServiceSpan(
	ctx context.Context,
	tracer oteltrace.Tracer,
	serviceName string,
	operation string,
	attrs ...attribute.KeyValue,
) (context.Context, oteltrace.Span) {
	baseAttrs := []attribute.KeyValue{
		attribute.String("peer.service", serviceName),
		attribute.String("server.address", serviceName),
		attribute.String("rpc.system", "internal"),
		attribute.String("app.logical_service", serviceName),
	}
	baseAttrs = append(baseAttrs, attrs...)

	return tracer.Start(
		ctx,
		serviceName+"."+operation,
		oteltrace.WithSpanKind(oteltrace.SpanKindClient),
		oteltrace.WithAttributes(baseAttrs...),
	)
}

func RecordSpanError(span oteltrace.Span, err error) {
	if err == nil || span == nil {
		return
	}

	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
}
