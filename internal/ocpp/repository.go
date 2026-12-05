package ocpp

import (
	"context"
	"fmt"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

type MessageRepository struct {
	db database.DBTX
}

func NewMessageRepository(db database.DBTX) *MessageRepository {
	return &MessageRepository{db: db}
}

func (r *MessageRepository) Insert(ctx context.Context, chargerExt, direction, action string, payload []byte) error {
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO ocpp_messages (charger_ext, direction, action, payload)
		VALUES ($1, $2, $3, $4)`,
		chargerExt, direction, action, payload,
	)
	if err != nil {
		return fmt.Errorf("insert ocpp message: %w", err)
	}
	return nil
}
