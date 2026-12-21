package grpc

import (
	"context"

	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) GetNotifications(ctx context.Context, in *gen.GetNotificationsRequest) (*gen.NotificationPage, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	page, err := h.uc.GetNotifications(ctx, userID, in.GetLimit(), in.GetCursor())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	result := &gen.NotificationPage{Items: make([]*gen.Notification, 0, len(page.Items)), UnreadCount: page.UnreadCount, NextCursor: page.NextCursor}
	for _, item := range page.Items {
		result.Items = append(result.Items, &gen.Notification{Id: item.ID.String(), Type: item.Type, ActorLogin: item.ActorLogin, NoteId: item.NoteID.String(), NoteTitle: item.NoteTitle, NoteAvailable: item.NoteAvailable, CreatedAt: grpcconv.TimeToProto(item.CreatedAt), ReadAt: grpcconv.OptionalTimeToProto(item.ReadAt)})
	}
	return result, nil
}

func (h *Handler) ReadNotification(ctx context.Context, in *gen.ReadNotificationRequest) (*emptypb.Empty, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	id, err := grpcconv.ParseUUID(in.GetNotificationId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	if err := h.uc.ReadNotification(ctx, userID, id); err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) DeleteNotification(ctx context.Context, in *gen.DeleteNotificationRequest) (*emptypb.Empty, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	id, err := grpcconv.ParseUUID(in.GetNotificationId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	if err := h.uc.DeleteNotification(ctx, userID, id); err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	return &emptypb.Empty{}, nil
}
