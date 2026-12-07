package trip

import (
	"context"

	tripv1 "github.com/sonncat/template/internal/generated/trip/v1"
	"github.com/sonncat/template/internal/grpc/trip/addposition"
	"github.com/sonncat/template/internal/grpc/trip/create"
	"github.com/sonncat/template/internal/grpc/trip/finish"
	"github.com/sonncat/template/internal/grpc/trip/get"
	"github.com/sonncat/template/internal/grpc/trip/listpositions"
)

// Server связывает методы gRPC с обработчиками поездок
type Server struct {
	tripv1.UnimplementedTripServiceServer

	createTrip    *create.Handler
	getTrip       *get.Handler
	finishTrip    *finish.Handler
	addPosition   *addposition.Handler
	listPositions *listpositions.Handler
}

// NewServer создаёт gRPC-обработчик поездок
func NewServer(
	createTrip *create.Handler,
	getTrip *get.Handler,
	finishTrip *finish.Handler,
	addPosition *addposition.Handler,
	listPositions *listpositions.Handler,
) *Server {
	return &Server{
		createTrip:    createTrip,
		getTrip:       getTrip,
		finishTrip:    finishTrip,
		addPosition:   addPosition,
		listPositions: listPositions,
	}
}

func (s *Server) CreateTrip(
	ctx context.Context,
	request *tripv1.CreateTripRequest,
) (*tripv1.Trip, error) {
	return s.createTrip.Handle(ctx, request)
}

func (s *Server) GetTrip(
	ctx context.Context,
	request *tripv1.GetTripRequest,
) (*tripv1.Trip, error) {
	return s.getTrip.Handle(ctx, request)
}

func (s *Server) FinishTrip(
	ctx context.Context,
	request *tripv1.FinishTripRequest,
) (*tripv1.Trip, error) {
	return s.finishTrip.Handle(ctx, request)
}

func (s *Server) AddPosition(
	ctx context.Context,
	request *tripv1.AddPositionRequest,
) (*tripv1.Position, error) {
	return s.addPosition.Handle(ctx, request)
}

func (s *Server) ListPositions(
	ctx context.Context,
	request *tripv1.ListPositionsRequest,
) (*tripv1.ListPositionsResponse, error) {
	return s.listPositions.Handle(ctx, request)
}
