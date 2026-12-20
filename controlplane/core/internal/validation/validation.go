// Package validation runs the buf.validate rules of the schema on each request (D-540).
package validation

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	"buf.build/go/protovalidate"
	connect "connectrpc.com/connect/v2"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/apierror"
)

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
				return unreadable(err)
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
		return unreadable(err)
	}
	if m, ok := msg.(proto.Message); ok {
		return validate(m)
	}
	return nil
}

func validate(msg proto.Message) error {
	if bad := findNUL(msg.ProtoReflect(), ""); bad != nil {
		return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", &errdetails.BadRequest{
			FieldViolations: []*errdetails.BadRequest_FieldViolation{bad},
		})
	}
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
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", bad)
}

const nulRule = "string.no_nul"

// findNUL returns the first violation of "no string holds U+0000" (D-931). It
// walks every field, so map keys and the strings of a google.protobuf.Struct
// are covered too. The path names the field and never carries a key or a
// value, because either may be what the caller must not see echoed.
func findNUL(m protoreflect.Message, path string) *errdetails.BadRequest_FieldViolation {
	var found *errdetails.BadRequest_FieldViolation
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		found = findNULField(fd, v, join(path, string(fd.Name())))
		return found == nil
	})
	return found
}

func findNULField(fd protoreflect.FieldDescriptor, v protoreflect.Value, path string) *errdetails.BadRequest_FieldViolation {
	switch {
	case fd.IsMap():
		var found *errdetails.BadRequest_FieldViolation
		v.Map().Range(func(k protoreflect.MapKey, mv protoreflect.Value) bool {
			if fd.MapKey().Kind() == protoreflect.StringKind && hasNUL(k.String()) {
				found = nulViolation(path + "[key]")
				return false
			}
			found = findNULValue(fd.MapValue(), mv, path+"[]")
			return found == nil
		})
		return found
	case fd.IsList():
		l := v.List()
		for i := 0; i < l.Len(); i++ {
			if f := findNULValue(fd, l.Get(i), path+"["+strconv.Itoa(i)+"]"); f != nil {
				return f
			}
		}
		return nil
	default:
		return findNULValue(fd, v, path)
	}
}

func findNULValue(fd protoreflect.FieldDescriptor, v protoreflect.Value, path string) *errdetails.BadRequest_FieldViolation {
	switch fd.Kind() {
	case protoreflect.StringKind:
		if hasNUL(v.String()) {
			return nulViolation(path)
		}
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return findNUL(v.Message(), path)
	}
	return nil
}

func hasNUL(s string) bool { return strings.IndexByte(s, 0) >= 0 }

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func nulViolation(path string) *errdetails.BadRequest_FieldViolation {
	return &errdetails.BadRequest_FieldViolation{
		Field:       path,
		Description: "must not contain the NUL character",
		Reason:      nulRule,
	}
}

// unreadable names the reason when the transport could not read a message. Any
// other failure is no fault of the request and passes unchanged.
func unreadable(err error) error {
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		return err
	}
	switch connectErr.Code() {
	case connect.CodeInvalidArgument, connect.CodeResourceExhausted:
		return apierror.New(connectErr.Code(), apiv1alpha1.ApiErrorReason_INVALID_REQUEST, connectErr.Message())
	default:
		return err
	}
}
