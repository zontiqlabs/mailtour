package api

import (
	"context"
	"net/mail"
	"strings"

	"github.com/google/uuid"

	"github.com/zontiqlabs/tourgarden/internal/db"
)

const allowedSenderKey = "allowed_senders_tenant_email_key"

func (s *Server) ListAllowedSenders(ctx context.Context, _ ListAllowedSendersRequestObject) (ListAllowedSendersResponseObject, error) {
	senders, err := s.store.ListAllowedSenders(ctx, tenantFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	return ListAllowedSenders200JSONResponse{Items: mapSlice(senders, toAllowedSender)}, nil
}

func (s *Server) CreateAllowedSender(ctx context.Context, req CreateAllowedSenderRequestObject) (CreateAllowedSenderResponseObject, error) {
	email := strings.TrimSpace(req.Body.Email)
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email {
		return nil, badRequest("body: email: must be a mailbox address such as jane@example.com")
	}
	local, _, _ := strings.Cut(email, "@")
	if strings.Contains(local, "+") {
		return nil, badRequest("body: email: must not contain a + part: forwarded emails are matched without it")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	sender, err := s.store.CreateAllowedSender(ctx, db.CreateAllowedSenderParams{
		ID: id, TenantID: tenantFrom(ctx).ID, Email: strings.ToLower(email),
	})
	if db.IsUniqueViolation(err, allowedSenderKey) {
		return nil, conflict("This sender is already allowed.")
	}
	if err != nil {
		return nil, err
	}
	return CreateAllowedSender201JSONResponse(toAllowedSender(sender)), nil
}

func (s *Server) DeleteAllowedSender(ctx context.Context, req DeleteAllowedSenderRequestObject) (DeleteAllowedSenderResponseObject, error) {
	n, err := s.store.DeleteAllowedSender(ctx, db.DeleteAllowedSenderParams{TenantID: tenantFrom(ctx).ID, ID: req.AllowedSenderId})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, notFound("allowed sender")
	}
	return DeleteAllowedSender204Response{}, nil
}
