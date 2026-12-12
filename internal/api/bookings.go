package api

import (
	"context"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/zontiqlabs/tourgarden/internal/db"
)

const fromEmailConflict = "The booking was made from emails: only further emails can change it."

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

func ticketTotal(adults, children, infants, seniors int32) int64 {
	return int64(adults) + int64(children) + int64(infants) + int64(seniors)
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func (s *Server) CreateBooking(ctx context.Context, req CreateBookingRequestObject) (CreateBookingResponseObject, error) {
	tenantID := tenantFrom(ctx).ID
	b := req.Body
	t := b.Tickets
	adults, children, infants, seniors := deref(t.Adults), deref(t.Children), deref(t.Infants), deref(t.Seniors)
	if ticketTotal(adults, children, infants, seniors) < 1 {
		return nil, badRequest("body: tickets: at least one ticket is required")
	}
	if err := s.checkTourExists(ctx, s.store.Queries, tenantID, b.TourId); err != nil {
		return nil, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	params := db.CreateBookingParams{
		ID:            id,
		TenantID:      tenantID,
		TourID:        b.TourId,
		Status:        string(Active),
		ActivityTime:  b.ActivityTime,
		Adults:        adults,
		Children:      children,
		Infants:       infants,
		Seniors:       seniors,
		PickupAddress: b.PickupAddress,
	}
	if c := b.Customer; c != nil {
		params.CustomerName, params.CustomerPhone, params.CustomerEmail = c.Name, c.Phone, c.Email
	}
	booking, err := s.store.CreateBooking(ctx, params)
	if db.IsForeignKeyViolation(err, bookingTourFKName) {
		// The tour was deleted after the check.
		return nil, badRequest("body: tourId: the tour does not exist")
	}
	if err != nil {
		return nil, err
	}
	return CreateBooking201JSONResponse(toBooking(booking)), nil
}

func (s *Server) checkTourExists(ctx context.Context, q *db.Queries, tenantID, tourID uuid.UUID) error {
	ok, err := q.TourExists(ctx, db.TourExistsParams{TenantID: tenantID, ID: tourID})
	if err != nil {
		return err
	}
	if !ok {
		return badRequest("body: tourId: the tour does not exist")
	}
	return nil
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

func (s *Server) UpdateBooking(ctx context.Context, req UpdateBookingRequestObject) (UpdateBookingResponseObject, error) {
	tenantID := tenantFrom(ctx).ID
	patch := req.Body

	var updated db.Booking
	err := s.store.WithTx(ctx, func(q *db.Queries) error {
		b, err := q.GetBookingForUpdate(ctx, db.GetBookingForUpdateParams{TenantID: tenantID, ID: req.BookingId})
		if db.IsNotFound(err) {
			return notFound("booking")
		}
		if err != nil {
			return err
		}
		if b.SourcePlatform != nil {
			return conflict(fromEmailConflict)
		}

		params := db.UpdateBookingParams{
			TenantID:      tenantID,
			ID:            b.ID,
			TourID:        b.TourID,
			Status:        b.Status,
			ActivityTime:  b.ActivityTime,
			Adults:        b.Adults,
			Children:      b.Children,
			Infants:       b.Infants,
			Seniors:       b.Seniors,
			CustomerName:  b.CustomerName,
			CustomerPhone: b.CustomerPhone,
			CustomerEmail: b.CustomerEmail,
			PickupAddress: b.PickupAddress,
		}
		if patch.TourId != nil && *patch.TourId != b.TourID {
			if err := s.checkTourExists(ctx, q, tenantID, *patch.TourId); err != nil {
				return err
			}
			params.TourID = *patch.TourId
		}
		if patch.Status != nil {
			params.Status = string(*patch.Status)
		}
		if patch.ActivityTime != nil {
			params.ActivityTime = *patch.ActivityTime
		}
		if t := patch.Tickets; t != nil {
			mergeInt(&params.Adults, t.Adults)
			mergeInt(&params.Children, t.Children)
			mergeInt(&params.Infants, t.Infants)
			mergeInt(&params.Seniors, t.Seniors)
			if ticketTotal(params.Adults, params.Children, params.Infants, params.Seniors) < 1 {
				return badRequest("body: tickets: at least one ticket is required")
			}
		}
		if patch.Customer.IsSpecified() {
			if patch.Customer.IsNull() {
				params.CustomerName, params.CustomerPhone, params.CustomerEmail = nil, nil, nil
			} else {
				c := patch.Customer.MustGet()
				mergeNullable(&params.CustomerName, c.Name)
				mergeNullable(&params.CustomerPhone, c.Phone)
				mergeNullable(&params.CustomerEmail, c.Email)
			}
		}
		mergeNullable(&params.PickupAddress, patch.PickupAddress)

		updated, err = q.UpdateBooking(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	return UpdateBooking200JSONResponse(toBooking(updated)), nil
}

func mergeInt(dst *int32, v *int32) {
	if v != nil {
		*dst = *v
	}
}

// mergeNullable applies a JSON Merge Patch field: absent keeps the value, null clears it, a value sets it.
func mergeNullable(dst **string, v nullable.Nullable[string]) {
	switch {
	case !v.IsSpecified():
	case v.IsNull():
		*dst = nil
	default:
		s := v.MustGet()
		*dst = &s
	}
}

func (s *Server) DeleteBooking(ctx context.Context, req DeleteBookingRequestObject) (DeleteBookingResponseObject, error) {
	tenantID := tenantFrom(ctx).ID
	err := s.store.WithTx(ctx, func(q *db.Queries) error {
		b, err := q.GetBookingForUpdate(ctx, db.GetBookingForUpdateParams{TenantID: tenantID, ID: req.BookingId})
		if db.IsNotFound(err) {
			return notFound("booking")
		}
		if err != nil {
			return err
		}
		if b.SourcePlatform != nil {
			return conflict(fromEmailConflict)
		}
		_, err = q.DeleteBooking(ctx, db.DeleteBookingParams{TenantID: tenantID, ID: b.ID})
		return err
	})
	if err != nil {
		return nil, err
	}
	return DeleteBooking204Response{}, nil
}
