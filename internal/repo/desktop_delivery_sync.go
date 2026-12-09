package repo

import (
	"fmt"
	"regexp"
)

var deliveryKey = regexp.MustCompile(`^[0-9A-Za-z]{26}$`)

// Project-delivery snapshots are monotonic, retryable and bound to one delivery.
func (r *RunnersRepo) SyncDesktopDelivery(d DesktopDispatch, id, state string, version uint64) (string, error) {
	if d.Engine != "" || !deliveryKey.MatchString(id) || version == 0 {
		return "", ErrDispatchConflict
	}
	next := "running"
	switch state {
	case "draft", "ready", "queued", "running", "blocked", "revision_required", "awaiting_acceptance":
	case "accepted":
		next = "succeeded"
	case "failed", "cancelled", "rolled_back", "archived":
		next = "failed"
	default:
		return "", ErrDispatchConflict
	}
	q := r.DB.Model(&DesktopDispatch{}).Where("id=? AND runner_id=? AND assignee_id=? AND engine='' AND status IN ? AND (delivery_id IS NULL OR delivery_id='' OR delivery_id=?) AND (delivery_version IS NULL OR delivery_version < ?)", d.ID, d.RunnerID, d.AssigneeID, []string{"claimed", "running"}, id, version).Updates(map[string]any{"delivery_id": id, "delivery_version": version, "delivery_state": state, "status": next})
	if q.Error != nil {
		return "", q.Error
	}
	if q.RowsAffected == 1 {
		return next, nil
	}
	current, e := r.DeviceDispatch(d.ID, d.RunnerID, d.AssigneeID)
	if e != nil {
		return "", e
	}
	if current.DeliveryID == id && current.DeliveryState == state && current.DeliveryVersion == version {
		return current.Status, nil
	}
	return "", fmt.Errorf("%w: stale or conflicting delivery snapshot", ErrDispatchConflict)
}
