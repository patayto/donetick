package model

import (
	"time"

	cModel "donetick.com/core/internal/circle/model"
	lModel "donetick.com/core/internal/label/model"
)

type Project struct {
	ID          int             `json:"id" gorm:"primary_key"`
	Name        string          `json:"name" gorm:"column:name;not null"`
	Description *string         `json:"description" gorm:"column:description"`
	Color       *string         `json:"color" gorm:"column:color"`
	Icon        *string         `json:"icon" gorm:"column:icon"`
	CircleID    int             `json:"circleId" gorm:"column:circle_id;index;not null"`
	CreatedBy   int             `json:"created_by" gorm:"column:created_by;not null"`
	CreatedAt   time.Time       `json:"createdAt" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt   *time.Time      `json:"updatedAt,omitempty" gorm:"column:updated_at;autoUpdateTime"`
	IsDefault   bool            `json:"isDefault" gorm:"column:is_default;default:false"`
	DueDate     *time.Time      `json:"dueDate,omitempty" gorm:"column:due_date;index"`
	Priority    int             `json:"priority" gorm:"column:priority;default:0"`
	Points      *int            `json:"points,omitempty" gorm:"column:points"`
	Status      ProjectStatus   `json:"status" gorm:"column:status;default:0"`
	CompletedAt *time.Time      `json:"completedAt,omitempty" gorm:"column:completed_at"`
	CompletedBy *int            `json:"completedBy,omitempty" gorm:"column:completed_by"`
	LabelsV2    *[]lModel.Label `json:"labelsV2,omitempty" gorm:"many2many:project_labels"`
}

type ProjectStatus int8

const (
	ProjectStatusActive    ProjectStatus = 0
	ProjectStatusCompleted ProjectStatus = 1
	ProjectStatusArchived  ProjectStatus = 2
)

type ProjectLabels struct {
	ProjectID int `json:"projectId" gorm:"primaryKey;autoIncrement:false;not null"`
	LabelID   int `json:"labelId" gorm:"primaryKey;autoIncrement:false;not null"`
	UserID    int `json:"userId" gorm:"primaryKey;autoIncrement:false;not null"`
	Label     lModel.Label
}

type ProjectReq struct {
	Name        string             `json:"name" binding:"required"`
	Description *string            `json:"description"`
	Color       *string            `json:"color"`
	Icon        *string            `json:"icon"`
	DueDate     *time.Time         `json:"dueDate"`
	Priority    int                `json:"priority"`
	Points      *int               `json:"points"`
	LabelsV2    *[]lModel.LabelReq `json:"labelsV2" binding:"omitempty,unique=LabelID,dive"`
}

type UpdateProjectReq struct {
	ID int `json:"id" binding:"required"`
	ProjectReq
}

type ProjectProgress struct {
	ProjectID        int `json:"projectId" gorm:"column:project_id"`
	TotalTasks       int `json:"totalTasks" gorm:"column:total_tasks"`
	CompletedTasks   int `json:"completedTasks" gorm:"column:completed_tasks"`
	TotalTaskPoints  int `json:"totalTaskPoints" gorm:"column:total_task_points"`
	EarnedTaskPoints int `json:"earnedTaskPoints" gorm:"column:earned_task_points"`
}

type ProjectDetail struct {
	Project
	Progress *ProjectProgress `json:"progress,omitempty" gorm:"-"`
}

func (p *Project) CanEdit(userID int, circleUsers []*cModel.UserCircleDetail) bool {
	if p.CreatedBy == userID {
		return true
	}
	for _, cu := range circleUsers {
		if cu.UserID == userID && cu.IsManagerOrAdmin() {
			return true
		}
	}
	return false
}

func (p *Project) CanDelete(userID int, circleUsers []*cModel.UserCircleDetail) bool {
	if p.CreatedBy == userID {
		return true
	}
	for _, cu := range circleUsers {
		if cu.UserID == userID && cu.IsManagerOrAdmin() {
			return true
		}
	}
	return false
}

func (p *Project) CanComplete(userID int, circleUsers []*cModel.UserCircleDetail) bool {
	for _, cu := range circleUsers {
		if cu.UserID == userID {
			return true
		}
	}
	return false
}
