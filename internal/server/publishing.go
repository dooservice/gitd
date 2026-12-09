package server

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	gitdv1 "github.com/dooservice/gitd/gen/go/gitd/v1"
	"github.com/dooservice/gitd/internal/audit"
	"github.com/dooservice/gitd/internal/publishing"
)

// publishingHandlers answers PublishingService.
type publishingHandlers struct {
	server *Server
}

func (handlers *publishingHandlers) SetSettings(
	_ context.Context, request *connect.Request[gitdv1.SetSettingsRequest],
) (*connect.Response[gitdv1.SetSettingsResponse], error) {
	set, err := handlers.server.Publishing.Set(request.Msg.GetSettings())
	if err != nil {
		return nil, refuseChange(err)
	}
	handlers.server.recordChange(set.GetUrlPrefix())
	return connect.NewResponse(&gitdv1.SetSettingsResponse{Settings: set}), nil
}

// refuseChange turns why a change to the settings was refused into what the caller reads.
func refuseChange(err error) error {
	switch {
	case errors.Is(err, publishing.ErrInvalid):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, publishing.ErrFromFile):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	default:
		return connect.NewError(connect.CodeInternal, err)
	}
}

// recordChange keeps in the audit log that the settings of prefix were set. The change is
// made by the time it is recorded, so an entry that cannot be written is logged as an
// error, not answered as one.
func (server *Server) recordChange(prefix string) {
	if server.AuditLog == nil {
		return
	}
	entry := &audit.Entry{Change: &audit.Change{Action: audit.SettingsSet, Subject: prefix, URLPrefix: prefix}}
	if err := server.AuditLog.Record(entry); err != nil {
		slog.Error("a change is missing from the audit log", "action", audit.SettingsSet, "subject", prefix, "error", err)
	}
}
