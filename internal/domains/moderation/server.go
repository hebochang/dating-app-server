package moderation

import (
	"context"

	pb "github.com/99xiangqin/dating-app-server/gen/dating/moderation/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server is the moderation domain boundary. Business handlers are intentionally unimplemented.
type Server struct {
	pb.UnimplementedModerationServiceServer
}

func (*Server) SubmitReport(context.Context, *pb.SubmitReportRequest) (*pb.SubmitReportResponse, error) {
	return nil, status.Error(codes.Unimplemented, "moderation.SubmitReport is not implemented")
}

func (*Server) Review(context.Context, *pb.ReviewRequest) (*pb.ReviewResponse, error) {
	return nil, status.Error(codes.Unimplemented, "moderation.Review is not implemented")
}
