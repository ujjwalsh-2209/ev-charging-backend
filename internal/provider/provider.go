package provider

import "context"

type StartRequest struct {
	ChargerExternalID string
	ConnectorNumber   int
	IDTag             string
}

type StopRequest struct {
	ChargerExternalID string
	TransactionID     int64
}

type ChargerProvider interface {
	Name() string
	StartSession(ctx context.Context, req StartRequest) error
	StopSession(ctx context.Context, req StopRequest) error
}
