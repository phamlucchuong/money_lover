package telegram

import (
	"context"
	"log/slog"
	"time"
)

// Poll runs the long-polling loop until ctx is done. It is a no-op when
// the bot is disabled. Transient failures back off briefly; a poison
// update is skipped by advancing the offset before processing.
func Poll(ctx context.Context, client BotClient, svc Service, log *slog.Logger) error {
	id, username, err := client.GetMe(ctx)
	if err != nil {
		return err
	}
	log.Info("telegram polling started", slog.Int64("bot_id", id), slog.String("username", username))

	var offset int64
	for {
		select {
		case <-ctx.Done():
			log.Info("telegram polling stopped")
			return nil
		default:
		}

		updates, err := client.GetUpdates(ctx, offset, 30)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Error("telegram getUpdates failed", slog.String("error", err.Error()))
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(3 * time.Second):
				continue
			}
		}

		for _, update := range updates {
			offset = update.UpdateID + 1
			if err := svc.HandleUpdate(ctx, client, update); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				log.Error("telegram handle update failed", slog.Int64("update_id", update.UpdateID), slog.String("error", err.Error()))
			}
		}
	}
}
