package api

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/zontiqlabs/mailtour/internal/db"
)

func (s *Server) ListBookings(ctx context.Context, req ListBookingsRequestObject) (ListBookingsResponseObject, error) {
	p := req.Params
	sort := ActivityTime
	if p.Sort != nil {
		sort = *p.Sort
	}
	cursorSort := sort
	if cursorSort == ActivityTime {
		cursorSort = ""
	}
	var cursor bookingCursor
	if err := decodeCursor(p.Cursor, &cursor); err != nil {
		return nil, err
	}
	if p.Cursor != nil && cursor.Sort != cursorSort {
		return nil, badRequest("query parameter \"cursor\": returned for another sort")
	}
	var after *bookingCursor
	if p.Cursor != nil {
		after = &cursor
	}

	limit := pageLimit(p.Limit)
	rows, err := s.listBookings(ctx, sort, p, after, limit+1)
	if err != nil {
		return nil, err
	}

	page := ListBookings200JSONResponse{}
	if len(rows) > int(limit) {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next := bookingCursor{Sort: cursorSort, Time: last.ActivityTime, ID: last.ID}
		switch sort {
		case CreatedAt:
			next.Time = last.CreatedAt
		case UpdatedAt:
			next.Time = last.UpdatedAt
		}
		page.NextCursor = encodeCursor(next)
	}
	page.Items = mapSlice(rows, toBooking)
	return page, nil
}

// listBookings runs the list query for sort, starting after the booking in after when given.
func (s *Server) listBookings(ctx context.Context, sort BookingSort, p ListBookingsParams, after *bookingCursor, rowLimit int32) ([]db.Booking, error) {
	var afterTime *time.Time
	var afterID *uuid.UUID
	if after != nil {
		afterTime, afterID = &after.Time, &after.ID
	}
	tenantID := tenantFrom(ctx).ID
	switch sort {
	case CreatedAt:
		return s.store.ListBookingsByCreated(ctx, db.ListBookingsByCreatedParams{
			TenantID: tenantID, ActivityFrom: p.ActivityFrom, ActivityTo: p.ActivityTo, TourID: p.TourId,
			Platform: p.Platform, Reference: p.Reference, UpdatedSince: p.UpdatedSince,
			BeforeTime: afterTime, BeforeID: afterID, RowLimit: rowLimit,
		})
	case UpdatedAt:
		return s.store.ListBookingsByUpdated(ctx, db.ListBookingsByUpdatedParams{
			TenantID: tenantID, ActivityFrom: p.ActivityFrom, ActivityTo: p.ActivityTo, TourID: p.TourId,
			Platform: p.Platform, Reference: p.Reference, UpdatedSince: p.UpdatedSince,
			BeforeTime: afterTime, BeforeID: afterID, RowLimit: rowLimit,
		})
	default:
		return s.store.ListBookings(ctx, db.ListBookingsParams{
			TenantID: tenantID, ActivityFrom: p.ActivityFrom, ActivityTo: p.ActivityTo, TourID: p.TourId,
			Platform: p.Platform, Reference: p.Reference, UpdatedSince: p.UpdatedSince,
			AfterTime: afterTime, AfterID: afterID, RowLimit: rowLimit,
		})
	}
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
