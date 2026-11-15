package portfolio

import (
	"context"
	"log/slog"
	"manager/internal/faults"
	"time"

	"github.com/Aditya-0011/common/contracts/go/manager"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (ps *portfolioServer) GetMessages(ctx context.Context, req *manager.SimpleRequest) (*manager.GetMessagesResponse, error) {
	query := `select id, name, email, messages, createdAt, updatedAt from portfolio.message where userId = $1 order by updatedAt desc, id desc`

	rows, err := ps.pool.Query(ctx, query, req.GetUserId())
	if err != nil {
		slog.LogAttrs(ctx, slog.LevelError, "error querying database",
			slog.Int("userId", int(req.GetUserId())),
			slog.String("error", err.Error()),
		)
		return nil, faults.ErrInternal
	}
	defer rows.Close()

	resMessages := make([]*manager.Message, 0, 16)

	for rows.Next() {
		var (
			id        string
			name      string
			email     string
			messages  []string
			createdAt time.Time
			updatedAt time.Time
		)
		err := rows.Scan(&id, &name, &email, &messages, &createdAt, &updatedAt)
		if err != nil {
			slog.LogAttrs(ctx, slog.LevelError, "error scanning rows",
				slog.Int("userId", int(req.GetUserId())),
				slog.String("error", err.Error()),
			)
			return nil, faults.ErrInternal
		}

		resMessages = append(resMessages, &manager.Message{
			Id:        id,
			Name:      name,
			Email:     email,
			Message:   messages,
			CreatedAt: timestamppb.New(createdAt),
			UpdatedAt: timestamppb.New(updatedAt),
		})
	}

	if err := rows.Err(); err != nil {
		slog.LogAttrs(ctx, slog.LevelError, "error iterating rows",
			slog.Int("userId", int(req.GetUserId())),
			slog.String("error", err.Error()),
		)
		return nil, faults.ErrInternal
	}

	return &manager.GetMessagesResponse{
		Messages: resMessages,
	}, nil
}

func (ps *portfolioServer) AddMessage(ctx context.Context, req *manager.AddMessageRequest) (*manager.SimpleResponse, error) {
	query := `select outcode from portfolio.add_message($1, $2, $3, $4)`

	var outcode int16

	err := ps.pool.QueryRow(ctx, query, req.GetUserId(), req.GetName(), req.GetEmail(), req.GetMessage()).Scan(&outcode)
	if err != nil {
		slog.LogAttrs(ctx, slog.LevelError, "error querying database",
			slog.Int("userId", int(req.GetUserId())),
			slog.String("error", err.Error()),
		)
		return nil, faults.ErrInternalCreate
	}

	switch outcode {
	case -1:
		return &manager.SimpleResponse{
			Message: "Message added successfully",
		}, nil
	case 0:
		return nil, faults.ErrMessageLimit
	default:
		return nil, faults.ErrInternalCreate
	}

}

func (ps *portfolioServer) DeleteMessage(ctx context.Context, req *manager.DeleteMessageRequest) (*manager.SimpleResponse, error) {
	query := `select outcode from portfolio.delete_messages($1, $2)`

	var outcode int16
	err := ps.pool.QueryRow(ctx, query, req.GetId(), req.GetUserId()).Scan(&outcode)
	if err != nil {
		slog.LogAttrs(ctx, slog.LevelError, "error querying database",
			slog.String("messageId", req.GetId()),
			slog.Int("userId", int(req.GetUserId())),
			slog.String("error", err.Error()),
		)
		return nil, faults.ErrInternalDelete
	}

	switch outcode {
	case -1:
		return &manager.SimpleResponse{
			Message: "Message deleted successfully",
		}, nil
	case 1:
		return nil, faults.ErrMessageNotFound
	default:
		return nil, faults.ErrInternalDelete
	}
}
