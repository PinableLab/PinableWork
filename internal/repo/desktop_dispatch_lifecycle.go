package repo

import (
	"errors"
	"gorm.io/gorm"
	"time"
)

// One immutable receipt per phase. Success records execution, not human acceptance.
type DesktopDispatchReceipt struct {
	TaskID    string `gorm:"primaryKey;size:80"`
	Phase     string `gorm:"primaryKey;size:16"`
	Summary   string `gorm:"type:text"`
	CreatedAt time.Time
}

var ErrDispatchConflict = errors.New("invalid desktop dispatch transition")

func (r *RunnersRepo) DeviceDispatch(id, runner string, owner int64) (DesktopDispatch, error) {
	var d DesktopDispatch
	err := r.DB.Where("id = ? AND runner_id = ? AND assignee_id = ?", id, runner, owner).First(&d).Error
	return d, err
}

// AdvanceDesktopDispatch uses a conditional write so only one claim can authorize execution.
// A repeated claim is deliberately not acknowledged as new work.
func (r *RunnersRepo) AdvanceDesktopDispatch(d DesktopDispatch, action, summary string) (string, error) {
	var from, to string
	switch action {
	case "claim":
		from, to = "pending", "claimed"
	case "start":
		from, to = "claimed", "running"
	case "succeed":
		from, to = "running", "succeeded"
	case "fail":
		from, to = "running", "failed"
	default:
		return "", ErrDispatchConflict
	}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		scope := tx.Model(&DesktopDispatch{}).Where("id = ? AND runner_id = ? AND assignee_id = ? AND project_id = ? AND repository_id = ? AND status = ?", d.ID, d.RunnerID, d.AssigneeID, d.ProjectID, d.RepositoryID, from)
		q := scope.Update("status", to)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return ErrDispatchConflict
		}
		return tx.Create(&DesktopDispatchReceipt{TaskID: d.ID, Phase: to, Summary: summary}).Error
	})
	return to, err
}
