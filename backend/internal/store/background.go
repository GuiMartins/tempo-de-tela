package store

import (
	"context"
	"time"
)

// Domínio de "batida" (segundo plano): o aparelho consulta em pelo menos metade das horas em que
// está na rede, como a telemetria do app da Netflix na TV ou o Slack aberto no computador. Conta
// só com histórico suficiente, pra não confundir o uso dos primeiros dias com batida.
const (
	backgroundWindow      = 7 * 24 * time.Hour
	backgroundMinDevHours = 48
	backgroundMinDomHours = 24
)

type backgroundSet map[int64]map[string]bool

// RefreshBackground recalcula os domínios de segundo plano de cada aparelho (últimos 7 dias).
func (s *Store) RefreshBackground(ctx context.Context, now time.Time) error {
	rows, err := s.DB.QueryContext(ctx, `
		WITH h AS (
			SELECT DISTINCT device_id, domain_id, ts / 3600 AS hr FROM queries WHERE ts >= ? AND status = 0
		),
		dev AS (SELECT device_id, count(DISTINCT hr) AS n FROM h GROUP BY device_id),
		dom AS (SELECT device_id, domain_id, count(*) AS n FROM h GROUP BY device_id, domain_id)
		SELECT dom.device_id, d.name FROM dom
		JOIN dev ON dev.device_id = dom.device_id
		JOIN domains d ON d.id = dom.domain_id
		WHERE dev.n >= ? AND dom.n >= ? AND dom.n * 2 >= dev.n`,
		now.Add(-backgroundWindow).Unix(), backgroundMinDevHours, backgroundMinDomHours)
	if err != nil {
		return err
	}
	defer rows.Close()
	set := backgroundSet{}
	for rows.Next() {
		var dev int64
		var name string
		if err := rows.Scan(&dev, &name); err != nil {
			return err
		}
		if set[dev] == nil {
			set[dev] = map[string]bool{}
		}
		set[dev][name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.background.Store(&set)
	return nil
}

func (s *Store) isBackground(deviceID int64, domain string) bool {
	p := s.background.Load()
	return p != nil && (*p)[deviceID][domain]
}

// RunBackground recalcula os domínios de segundo plano agora e a cada hora.
func (s *Store) RunBackground(ctx context.Context, logErr func(error)) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.RefreshBackground(ctx, time.Now()); err != nil && ctx.Err() == nil {
			logErr(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
