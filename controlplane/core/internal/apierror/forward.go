package apierror

import (
	"errors"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
)

// Forward turns the error of an internal call into one for the caller of the
// core. It builds a new error, because Connect turns a remote error into
// internal and drops its reason. An error without a reason becomes internal
// and never shows the code of the callee (login spec §4.1).
func Forward(err error) error {
	var remote *connect.Error
	if !errors.As(err, &remote) || !hasReason(remote) {
		return New(connect.CodeInternal, apiv1alpha1.ApiErrorReason_INTERNAL, "internal error").WithCause(err)
	}
	forwarded := connect.NewError(remote.Code(), remote.Message())
	for _, d := range remote.Details() {
		forwarded = forwarded.WithDetail(d)
	}
	return forwarded.WithCause(err)
}

func hasReason(err *connect.Error) bool {
	for _, d := range err.Details() {
		msg, unmarshalErr := connectproto.UnmarshalErrorDetail(d)
		if unmarshalErr != nil {
			continue
		}
		if info, ok := msg.(*errdetails.ErrorInfo); ok && info.GetReason() != "" {
			return true
		}
	}
	return false
}
