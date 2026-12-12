package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/zontiqlabs/tourgarden/internal/db"
	"github.com/zontiqlabs/tourgarden/internal/inbound"
)

func (s *Server) ListEmails(ctx context.Context, req ListEmailsRequestObject) (ListEmailsResponseObject, error) {
	var cursor emailCursor
	if err := decodeCursor(req.Params.Cursor, &cursor); err != nil {
		return nil, err
	}
	limit := pageLimit(req.Params.Limit)
	params := db.ListEmailsParams{TenantID: tenantFrom(ctx).ID, RowLimit: limit + 1}
	if req.Params.Cursor != nil {
		params.BeforeID = &cursor.ID
	}
	rows, err := s.store.ListEmails(ctx, params)
	if err != nil {
		return nil, err
	}

	page := ListEmails200JSONResponse{}
	if len(rows) > int(limit) {
		rows = rows[:limit]
		page.NextCursor = encodeCursor(emailCursor{ID: rows[len(rows)-1].ID})
	}
	page.Items = mapSlice(rows, toEmail)
	return page, nil
}

func (s *Server) GetEmail(ctx context.Context, req GetEmailRequestObject) (GetEmailResponseObject, error) {
	email, err := s.store.GetEmail(ctx, db.GetEmailParams{TenantID: tenantFrom(ctx).ID, ID: req.EmailId})
	if db.IsNotFound(err) {
		return nil, notFound("email")
	}
	if err != nil {
		return nil, err
	}
	return GetEmail200JSONResponse(toEmail(email)), nil
}

func (s *Server) DownloadRawEmail(ctx context.Context, req DownloadRawEmailRequestObject) (DownloadRawEmailResponseObject, error) {
	data, err := s.store.GetEmailRaw(ctx, db.GetEmailRawParams{TenantID: tenantFrom(ctx).ID, ID: req.EmailId})
	if db.IsNotFound(err) {
		return nil, notFound("email")
	}
	if err != nil {
		return nil, err
	}
	return DownloadRawEmail200Messagerfc822Response{Body: bytes.NewReader(data), ContentLength: int64(len(data))}, nil
}

func (s *Server) RetryEmail(ctx context.Context, req RetryEmailRequestObject) (RetryEmailResponseObject, error) {
	tenantID := tenantFrom(ctx).ID
	email, err := s.store.RetryEmail(ctx, db.RetryEmailParams{TenantID: tenantID, ID: req.EmailId})
	if db.IsNotFound(err) {
		// Either the email does not exist or it is already pending.
		_, err := s.store.GetEmail(ctx, db.GetEmailParams{TenantID: tenantID, ID: req.EmailId})
		if db.IsNotFound(err) {
			return nil, notFound("email")
		}
		if err != nil {
			return nil, err
		}
		return nil, conflict("The email is already pending.")
	}
	if err != nil {
		return nil, err
	}
	return RetryEmail200JSONResponse(toEmail(email)), nil
}

func (s *Server) ReceiveInboundEmail(ctx context.Context, req ReceiveInboundEmailRequestObject) (ReceiveInboundEmailResponseObject, error) {
	outcome, err := s.inbound.Receive(ctx, req.Params.XEnvelopeTo, req.Params.XEnvelopeFrom, req.Body)
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return nil, &HTTPError{Status: http.StatusRequestEntityTooLarge, Detail: fmt.Sprintf("The email is larger than %d bytes.", maxErr.Limit)}
	}
	if err != nil {
		return nil, err
	}
	switch outcome {
	case inbound.Stored:
		return ReceiveInboundEmail202JSONResponse{Result: Stored}, nil
	case inbound.Duplicate:
		return ReceiveInboundEmail200JSONResponse{Result: Duplicate}, nil
	default:
		return ReceiveInboundEmail200JSONResponse{Result: UnknownRecipient}, nil
	}
}
