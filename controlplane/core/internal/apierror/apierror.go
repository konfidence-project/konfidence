// Package apierror builds the errors that clients of the public API see
// (public API spec §10).
package apierror

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
)

const domain = "konfidence.cloud"

// Reason is a value of a generated reason enum: ApiErrorReason, or the
// <Area>ErrorReason that an area declares for itself.
type Reason interface {
	protoreflect.Enum
	fmt.Stringer
}

// New returns an error that carries an ErrorInfo with the reason, then details.
func New(code connect.Code, reason Reason, message string, details ...proto.Message) *connect.Error {
	err := connect.NewError(code, message)
	info := &errdetails.ErrorInfo{Domain: domain, Reason: reason.String()}
	for _, d := range append([]proto.Message{info}, details...) {
		detail, packErr := connectproto.NewErrorDetail(d)
		if packErr != nil {
			return err.WithCause(packErr)
		}
		err = err.WithDetail(detail)
	}
	return err
}

// HideCauses is the outermost step of the chain. An error that no step named
// is a bug, so the client learns only that, and the log gets the cause (D-596).
func HideCauses(log *slog.Logger) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			err := next(ctx, spec, stream)
			if err == nil {
				return nil
			}
			if named := namedError(ctx, err); named != nil {
				return named
			}
			log.ErrorContext(ctx, "call failed", "procedure", spec.Procedure, "error", err)
			return New(connect.CodeInternal, apiv1alpha1.ApiErrorReason_INTERNAL, "internal error")
		}
	}
}

// namedError returns what a client may see of err, or nil for a bug. It never
// returns a wrapper, because the text around an error can name internals.
func namedError(ctx context.Context, err error) error {
	var connectErr *connect.Error
	if errors.As(err, &connectErr) && connectErr.Code() != connect.CodeInternal && connectErr.Code() != connect.CodeUnknown {
		return connectErr
	}
	// The client left or ran out of time. A timeout of our own is a bug.
	switch ctx.Err() {
	case context.Canceled:
		return connect.NewError(connect.CodeCanceled, "call canceled")
	case context.DeadlineExceeded:
		return connect.NewError(connect.CodeDeadlineExceeded, "deadline exceeded")
	}
	return nil
}
