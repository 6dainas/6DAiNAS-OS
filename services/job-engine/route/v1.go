package route

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"github.com/iampmpksamy/6dainas-os/services/job-engine/model"
	"github.com/iampmpksamy/6dainas-os/services/job-engine/service"
)

// Handler holds dependencies for HTTP handlers.
type Handler struct {
	queue *service.Queue
}

// NewHandler returns a Handler bound to queue.
func NewHandler(q *service.Queue) *Handler {
	return &Handler{queue: q}
}

// RegisterRoutes wires all job routes onto e under /v1.
func (h *Handler) RegisterRoutes(e *echo.Echo) {
	v1 := e.Group("/v1/jobs")
	v1.GET("", h.listJobs)
	v1.POST("", h.createJob)
	v1.GET("/:id", h.getJob)
	v1.DELETE("/:id/cancel", h.cancelJob)
	v1.GET("/:id/logs", h.getJobLogs)
}

// GET /v1/jobs
func (h *Handler) listJobs(c echo.Context) error {
	state := c.QueryParam("state")
	jobType := c.QueryParam("type")
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	offset, _ := strconv.Atoi(c.QueryParam("offset"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	jobs, total, err := h.queue.List(state, jobType, limit, offset)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, echo.Map{"success": 500, "message": err.Error()})
	}
	return c.JSON(http.StatusOK, echo.Map{
		"success": 0,
		"message": "ok",
		"data":    model.JobListResponse{Jobs: jobs, Total: total},
	})
}

// POST /v1/jobs
func (h *Handler) createJob(c echo.Context) error {
	var req model.CreateJobRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, echo.Map{"success": 400, "message": err.Error()})
	}
	if req.Type == "" {
		return c.JSON(http.StatusBadRequest, echo.Map{"success": 400, "message": "type is required"})
	}

	job, err := h.queue.Enqueue(req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, echo.Map{"success": 500, "message": err.Error()})
	}
	return c.JSON(http.StatusCreated, echo.Map{"success": 0, "message": "queued", "data": job})
}

// GET /v1/jobs/:id
func (h *Handler) getJob(c echo.Context) error {
	job, err := h.queue.Get(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusNotFound, echo.Map{"success": 404, "message": "job not found"})
	}
	return c.JSON(http.StatusOK, echo.Map{"success": 0, "message": "ok", "data": job})
}

// DELETE /v1/jobs/:id/cancel
func (h *Handler) cancelJob(c echo.Context) error {
	if err := h.queue.Cancel(c.Param("id")); err != nil {
		return c.JSON(http.StatusBadRequest, echo.Map{"success": 400, "message": err.Error()})
	}
	return c.JSON(http.StatusOK, echo.Map{"success": 0, "message": "cancelled"})
}

// GET /v1/jobs/:id/logs
func (h *Handler) getJobLogs(c echo.Context) error {
	logs, err := h.queue.Logs(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, echo.Map{"success": 500, "message": err.Error()})
	}
	return c.JSON(http.StatusOK, echo.Map{"success": 0, "message": "ok", "data": logs})
}
