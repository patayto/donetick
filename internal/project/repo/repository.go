package repo

import (
	"context"
	"errors"
	"time"

	config "donetick.com/core/config"
	cModel "donetick.com/core/internal/circle/model"
	pointsModel "donetick.com/core/internal/points"
	pModel "donetick.com/core/internal/project/model"
	"donetick.com/core/logging"
	"gorm.io/gorm"
)

var ErrProjectNotCompletable = errors.New("project is not active")

type ProjectRepository struct {
	db *gorm.DB
}

func NewProjectRepository(db *gorm.DB, cfg *config.Config) *ProjectRepository {
	return &ProjectRepository{db: db}
}

func (r *ProjectRepository) GetCircleProjects(ctx context.Context, circleID int) ([]*pModel.Project, error) {
	var projects []*pModel.Project
	if err := r.db.WithContext(ctx).Preload("LabelsV2").Where("circle_id = ?", circleID).Order("name ASC").Find(&projects).Error; err != nil {
		return nil, err
	}
	return projects, nil
}

func (r *ProjectRepository) GetProjectByID(ctx context.Context, projectID int, circleID int) (*pModel.Project, error) {
	var project pModel.Project
	if err := r.db.WithContext(ctx).Preload("LabelsV2").Where("id = ? AND circle_id = ?", projectID, circleID).First(&project).Error; err != nil {
		return nil, err
	}
	return &project, nil
}

func (r *ProjectRepository) CreateProject(ctx context.Context, project *pModel.Project) error {
	if err := r.db.WithContext(ctx).Create(project).Error; err != nil {
		return err
	}
	return nil
}

func (r *ProjectRepository) UpdateProject(ctx context.Context, project *pModel.Project, circleID int) error {
	log := logging.FromContext(ctx)

	var existingProject pModel.Project
	if err := r.db.WithContext(ctx).Where("id = ? AND circle_id = ?", project.ID, circleID).First(&existingProject).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("project not found")
		}
		log.Error("Error finding project", "error", err)
		return err
	}

	updates := map[string]interface{}{
		"name":        project.Name,
		"description": project.Description,
		"color":       project.Color,
		"icon":        project.Icon,
		"due_date":    project.DueDate,
		"priority":    project.Priority,
		"points":      project.Points,
	}

	if err := r.db.WithContext(ctx).Model(&pModel.Project{}).Where("id = ? AND circle_id = ?", project.ID, circleID).Updates(updates).Error; err != nil {
		return err
	}
	return nil
}

func (r *ProjectRepository) DeleteProject(ctx context.Context, projectID int, circleID int) error {
	log := logging.FromContext(ctx)

	// Check if it's the default project
	var project pModel.Project
	if err := r.db.WithContext(ctx).Where("id = ? AND circle_id = ?", projectID, circleID).First(&project).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("project not found")
		}
		return err
	}

	if project.IsDefault {
		return errors.New("cannot delete default project")
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// First, update all chores in this project to have no project (project_id = NULL)
		if err := tx.Exec("UPDATE chores SET project_id = NULL WHERE project_id = ?", projectID).Error; err != nil {
			log.Error("Error updating chores when deleting project", "error", err)
			return err
		}

		// Delete project label joins
		if err := tx.Where("project_id = ?", projectID).Delete(&pModel.ProjectLabels{}).Error; err != nil {
			log.Error("Error deleting project labels when deleting project", "error", err)
			return err
		}

		// Then delete the project
		if err := tx.Where("id = ? AND circle_id = ?", projectID, circleID).Delete(&pModel.Project{}).Error; err != nil {
			log.Error("Error deleting project", "error", err)
			return err
		}

		return nil
	})
}

func (r *ProjectRepository) SetProjectStatus(ctx context.Context, projectID int, circleID int, from []pModel.ProjectStatus, to pModel.ProjectStatus) (bool, error) {
	result := r.db.WithContext(ctx).Model(&pModel.Project{}).Where("id = ? AND circle_id = ? AND status IN (?)", projectID, circleID, from).Update("status", to)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func (r *ProjectRepository) CompleteProject(ctx context.Context, project *pModel.Project, userID int) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()

		result := tx.Model(&pModel.Project{}).Where("id = ? AND status = ?", project.ID, pModel.ProjectStatusActive).Updates(map[string]interface{}{
			"status":       pModel.ProjectStatusCompleted,
			"completed_at": now,
			"completed_by": userID,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrProjectNotCompletable
		}

		if project.Points != nil && *project.Points > 0 {
			if err := tx.Model(&cModel.UserCircle{}).Where("user_id = ? AND circle_id = ?", userID, project.CircleID).Update("points", gorm.Expr("points + ?", *project.Points)).Error; err != nil {
				return err
			}
			if err := tx.Create(&pointsModel.PointsHistory{
				Action:    pointsModel.PointsHistoryActionAdd,
				CircleID:  project.CircleID,
				UserID:    userID,
				Points:    *project.Points,
				CreatedAt: now,
				CreatedBy: userID,
			}).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func (r *ProjectRepository) GetProjectsProgress(ctx context.Context, circleID int) (map[int]*pModel.ProjectProgress, error) {
	var rows []*pModel.ProjectProgress
	query := `SELECT chores.project_id AS project_id,
       COUNT(*) AS total_tasks,
       SUM(CASE WHEN chores.is_active = ? THEN 1 ELSE 0 END) AS completed_tasks,
       COALESCE(SUM(chores.points), 0) AS total_task_points,
       COALESCE(SUM(CASE WHEN chores.is_active = ? THEN chores.points ELSE 0 END), 0) AS earned_task_points
FROM chores
WHERE chores.circle_id = ? AND chores.project_id IS NOT NULL
GROUP BY chores.project_id`

	if err := r.db.WithContext(ctx).Raw(query, false, false, circleID).Scan(&rows).Error; err != nil {
		return nil, err
	}

	progress := make(map[int]*pModel.ProjectProgress, len(rows))
	for _, row := range rows {
		progress[row.ProjectID] = row
	}
	return progress, nil
}

func (r *ProjectRepository) GetProjectProgress(ctx context.Context, projectID int) (*pModel.ProjectProgress, error) {
	var progress pModel.ProjectProgress
	query := `SELECT chores.project_id AS project_id,
       COUNT(*) AS total_tasks,
       SUM(CASE WHEN chores.is_active = ? THEN 1 ELSE 0 END) AS completed_tasks,
       COALESCE(SUM(chores.points), 0) AS total_task_points,
       COALESCE(SUM(CASE WHEN chores.is_active = ? THEN chores.points ELSE 0 END), 0) AS earned_task_points
FROM chores
WHERE chores.project_id = ?
GROUP BY chores.project_id`

	if err := r.db.WithContext(ctx).Raw(query, false, false, projectID).Scan(&progress).Error; err != nil {
		return nil, err
	}
	progress.ProjectID = projectID
	return &progress, nil
}
