package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/cuikaipeng/panreel/internal/model"
)

const (
	verifyMaxActive        = 16
	verifyMaxPerDrive      = 4
	verifyDrivePace        = 35 * time.Millisecond
	verifyImmediateFlushes = 12
	verifyFlushInterval    = 60 * time.Millisecond
)

type VerificationProgress struct {
	Found, Checked, Valid, Invalid, Unconfirmed int
	Searching                                   bool
}

type VerifiedUpdate struct {
	Items, All []model.Item
	Checks     map[string]model.Check
	Progress   VerificationProgress
}

func CheckKey(item model.Item) string {
	// A code supplied by a later source must trigger a new check.
	sum := sha256.Sum256([]byte(item.Drive + "\x00" + item.URL + "\x00" + item.Password))
	return hex.EncodeToString(sum[:])
}

func FreshCheck(check model.Check) bool {
	ttl := 5 * time.Minute
	switch check.State {
	case "ok":
		ttl = 10 * time.Minute
	case "uncertain":
		ttl = 30 * time.Second
	}
	return !check.At.IsZero() && time.Since(check.At) >= 0 && time.Since(check.At) < ttl
}

// SearchVerifiedUpdates searches and checks concurrently. One deadline covers
// both stages, and cancellation stops scheduling checks for the old query.
func (c *Client) SearchVerifiedUpdates(ctx context.Context, query string, settings model.Settings, refresh bool, cached map[string]model.Check, emit func(VerifiedUpdate)) error {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(settings.Timeout)*time.Second)
	defer cancel()
	if refresh {
		cached = nil
	}
	return verifyUpdates(ctx, func(ctx context.Context, emit func([]model.Item)) error {
		return c.SearchUpdates(ctx, query, settings, refresh, emit)
	}, c.Check, cached, emit)
}

func itemVerifyScore(item model.Item) int {
	score := 0
	if item.Password != "" {
		score += 3
	}
	if item.Quality != "" {
		score += 2
	}
	if item.Year != "" {
		score++
	}
	if item.Size != "" {
		score++
	}
	return score
}

func verifyUpdates(ctx context.Context, fetch func(context.Context, func([]model.Item)) error, check func(context.Context, model.Item) (model.Check, error), cached map[string]model.Check, emit func(VerifiedUpdate)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type sourceUpdate struct {
		items []model.Item
		done  bool
		err   error
	}
	type checkedItem struct {
		item   model.Item
		result model.Check
	}

	source := make(chan sourceUpdate, 2)
	finished := make(chan checkedItem, verifyMaxActive)
	go func() {
		send := func(update sourceUpdate) {
			select {
			case source <- update:
			case <-ctx.Done():
			}
		}
		err := fetch(ctx, func(items []model.Item) { send(sourceUpdate{items: slices.Clone(items)}) })
		send(sourceUpdate{done: true, err: err})
	}()

	var all []model.Item
	// Per-drive priority queues so every cloud provider runs in parallel
	// instead of one provider monopolizing the head of a FIFO queue.
	queues := map[string][]model.Item{}
	driveOrder := []string{}
	driveCursor := 0
	queuedCount := 0

	enqueue := func(batch []model.Item) {
		if len(batch) == 0 {
			return
		}
		grouped := map[string][]model.Item{}
		for _, item := range batch {
			if _, exists := queues[item.Drive]; !exists {
				driveOrder = append(driveOrder, item.Drive)
			}
			grouped[item.Drive] = append(grouped[item.Drive], item)
		}
		for drive, list := range grouped {
			slices.SortStableFunc(list, func(a, b model.Item) int {
				return itemVerifyScore(b) - itemVerifyScore(a)
			})
			queues[drive] = append(queues[drive], list...)
			queuedCount += len(list)
		}
	}

	checks := map[string]model.Check{}
	scheduled := map[string]bool{}
	current := map[string]string{}
	activeByDrive := map[string]int{}
	nextByDrive := map[string]time.Time{}
	active := 0
	searching, dirty := true, false
	var searchErr error
	var lastEmit time.Time
	validEmitted := 0

	flush := func() {
		if !dirty || ctx.Err() != nil {
			return
		}
		progress := VerificationProgress{Found: len(all), Searching: searching}
		valid := make([]model.Item, 0, len(all))
		for _, item := range all {
			result, ok := checks[CheckKey(item)]
			if !ok {
				continue
			}
			progress.Checked++
			switch result.State {
			case "ok":
				progress.Valid++
				valid = append(valid, item)
			case "bad":
				progress.Invalid++
			default:
				progress.Unconfirmed++
			}
		}
		emit(VerifiedUpdate{Items: valid, All: slices.Clone(all), Checks: maps.Clone(checks), Progress: progress})
		lastEmit, validEmitted, dirty = time.Now(), len(valid), false
	}

	var wakeTimer *time.Timer
	var wakeC <-chan time.Time
	resetWake := func(d time.Duration) {
		if wakeTimer == nil {
			wakeTimer = time.NewTimer(d)
		} else {
			if !wakeTimer.Stop() {
				select {
				case <-wakeTimer.C:
				default:
				}
			}
			wakeTimer.Reset(d)
		}
		wakeC = wakeTimer.C
	}
	stopWake := func() {
		if wakeTimer != nil {
			if !wakeTimer.Stop() {
				select {
				case <-wakeTimer.C:
				default:
				}
			}
		}
		wakeC = nil
	}
	defer stopWake()

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		// Schedule across drives round-robin up to verifyMaxActive (16 total, 4 per drive).
		now := time.Now()
		var earliestPace time.Time
		for active < verifyMaxActive && queuedCount > 0 && len(driveOrder) > 0 {
			launched := false
			for tried := 0; tried < len(driveOrder) && active < verifyMaxActive; tried++ {
				idx := (driveCursor + tried) % len(driveOrder)
				drive := driveOrder[idx]
				q := queues[drive]
				for len(q) > 0 && current[q[0].ID] != CheckKey(q[0]) {
					q = q[1:]
					queuedCount--
				}
				queues[drive] = q
				if len(q) == 0 {
					continue
				}
				if activeByDrive[drive] >= verifyMaxPerDrive {
					continue
				}
				if readyAt := nextByDrive[drive]; now.Before(readyAt) {
					if earliestPace.IsZero() || readyAt.Before(earliestPace) {
						earliestPace = readyAt
					}
					continue
				}
				item := q[0]
				queues[drive] = q[1:]
				queuedCount--
				driveCursor = (idx + 1) % len(driveOrder)
				active++
				activeByDrive[drive]++
				nextByDrive[drive] = now.Add(verifyDrivePace)
				launched = true
				go func(it model.Item) {
					result, err := check(ctx, it)
					if err != nil {
						result = model.Check{State: "uncertain", Summary: "Link check failed. Try again later."}
						if errors.Is(err, context.DeadlineExceeded) {
							result.Summary = "Link check timed out. Try again later."
						}
					}
					if result.State != "ok" && result.State != "bad" && result.State != "locked" && result.State != "unsupported" && result.State != "uncertain" {
						result = model.Check{State: "uncertain"}
					}
					result.At = time.Now()
					select {
					case finished <- checkedItem{it, result}:
					case <-ctx.Done():
					}
				}(item)
				break
			}
			if !launched {
				break
			}
		}

		if !searching && queuedCount == 0 && active == 0 {
			flush()
			return searchErr
		}

		// Compute exact next wake time: either drive pace expiry or dirty flush interval.
		var nextWake time.Duration
		if active < verifyMaxActive && queuedCount > 0 && !earliestPace.IsZero() {
			nextWake = max(time.Millisecond, time.Until(earliestPace))
		}
		if dirty {
			flushWait := verifyFlushInterval - time.Since(lastEmit)
			if flushWait <= 0 {
				flush()
			} else if nextWake == 0 || flushWait < nextWake {
				nextWake = flushWait
			}
		}
		if nextWake > 0 {
			resetWake(nextWake)
		} else {
			stopWake()
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case update := <-source:
			if update.done {
				searching, searchErr = false, update.err
			} else {
				all = MergeItems(all, update.items)
				var fresh []model.Item
				for _, item := range all {
					key := CheckKey(item)
					current[item.ID] = key
					if scheduled[key] {
						continue
					}
					scheduled[key] = true
					if !CanCheck(item.Drive) {
						checks[key] = model.Check{State: "unsupported", At: time.Now()}
					} else if value, ok := cached[key]; ok && FreshCheck(value) {
						checks[key] = value
					} else {
						fresh = append(fresh, item)
					}
				}
				enqueue(fresh)
			}
			dirty = true
			flush()
		case done := <-finished:
			active--
			activeByDrive[done.item.Drive]--
			key := CheckKey(done.item)
			if current[done.item.ID] == key {
				checks[key] = done.result
				dirty = true
				// Stream the first screen of usable links immediately without waiting for batch throttle.
				if done.result.State == "ok" && validEmitted < verifyImmediateFlushes {
					flush()
				}
			}
		case <-wakeC:
			if dirty && time.Since(lastEmit) >= verifyFlushInterval {
				flush()
			}
		}
	}
}
