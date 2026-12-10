package repo

import "time"

// DesktopDispatch is a human-assigned inbox item, not a CLI task or a probe lease.
// Repository and engine are logical identifiers, never server-side executable paths.
type DesktopDispatch struct {
	IssueID         string     `gorm:"size:64;index" json:"-"`
	RunnerName      string     `gorm:"size:255" json:"-"`
	ClaimedAt       *time.Time `json:"-"`
	ID              string     `gorm:"primaryKey;size:80" json:"taskId"`
	RunnerID        string     `gorm:"size:64;index" json:"runnerId"`
	ProjectID       string     `gorm:"size:128" json:"projectId"`
	RepositoryID    string     `gorm:"size:128" json:"repositoryId"`
	Engine          string     `gorm:"size:64" json:"-"`
	DeliveryID      string     `gorm:"size:64" json:"deliveryId,omitempty"`
	DeliveryState   string     `gorm:"size:64" json:"deliveryState,omitempty"`
	DeliveryVersion uint64     `json:"deliveryVersion,omitempty"`
	Prompt          string     `gorm:"type:text" json:"prompt"`
	CreatorID       int64      `json:"creatorId"`
	AssigneeID      int64      `json:"assigneeId"`
	Status          string     `gorm:"size:32" json:"status"`
	CreatedAt       time.Time  `json:"createdAt"`
}

func (r *RunnersRepo) CreateDesktopDispatch(d *DesktopDispatch) error { return r.DB.Create(d).Error }
func (r *RunnersRepo) DesktopInbox(runnerID string, owner int64, projects []string, includeRetryableFailed bool) ([]DesktopDispatch, error) {
	items := []DesktopDispatch{}
	if len(projects) == 0 {
		return items, nil
	}
	q := r.DB.Where("engine = '' AND runner_id = ? AND assignee_id = ? AND project_id IN ?", runnerID, owner, projects)
	active := []string{"pending", "claimed", "running"}
	if includeRetryableFailed {
		q = q.Where("(status IN ? OR (status='failed' AND delivery_state='failed' AND delivery_id<>'' AND delivery_version>0))", active)
	} else {
		q = q.Where("status IN ?", active)
	}
	err := q.Order("created_at, id").Find(&items).Error
	if err != nil {
		return nil, err
	}
	offers, err := r.issueOffers(runnerID, owner, projects)
	return append(items, offers...), err
}
