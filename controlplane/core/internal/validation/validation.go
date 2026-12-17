// Package validation runs the buf.validate rules of the schema on each request (D-540).
package validation

import (
	"context"
	"errors"
	"fmt"
	"io"

	"buf.build/go/protovalidate"
	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
)

const errorDomain = "konfidence.cloud"

// Interceptor refuses a request that breaks a rule before the next step runs.
// A call with one request message is read and checked up front, so invalid
// input wins over a later access failure (public API §3). A call with a
// request stream is checked message by message.
func Interceptor(next connect.ServerFunc) connect.ServerFunc {
	return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
		desc, ok := spec.Schema.(protoreflect.MethodDescriptor)
		if ok && (spec.StreamType == connect.StreamTypeUnary || spec.StreamType == connect.StreamTypeServer) {
			req := dynamicpb.NewMessage(desc.Input())
			if err := stream.Receive(req); err != nil {
				return err
			}
			if err := validate(req); err != nil {
				return err
			}
			return next(ctx, spec, &replay{ServerStream: stream, msg: req})
		}
		return next(ctx, spec, &checked{ServerStream: stream})
	}
}

// replay hands the request that validation already read to the handler.
type replay struct {
	connect.ServerStream
	msg  proto.Message
	done bool
}

func (r *replay) Receive(msg any) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dst, ok := msg.(proto.Message)
	if !ok {
		return connect.NewError(connect.CodeInternal, "request is not a protobuf message")
	}
	raw, err := proto.Marshal(r.msg)
	if err != nil {
		return connect.NewError(connect.CodeInternal, "replay request").WithCause(err)
	}
	if err := proto.Unmarshal(raw, dst); err != nil {
		return connect.NewError(connect.CodeInternal, "replay request").WithCause(err)
	}
	return nil
}

// checked validates each message of a request stream as the handler reads it.
type checked struct{ connect.ServerStream }

func (c *checked) Receive(msg any) error {
	if err := c.ServerStream.Receive(msg); err != nil {
		return err
	}
	if m, ok := msg.(proto.Message); ok {
		return validate(m)
	}
	return nil
}

func validate(msg proto.Message) error {
	err := protovalidate.Validate(msg)
	if err == nil {
		return nil
	}
	var verr *protovalidate.ValidationError
	if !errors.As(err, &verr) {
		return connect.NewError(connect.CodeInternal, "validate request").WithCause(err)
	}
	bad := &errdetails.BadRequest{}
	for _, v := range verr.Violations {
		bad.FieldViolations = append(bad.FieldViolations, &errdetails.BadRequest_FieldViolation{
			Field:       protovalidate.FieldPathString(v.Proto.GetField()),
			Description: v.Proto.GetMessage(),
			Reason:      v.Proto.GetRuleId(),
		})
	}
	out := connect.NewError(connect.CodeInvalidArgument, "request is invalid")
	for _, d := range []proto.Message{
		&errdetails.ErrorInfo{Domain: errorDomain, Reason: apiv1alpha1.ApiErrorReason_INVALID_REQUEST.String()},
		bad,
	} {
		detail, derr := connectproto.NewErrorDetail(d)
		if derr != nil {
			return fmt.Errorf("pack error detail: %w", derr)
		}
		out = out.WithDetail(detail)
	}
	return out
}
