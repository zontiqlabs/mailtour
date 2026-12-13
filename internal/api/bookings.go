package api

import (
	"context"

	"github.com/zontiqlabs/tourgarden/internal/db"
)

func (s *Server) ListBookings(ctx context.Context, req ListBookingsRequestObject) (ListBookingsResponseObject, error) {
	p := req.Params
	var cursor bookingCursor
	if err := decodeCursor(p.Cursor, &cursor); err != nil {
		return nil, err
	}
	limit := pageLimit(p.Limit)
	params := db.ListBookingsParams{
		TenantID:     tenantFrom(ctx).ID,
		ActivityFrom: p.ActivityFrom,
		ActivityTo:   p.ActivityTo,
		TourID:       p.TourId,
		Platform:     p.Platform,
		Reference:    p.Reference,
		UpdatedSince: p.UpdatedSince,
		RowLimit:     limit + 1,
	}
	if p.Cursor != nil {
		params.AfterTime = &cursor.ActivityTime
		params.AfterID = &cursor.ID
	}
	rows, err := s.store.ListBookings(ctx, params)
	if err != nil {
		return nil, err
	}

	page := ListBookings200JSONResponse{}
	if len(rows) > int(limit) {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		page.NextCursor = encodeCursor(bookingCursor{ActivityTime: last.ActivityTime, ID: last.ID})
	}
	page.Items = mapSlice(rows, toBooking)
	return page, nil
}

func (s *Server) GetBooking(ctx context.Context, req GetBookingRequestObject) (GetBookingResponseObject, error) {
	booking, err := s.store.GetBooking(ctx, db.GetBookingParams{TenantID: tenantFrom(ctx).ID, ID: req.BookingId})
	if db.IsNotFound(err) {
		return nil, notFound("booking")
	}
	if err != nil {
		return nil, err
	}
	return GetBooking200JSONResponse(toBooking(booking)), nil
}

func (s *Server) ListBookingChanges(ctx context.Context, req ListBookingChangesRequestObject) (ListBookingChangesResponseObject, error) {
	tenantID := tenantFrom(ctx).ID
	if _, err := s.store.GetBooking(ctx, db.GetBookingParams{TenantID: tenantID, ID: req.BookingId}); db.IsNotFound(err) {
		return nil, notFound("booking")
	} else if err != nil {
		return nil, err
	}
	rows, err := s.store.ListBookingChanges(ctx, db.ListBookingChangesParams{TenantID: tenantID, BookingID: req.BookingId})
	if err != nil {
		return nil, err
	}
	items := make([]BookingChange, len(rows))
	for i, row := range rows {
		if items[i], err = toBookingChange(row); err != nil {
			return nil, err
		}
	}
	return ListBookingChanges200JSONResponse{Items: items}, nil
}
