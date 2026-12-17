// ============================================================
// File      : stagger.go
// Proyek    : ContentHub
// Deskripsi : Penjadwalan batch upload berjeda acak (anti-shadowban staggered scheduling)
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

package scheduler

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"
)

// StaggerWindow mendefinisikan rentang jeda antar akun (misal 15-45 menit).
type StaggerWindow struct {
	MinMinutes int
	MaxMinutes int
}

// ScheduledSlot merepresentasikan jadwal tayang satu PlatformVariant setelah diberi jitter.
type ScheduledSlot struct {
	VariantID           string
	ScheduledAt         time.Time
	AppliedDelayMinutes int
}

// PlanStaggeredBatch menyusun jadwal berurutan dengan jeda acak kriptografis antar akun.
func PlanStaggeredBatch(baseTime time.Time, variantIDs []string, window StaggerWindow) ([]ScheduledSlot, error) {
	if len(variantIDs) == 0 {
		return nil, errors.New("scheduler.PlanStaggeredBatch: variantIDs must not be empty")
	}
	if window.MinMinutes < 0 || window.MaxMinutes < window.MinMinutes {
		return nil, fmt.Errorf("scheduler.PlanStaggeredBatch: invalid window [%d, %d]", window.MinMinutes, window.MaxMinutes)
	}

	slots := make([]ScheduledSlot, 0, len(variantIDs))
	cursor := baseTime.UTC()

	for index, variantID := range variantIDs {
		appliedDelay := 0
		if index > 0 {
			jitter, err := randomMinutesBetween(window.MinMinutes, window.MaxMinutes)
			if err != nil {
				return nil, fmt.Errorf("scheduler.PlanStaggeredBatch sample jitter: %w", err)
			}
			appliedDelay = jitter
			cursor = cursor.Add(time.Duration(appliedDelay) * time.Minute)
		}

		slots = append(slots, ScheduledSlot{
			VariantID:           variantID,
			ScheduledAt:         cursor,
			AppliedDelayMinutes: appliedDelay,
		})
	}

	return slots, nil
}

func randomMinutesBetween(minMinutes int, maxMinutes int) (int, error) {
	if minMinutes == maxMinutes {
		return minMinutes, nil
	}
	span := big.NewInt(int64(maxMinutes - minMinutes + 1))
	n, err := rand.Int(rand.Reader, span)
	if err != nil {
		return 0, err
	}
	return minMinutes + int(n.Int64()), nil
}
