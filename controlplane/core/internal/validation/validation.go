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
	w := &walker{}
	w.message(msg.ProtoReflect())
	if w.tooDeep {
		return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", &errdetails.BadRequest{
			FieldViolations: []*errdetails.BadRequest_FieldViolation{{
				Description: "must not nest messages deeper than " + strconv.Itoa(maxDepth) + " levels",
				Reason:      depthRule,
			}},
		})
	}
	if w.found != nil {
		return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", &errdetails.BadRequest{
			FieldViolations: []*errdetails.BadRequest_FieldViolation{w.found},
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

// maxDepth is the deepest nesting of messages that a request may have, counting
// the request itself, and the Struct, Value, and ListValue levels of a
// google.protobuf.Struct (D-942).
const maxDepth = 32

const depthRule = "message.max_depth"

// walker looks for a NUL character and for nesting beyond maxDepth in one pass.
// It keeps the path as a stack of segments and joins them only for a hit, so the
// cost of a walk stays linear in the size of the message.
type walker struct {
	segments []string
	depth    int
	found    *errdetails.BadRequest_FieldViolation
	tooDeep  bool
}

func (w *walker) done() bool { return w.found != nil || w.tooDeep }

// message walks every field, so map keys and the strings of a
// google.protobuf.Struct are covered too. The path names the field and never
// carries a key or a value, because either may be what the caller must not see
// echoed (D-931).
func (w *walker) message(m protoreflect.Message) {
	w.depth++
	defer func() { w.depth-- }()
	if w.depth > maxDepth {
		w.tooDeep = true
		return
	}
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		w.segments = append(w.segments, string(fd.Name()))
		w.field(fd, v)
		w.segments = w.segments[:len(w.segments)-1]
		return !w.done()
	})
}

// hit records a NUL violation, with the path of the segments plus suffix.
func (w *walker) hit(suffix string) {
	w.found = nulViolation(strings.Join(w.segments, ".") + suffix)
}

func (w *walker) field(fd protoreflect.FieldDescriptor, v protoreflect.Value) {
	switch {
	case fd.IsMap():
		v.Map().Range(func(k protoreflect.MapKey, mv protoreflect.Value) bool {
			if fd.MapKey().Kind() == protoreflect.StringKind && hasNUL(k.String()) {
				w.hit("[key]")
				return false
			}
			w.value(fd.MapValue(), mv, "[]")
			return !w.done()
		})
	case fd.IsList():
		l := v.List()
		for i := 0; i < l.Len() && !w.done(); i++ {
			w.value(fd, l.Get(i), "["+strconv.Itoa(i)+"]")
		}
	default:
		w.value(fd, v, "")
	}
}

// value checks one value. The index suffix is built per element, which is
// constant work, and only a hit puts it into a path.
func (w *walker) value(fd protoreflect.FieldDescriptor, v protoreflect.Value, suffix string) {
	switch fd.Kind() {
	case protoreflect.StringKind:
		if hasNUL(v.String()) {
			w.hit(suffix)
		}
	case protoreflect.MessageKind, protoreflect.GroupKind:
		if suffix != "" {
			last := len(w.segments) - 1
			orig := w.segments[last]
			w.segments[last] = orig + suffix
			defer func() { w.segments[last] = orig }()
		}
		w.message(v.Message())
	}
}

func hasNUL(s string) bool { return strings.IndexByte(s, 0) >= 0 }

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
