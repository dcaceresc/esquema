package ui

import "context"

// reserveHistory mantiene el orden del historial entre pestañas y acciones.
func (u *UI) reserveHistory() func(context.Context, func() error) error {
	previous := u.historyDone
	done := make(chan struct{})
	u.historyDone = done
	return func(ctx context.Context, work func() error) error {
		defer close(done)
		if previous != nil {
			<-previous
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return work()
	}
}
