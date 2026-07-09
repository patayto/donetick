package project

import (
	"errors"
	"strconv"

	"donetick.com/core/internal/auth"
	cRepo "donetick.com/core/internal/circle/repo"
	lRepo "donetick.com/core/internal/label/repo"
	pModel "donetick.com/core/internal/project/model"
	pRepo "donetick.com/core/internal/project/repo"
	"donetick.com/core/internal/realtime"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	pRepo           *pRepo.ProjectRepository
	circleRepo      *cRepo.CircleRepository
	lRepo           *lRepo.LabelRepository
	realTimeService *realtime.RealTimeService
}

func NewHandler(pRepo *pRepo.ProjectRepository, circleRepo *cRepo.CircleRepository, lRepo *lRepo.LabelRepository, realTimeService *realtime.RealTimeService) *Handler {
	return &Handler{
		pRepo:           pRepo,
		circleRepo:      circleRepo,
		lRepo:           lRepo,
		realTimeService: realTimeService,
	}
}

// getProjects godoc
//
//	@Summary		Get all projects
//	@Description	Retrieves all projects for the current user's circle along with their progress
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Security		JWTKeyAuth
//	@Security		APIKeyAuth
//	@Success		200	{array}		pModel.ProjectDetail	"array of projects with progress"
//	@Failure		401	{object}	map[string]string		"error: Error getting current user"
//	@Failure		500	{object}	map[string]string		"error: Error getting projects"
//	@Router			/projects [get]
func (h *Handler) getProjects(c *gin.Context) {
	currentUser, ok := auth.CurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{
			"error": "Error getting current user",
		})
		return
	}

	projects, err := h.pRepo.GetCircleProjects(c, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting projects",
		})
		return
	}

	progress, err := h.pRepo.GetProjectsProgress(c, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting projects progress",
		})
		return
	}

	projectDetails := make([]pModel.ProjectDetail, len(projects))
	for i, p := range projects {
		detail := pModel.ProjectDetail{Project: *p}
		if pr, ok := progress[p.ID]; ok {
			detail.Progress = pr
		} else {
			detail.Progress = &pModel.ProjectProgress{ProjectID: p.ID}
		}
		projectDetails[i] = detail
	}

	c.JSON(200, projectDetails)
}

// getProject godoc
//
//	@Summary		Get a project
//	@Description	Retrieves a single project by ID along with its progress
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Security		JWTKeyAuth
//	@Security		APIKeyAuth
//	@Param			id	path		int							true	"Project ID"
//	@Success		200	{object}	map[string]pModel.ProjectDetail	"res: project with progress"
//	@Failure		400	{object}	map[string]string			"error: Invalid project ID"
//	@Failure		401	{object}	map[string]string			"error: Error getting current user"
//	@Failure		500	{object}	map[string]string			"error: Error getting project"
//	@Router			/projects/{id} [get]
func (h *Handler) getProject(c *gin.Context) {
	currentUser, ok := auth.CurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{
			"error": "Error getting current user",
		})
		return
	}

	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{
			"error": "Invalid project ID",
		})
		return
	}

	project, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting project",
		})
		return
	}

	progress, err := h.pRepo.GetProjectProgress(c, projectID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting project progress",
		})
		return
	}

	detail := pModel.ProjectDetail{
		Project:  *project,
		Progress: progress,
	}

	c.JSON(200, gin.H{
		"res": detail,
	})
}

// createProject godoc
//
//	@Summary		Create a new project
//	@Description	Creates a new project for the current user's circle
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Security		JWTKeyAuth
//	@Security		APIKeyAuth
//	@Param			project	body		pModel.ProjectReq			true	"Project creation request"
//	@Success		200		{object}	map[string]pModel.Project	"res: created project object"
//	@Failure		400		{object}	map[string]string			"error: Error binding project data"
//	@Failure		401		{object}	map[string]string			"error: Error getting current user"
//	@Failure		500		{object}	map[string]string			"error: Error creating project | Error adding labels"
//	@Router			/projects [post]
func (h *Handler) createProject(c *gin.Context) {
	currentUser, ok := auth.CurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{
			"error": "Error getting current user",
		})
		return
	}

	var req pModel.ProjectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{
			"error": "Error binding project data",
		})
		return
	}

	project := &pModel.Project{
		Name:        req.Name,
		Description: req.Description,
		Color:       req.Color,
		Icon:        req.Icon,
		CircleID:    currentUser.CircleID,
		CreatedBy:   currentUser.ID,
		DueDate:     req.DueDate,
		Priority:    req.Priority,
		Points:      req.Points,
	}

	if err := h.pRepo.CreateProject(c, project); err != nil {
		c.JSON(500, gin.H{
			"error": "Error creating project",
		})
		return
	}

	if req.LabelsV2 != nil && len(*req.LabelsV2) > 0 {
		labelsV2 := make([]int, len(*req.LabelsV2))
		for i, label := range *req.LabelsV2 {
			labelsV2[i] = label.LabelID
		}
		if err := h.lRepo.AssignLabelsToProject(c, project.ID, currentUser.ID, currentUser.CircleID, labelsV2, []int{}); err != nil {
			c.JSON(500, gin.H{
				"error": "Error adding labels",
			})
			return
		}
	}

	createdProject, err := h.pRepo.GetProjectByID(c, project.ID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting created project",
		})
		return
	}

	if h.realTimeService != nil {
		broadcaster := h.realTimeService.GetEventBroadcaster()
		broadcaster.BroadcastProjectCreated(createdProject, &currentUser.User)
	}

	c.JSON(200, gin.H{
		"res": createdProject,
	})
}

// updateProject godoc
//
//	@Summary		Update a project
//	@Description	Updates the name, description, color, icon, due date, priority, points, and labels of an existing project by ID
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Security		JWTKeyAuth
//	@Security		APIKeyAuth
//	@Param			id		path		int							true	"Project ID"
//	@Param			project	body		pModel.ProjectReq			true	"Project update request"
//	@Success		200		{object}	map[string]pModel.Project	"res: updated project object"
//	@Failure		400		{object}	map[string]string			"error: Invalid project ID or Error binding project data"
//	@Failure		401		{object}	map[string]string			"error: Error getting current user"
//	@Failure		403		{object}	map[string]string			"error: user does not have permission to update this project"
//	@Failure		500		{object}	map[string]string			"error: Error updating project or Error getting updated project"
//	@Router			/projects/{id} [put]
func (h *Handler) updateProject(c *gin.Context) {
	currentUser, ok := auth.CurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{
			"error": "Error getting current user",
		})
		return
	}

	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{
			"error": "Invalid project ID",
		})
		return
	}

	var req pModel.ProjectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{
			"error": "Error binding project data",
		})
		return
	}

	existing, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting project",
		})
		return
	}

	circleUsers, err := h.circleRepo.GetCircleUsers(c, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting circle users",
		})
		return
	}

	if !existing.CanEdit(currentUser.ID, circleUsers) {
		c.JSON(403, gin.H{
			"error": "user does not have permission to update this project",
		})
		return
	}

	project := &pModel.Project{
		ID:          projectID,
		Name:        req.Name,
		Description: req.Description,
		Color:       req.Color,
		Icon:        req.Icon,
		DueDate:     req.DueDate,
		Priority:    req.Priority,
		Points:      req.Points,
	}

	if err := h.pRepo.UpdateProject(c, project, currentUser.CircleID); err != nil {
		c.JSON(500, gin.H{
			"error": err.Error(),
		})
		return
	}

	if req.LabelsV2 != nil {
		oldLabelsMap := make(map[int]struct{})
		if existing.LabelsV2 != nil {
			for _, oldLabel := range *existing.LabelsV2 {
				oldLabelsMap[oldLabel.ID] = struct{}{}
			}
		}
		newLabelsMap := make(map[int]struct{})
		for _, newLabel := range *req.LabelsV2 {
			newLabelsMap[newLabel.LabelID] = struct{}{}
		}

		labelsV2ToAdd := make([]int, 0)
		labelsV2ToBeRemoved := make([]int, 0)
		for _, label := range *req.LabelsV2 {
			if _, ok := oldLabelsMap[label.LabelID]; !ok {
				labelsV2ToAdd = append(labelsV2ToAdd, label.LabelID)
			}
		}
		if existing.LabelsV2 != nil {
			for _, oldLabel := range *existing.LabelsV2 {
				if _, ok := newLabelsMap[oldLabel.ID]; !ok {
					labelsV2ToBeRemoved = append(labelsV2ToBeRemoved, oldLabel.ID)
				}
			}
		}

		if err := h.lRepo.AssignLabelsToProject(c, projectID, currentUser.ID, currentUser.CircleID, labelsV2ToAdd, labelsV2ToBeRemoved); err != nil {
			c.JSON(500, gin.H{
				"error": "Error adding labels",
			})
			return
		}
	}

	updatedProject, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting updated project",
		})
		return
	}

	if h.realTimeService != nil {
		broadcaster := h.realTimeService.GetEventBroadcaster()
		broadcaster.BroadcastProjectUpdated(updatedProject, &currentUser.User)
	}

	c.JSON(200, gin.H{
		"res": updatedProject,
	})
}

// completeProject godoc
//
//	@Summary		Complete a project
//	@Description	Marks an active project as completed and awards its points, if any, to the completing user
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Security		JWTKeyAuth
//	@Security		APIKeyAuth
//	@Param			id	path		int							true	"Project ID"
//	@Success		200	{object}	map[string]pModel.Project	"res: completed project object"
//	@Failure		400	{object}	map[string]string			"error: Invalid project ID or project is not active"
//	@Failure		401	{object}	map[string]string			"error: Error getting current user"
//	@Failure		403	{object}	map[string]string			"error: user does not have permission to complete this project"
//	@Failure		500	{object}	map[string]string			"error: Error completing project"
//	@Router			/projects/{id}/complete [put]
func (h *Handler) completeProject(c *gin.Context) {
	currentUser, ok := auth.CurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{
			"error": "Error getting current user",
		})
		return
	}

	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{
			"error": "Invalid project ID",
		})
		return
	}

	existing, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting project",
		})
		return
	}

	circleUsers, err := h.circleRepo.GetCircleUsers(c, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting circle users",
		})
		return
	}

	if !existing.CanComplete(currentUser.ID, circleUsers) {
		c.JSON(403, gin.H{
			"error": "user does not have permission to complete this project",
		})
		return
	}

	if err := h.pRepo.CompleteProject(c, existing, currentUser.ID); err != nil {
		if errors.Is(err, pRepo.ErrProjectNotCompletable) {
			c.JSON(400, gin.H{
				"error": "project is not active",
			})
			return
		}
		c.JSON(500, gin.H{
			"error": "Error completing project",
		})
		return
	}

	updatedProject, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting updated project",
		})
		return
	}

	if h.realTimeService != nil {
		broadcaster := h.realTimeService.GetEventBroadcaster()
		broadcaster.BroadcastProjectCompleted(updatedProject, &currentUser.User)
	}

	c.JSON(200, gin.H{
		"res": updatedProject,
	})
}

// archiveProject godoc
//
//	@Summary		Archive a project
//	@Description	Archives an active or completed project by ID
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Security		JWTKeyAuth
//	@Security		APIKeyAuth
//	@Param			id	path		int							true	"Project ID"
//	@Success		200	{object}	map[string]pModel.Project	"res: archived project object"
//	@Failure		400	{object}	map[string]string			"error: Invalid project ID or project is already archived"
//	@Failure		401	{object}	map[string]string			"error: Error getting current user"
//	@Failure		403	{object}	map[string]string			"error: user does not have permission to update this project"
//	@Failure		500	{object}	map[string]string			"error: Error archiving project"
//	@Router			/projects/{id}/archive [put]
func (h *Handler) archiveProject(c *gin.Context) {
	currentUser, ok := auth.CurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{
			"error": "Error getting current user",
		})
		return
	}

	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{
			"error": "Invalid project ID",
		})
		return
	}

	existing, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting project",
		})
		return
	}

	circleUsers, err := h.circleRepo.GetCircleUsers(c, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting circle users",
		})
		return
	}

	if !existing.CanEdit(currentUser.ID, circleUsers) {
		c.JSON(403, gin.H{
			"error": "user does not have permission to update this project",
		})
		return
	}

	changed, err := h.pRepo.SetProjectStatus(c, projectID, currentUser.CircleID,
		[]pModel.ProjectStatus{pModel.ProjectStatusActive, pModel.ProjectStatusCompleted}, pModel.ProjectStatusArchived)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error archiving project",
		})
		return
	}
	if !changed {
		c.JSON(400, gin.H{
			"error": "project is already archived",
		})
		return
	}

	updatedProject, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting updated project",
		})
		return
	}

	if h.realTimeService != nil {
		broadcaster := h.realTimeService.GetEventBroadcaster()
		broadcaster.BroadcastProjectUpdated(updatedProject, &currentUser.User)
	}

	c.JSON(200, gin.H{
		"res": updatedProject,
	})
}

// unarchiveProject godoc
//
//	@Summary		Unarchive a project
//	@Description	Restores an archived project to active status by ID
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Security		JWTKeyAuth
//	@Security		APIKeyAuth
//	@Param			id	path		int							true	"Project ID"
//	@Success		200	{object}	map[string]pModel.Project	"res: unarchived project object"
//	@Failure		400	{object}	map[string]string			"error: Invalid project ID or project is not archived"
//	@Failure		401	{object}	map[string]string			"error: Error getting current user"
//	@Failure		403	{object}	map[string]string			"error: user does not have permission to update this project"
//	@Failure		500	{object}	map[string]string			"error: Error unarchiving project"
//	@Router			/projects/{id}/unarchive [put]
func (h *Handler) unarchiveProject(c *gin.Context) {
	currentUser, ok := auth.CurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{
			"error": "Error getting current user",
		})
		return
	}

	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{
			"error": "Invalid project ID",
		})
		return
	}

	existing, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting project",
		})
		return
	}

	circleUsers, err := h.circleRepo.GetCircleUsers(c, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting circle users",
		})
		return
	}

	if !existing.CanEdit(currentUser.ID, circleUsers) {
		c.JSON(403, gin.H{
			"error": "user does not have permission to update this project",
		})
		return
	}

	changed, err := h.pRepo.SetProjectStatus(c, projectID, currentUser.CircleID,
		[]pModel.ProjectStatus{pModel.ProjectStatusArchived}, pModel.ProjectStatusActive)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error unarchiving project",
		})
		return
	}
	if !changed {
		c.JSON(400, gin.H{
			"error": "project is not archived",
		})
		return
	}

	updatedProject, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting updated project",
		})
		return
	}

	if h.realTimeService != nil {
		broadcaster := h.realTimeService.GetEventBroadcaster()
		broadcaster.BroadcastProjectUpdated(updatedProject, &currentUser.User)
	}

	c.JSON(200, gin.H{
		"res": updatedProject,
	})
}

// deleteProject godoc
//
//	@Summary		Delete a project
//	@Description	Deletes a project by ID; restricted to the current user's circle
//	@Tags			projects
//	@Accept			json
//	@Produce		json
//	@Security		JWTKeyAuth
//	@Security		APIKeyAuth
//	@Param			id	path		int					true	"Project ID"
//	@Success		200	{object}	map[string]string	"res: Project deleted successfully"
//	@Failure		400	{object}	map[string]string	"error: Invalid project ID"
//	@Failure		401	{object}	map[string]string	"error: Error getting current user"
//	@Failure		403	{object}	map[string]string	"error: user does not have permission to delete this project"
//	@Failure		500	{object}	map[string]string	"error: Error deleting project"
//	@Router			/projects/{id} [delete]
func (h *Handler) deleteProject(c *gin.Context) {
	currentUser, ok := auth.CurrentUser(c)
	if !ok {
		c.JSON(401, gin.H{
			"error": "Error getting current user",
		})
		return
	}

	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{
			"error": "Invalid project ID",
		})
		return
	}

	existing, err := h.pRepo.GetProjectByID(c, projectID, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting project",
		})
		return
	}

	circleUsers, err := h.circleRepo.GetCircleUsers(c, currentUser.CircleID)
	if err != nil {
		c.JSON(500, gin.H{
			"error": "Error getting circle users",
		})
		return
	}

	if !existing.CanDelete(currentUser.ID, circleUsers) {
		c.JSON(403, gin.H{
			"error": "user does not have permission to delete this project",
		})
		return
	}

	if err := h.pRepo.DeleteProject(c, projectID, currentUser.CircleID); err != nil {
		c.JSON(500, gin.H{
			"error": err.Error(),
		})
		return
	}

	if h.realTimeService != nil {
		broadcaster := h.realTimeService.GetEventBroadcaster()
		broadcaster.BroadcastProjectDeleted(existing.ID, existing.Name, existing.CircleID, &currentUser.User)
	}

	c.JSON(200, gin.H{
		"res": "Project deleted successfully",
	})
}

func Routes(r *gin.Engine, h *Handler, multiAuthMiddleware *auth.MultiAuthMiddleware) {
	projectRoutes := r.Group("api/v1/projects")
	projectRoutes.Use(multiAuthMiddleware.MiddlewareFunc())
	{
		projectRoutes.GET("", h.getProjects)
		projectRoutes.GET("/:id", h.getProject)
		projectRoutes.POST("", h.createProject)
		projectRoutes.PUT("/:id", h.updateProject)
		projectRoutes.PUT("/:id/complete", h.completeProject)
		projectRoutes.PUT("/:id/archive", h.archiveProject)
		projectRoutes.PUT("/:id/unarchive", h.unarchiveProject)
		projectRoutes.DELETE("/:id", h.deleteProject)
	}
}
