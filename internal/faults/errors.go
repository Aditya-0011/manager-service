package faults

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	ErrInternal              = status.Error(codes.Internal, "Internal server error")
	ErrInternalCreate        = status.Error(codes.Internal, "Error creating resource")
	ErrInternalUpdate        = status.Error(codes.Internal, "Error updating resource")
	ErrInternalDelete        = status.Error(codes.Internal, "Error deleting resource")
	ErrExperienceNotFound    = status.Error(codes.NotFound, "Experience not found")
	ErrProjectNotFound       = status.Error(codes.NotFound, "Project not found")
	ErrTechnologyNotFound    = status.Error(codes.NotFound, "Technology not found")
	ErrMessageNotFound       = status.Error(codes.NotFound, "Message not found")
	ErrExperiencesNotFound   = status.Error(codes.NotFound, "Experiences not found")
	ErrProjectsNotFound      = status.Error(codes.NotFound, "Projects not found")
	ErrTechnologiesNotFound  = status.Error(codes.NotFound, "Technologies not found")
	ErrMessagesNotFound      = status.Error(codes.NotFound, "Messages not found")
	ErrUserNotFound          = status.Error(codes.NotFound, "User not found")
	ErrInvalidReference      = status.Error(codes.InvalidArgument, "One or more referenced technologies, projects or positions do not exist")
	ErrInvalidPositions      = status.Error(codes.InvalidArgument, "At least one position is required and no end date can be before its start date")
	ErrMessageLimit          = status.Error(codes.ResourceExhausted, "You have reached the limit of messages")
	ErrChatModelsUnavailable = status.Error(codes.Unavailable, "Could not check the model list, try again")
	ErrChatModelNotAllowed   = status.Error(codes.InvalidArgument, "This model is not available")
)
