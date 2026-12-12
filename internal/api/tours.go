package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/zontiqlabs/tourgarden/internal/db"
)

const (
	tourNameKey       = "tours_tenant_name_key"
	bookingTourFKName = "bookings_tour_id_fkey"
)

func (s *Server) ListTours(ctx context.Context, _ ListToursRequestObject) (ListToursResponseObject, error) {
	tours, err := s.store.ListTours(ctx, tenantFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	return ListTours200JSONResponse{Items: mapSlice(tours, toTour)}, nil
}

func (s *Server) CreateTour(ctx context.Context, req CreateTourRequestObject) (CreateTourResponseObject, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	tour, err := s.store.CreateTour(ctx, db.CreateTourParams{ID: id, TenantID: tenantFrom(ctx).ID, Name: req.Body.Name})
	if db.IsUniqueViolation(err, tourNameKey) {
		return nil, conflict("A tour with this name already exists.")
	}
	if err != nil {
		return nil, err
	}
	return CreateTour201JSONResponse(toTour(tour)), nil
}

func (s *Server) GetTour(ctx context.Context, req GetTourRequestObject) (GetTourResponseObject, error) {
	tour, err := s.store.GetTour(ctx, db.GetTourParams{TenantID: tenantFrom(ctx).ID, ID: req.TourId})
	if db.IsNotFound(err) {
		return nil, notFound("tour")
	}
	if err != nil {
		return nil, err
	}
	return GetTour200JSONResponse(toTour(tour)), nil
}

func (s *Server) UpdateTour(ctx context.Context, req UpdateTourRequestObject) (UpdateTourResponseObject, error) {
	tenantID := tenantFrom(ctx).ID
	if req.Body.Name == nil {
		return s.unchangedTour(ctx, tenantID, req.TourId)
	}
	if *req.Body.Name == "" {
		return nil, badRequest("body: name: must not be empty")
	}
	tour, err := s.store.UpdateTour(ctx, db.UpdateTourParams{TenantID: tenantID, ID: req.TourId, Name: *req.Body.Name})
	if db.IsNotFound(err) {
		return nil, notFound("tour")
	}
	if db.IsUniqueViolation(err, tourNameKey) {
		return nil, conflict("A tour with this name already exists.")
	}
	if err != nil {
		return nil, err
	}
	return UpdateTour200JSONResponse(toTour(tour)), nil
}

// unchangedTour answers an empty patch: nothing changes, the tour is returned.
func (s *Server) unchangedTour(ctx context.Context, tenantID, id uuid.UUID) (UpdateTourResponseObject, error) {
	tour, err := s.store.GetTour(ctx, db.GetTourParams{TenantID: tenantID, ID: id})
	if db.IsNotFound(err) {
		return nil, notFound("tour")
	}
	if err != nil {
		return nil, err
	}
	return UpdateTour200JSONResponse(toTour(tour)), nil
}

func (s *Server) DeleteTour(ctx context.Context, req DeleteTourRequestObject) (DeleteTourResponseObject, error) {
	n, err := s.store.DeleteTour(ctx, db.DeleteTourParams{TenantID: tenantFrom(ctx).ID, ID: req.TourId})
	if db.IsForeignKeyViolation(err, bookingTourFKName) {
		return nil, conflict("Bookings refer to this tour.")
	}
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, notFound("tour")
	}
	return DeleteTour204Response{}, nil
}
