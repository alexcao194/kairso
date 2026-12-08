package org

import (
	"errors"
	"net/http"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/pkg/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMid *middleware.AuthMiddleware) {
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/roles", authMid.Handle(h.ListRoles))
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/roles", authMid.Handle(h.CreateRole))
	mux.HandleFunc("PATCH /v1/workspaces/{workspaceId}/roles/{roleId}", authMid.Handle(h.UpdateRole))
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/roles/{roleId}", authMid.Handle(h.DeleteRole))
	mux.HandleFunc("PUT /v1/workspaces/{workspaceId}/members/{userId}/roles", authMid.Handle(h.SetMemberRoles))

	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/org-chart", authMid.Handle(h.GetChart))
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/org-chart/nodes", authMid.Handle(h.CreateNode))
	mux.HandleFunc("PATCH /v1/workspaces/{workspaceId}/org-chart/nodes/{nodeId}", authMid.Handle(h.UpdateNode))
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/org-chart/nodes/{nodeId}", authMid.Handle(h.DeleteNode))

	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/office", authMid.Handle(h.GetOffice))
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/office/buildings", authMid.Handle(h.CreateBuilding))
	mux.HandleFunc("PATCH /v1/workspaces/{workspaceId}/office/buildings/{buildingId}", authMid.Handle(h.UpdateBuilding))
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/office/buildings/{buildingId}", authMid.Handle(h.DeleteBuilding))
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/office/floors", authMid.Handle(h.CreateFloor))
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/office/floors/{floorId}", authMid.Handle(h.GetFloor))
	mux.HandleFunc("PATCH /v1/workspaces/{workspaceId}/office/floors/{floorId}", authMid.Handle(h.UpdateFloor))
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/office/floors/{floorId}", authMid.Handle(h.DeleteFloor))
	mux.HandleFunc("PUT /v1/workspaces/{workspaceId}/office/seats/{userId}", authMid.Handle(h.SetSeat))
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/office/seats/{userId}", authMid.Handle(h.DeleteSeat))
}

func writeErr(w http.ResponseWriter, err error) {
	var ve ValidationError
	var ce ConflictError
	switch {
	case errors.As(err, &ve):
		httpx.Error(w, http.StatusBadRequest, ve.Error())
	case errors.As(err, &ce):
		httpx.Error(w, http.StatusConflict, ce.Error())
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	default:
		httpx.Error(w, http.StatusInternalServerError, "Lỗi máy chủ: "+err.Error())
	}
}

// @Summary List custom roles
// @Description Custom roles of the workspace with their permissions and members.
// @Tags Org
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Success 200 {array} RoleResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/roles [get]
func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.ListRoles(r.Context(), r.PathValue("workspaceId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Create a custom role
// @Description Holder only. Its permissions are added to its members' built-in role.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param request body CreateRoleRequest true "Body"
// @Success 201 {object} RoleResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/roles [post]
func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req CreateRoleRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.CreateRole(r.Context(), r.PathValue("workspaceId"), callerID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, resp)
}

// @Summary Update a custom role
// @Description Holder only. Fields left out keep their value.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param roleId path string true "Role ID"
// @Param request body UpdateRoleRequest true "Body"
// @Success 200 {object} RoleResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/roles/{roleId} [patch]
func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req UpdateRoleRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.UpdateRole(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("roleId"), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Delete a custom role
// @Description Holder only.
// @Tags Org
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param roleId path string true "Role ID"
// @Success 200
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/roles/{roleId} [delete]
func (h *Handler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteRole(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("roleId")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Set a member's custom roles
// @Description Needs members.manage, and (unless holder) every permission of each role added or removed.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param userId path string true "User ID"
// @Param request body SetMemberRolesRequest true "Body"
// @Success 200 {object} MemberRolesResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/members/{userId}/roles [put]
func (h *Handler) SetMemberRoles(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req SetMemberRolesRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.SetMemberRoles(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("userId"), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Get the org chart
// @Description The whole tree as a flat list of units and people.
// @Tags Org
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Success 200 {object} OrgChartResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/org-chart [get]
func (h *Handler) GetChart(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.GetChart(r.Context(), r.PathValue("workspaceId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Add an org chart card
// @Description Needs org.manage. Returns the whole chart.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param request body CreateOrgNodeRequest true "Body"
// @Success 201 {object} OrgChartResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/org-chart/nodes [post]
func (h *Handler) CreateNode(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req CreateOrgNodeRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.CreateNode(r.Context(), r.PathValue("workspaceId"), callerID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, resp)
}

// @Summary Edit or move an org chart card
// @Description Needs org.manage. parentId "" moves the card to the root. Returns the whole chart.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param nodeId path string true "Node ID"
// @Param request body UpdateOrgNodeRequest true "Body"
// @Success 200 {object} OrgChartResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/org-chart/nodes/{nodeId} [patch]
func (h *Handler) UpdateNode(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req UpdateOrgNodeRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.UpdateNode(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("nodeId"), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Delete an org chart card
// @Description Needs org.manage. Its children move up to its parent. Returns the whole chart.
// @Tags Org
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param nodeId path string true "Node ID"
// @Success 200 {object} OrgChartResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/org-chart/nodes/{nodeId} [delete]
func (h *Handler) DeleteNode(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.DeleteNode(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("nodeId"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Get the office map
// @Description Buildings, floors (without layouts) and every seat.
// @Tags Org
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Success 200 {object} OfficeResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office [get]
func (h *Handler) GetOffice(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.GetOffice(r.Context(), r.PathValue("workspaceId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Add a building
// @Description Needs org.manage.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param request body CreateBuildingRequest true "Body"
// @Success 201 {object} BuildingResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office/buildings [post]
func (h *Handler) CreateBuilding(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req CreateBuildingRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.CreateBuilding(r.Context(), r.PathValue("workspaceId"), callerID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, resp)
}

// @Summary Update a building
// @Description Needs org.manage.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param buildingId path string true "Building ID"
// @Param request body UpdateBuildingRequest true "Body"
// @Success 200 {object} BuildingResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office/buildings/{buildingId} [patch]
func (h *Handler) UpdateBuilding(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req UpdateBuildingRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.UpdateBuilding(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("buildingId"), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Delete a building
// @Description Needs org.manage. Removes its floors and unseats people there.
// @Tags Org
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param buildingId path string true "Building ID"
// @Success 200
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office/buildings/{buildingId} [delete]
func (h *Handler) DeleteBuilding(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteBuilding(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("buildingId")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Add a floor
// @Description Needs org.manage. copyFromId copies another floor's size and layout.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param request body CreateFloorRequest true "Body"
// @Success 201 {object} FloorDetailResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office/floors [post]
func (h *Handler) CreateFloor(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req CreateFloorRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.CreateFloor(r.Context(), r.PathValue("workspaceId"), callerID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, resp)
}

// @Summary Get a floor
// @Description The floor with its layout and seats.
// @Tags Org
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param floorId path string true "Floor ID"
// @Success 200 {object} FloorDetailResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office/floors/{floorId} [get]
func (h *Handler) GetFloor(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.GetFloor(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("floorId"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Update a floor
// @Description Needs org.manage. layout replaces the whole layout.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param floorId path string true "Floor ID"
// @Param request body UpdateFloorRequest true "Body"
// @Success 200 {object} FloorDetailResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office/floors/{floorId} [patch]
func (h *Handler) UpdateFloor(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req UpdateFloorRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.UpdateFloor(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("floorId"), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Delete a floor
// @Description Needs org.manage. Unseats people there.
// @Tags Org
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param floorId path string true "Floor ID"
// @Success 200
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office/floors/{floorId} [delete]
func (h *Handler) DeleteFloor(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteFloor(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("floorId")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Seat a member
// @Description Anyone may move themselves; org.manage seats anyone. With itemId the member sits on that chair.
// @Tags Org
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param userId path string true "User ID"
// @Param request body SetSeatRequest true "Body"
// @Success 200 {object} SeatResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office/seats/{userId} [put]
func (h *Handler) SetSeat(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req SetSeatRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.SetSeat(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("userId"), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Unseat a member
// @Description Anyone may unseat themselves; org.manage unseats anyone.
// @Tags Org
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param userId path string true "User ID"
// @Success 200
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/office/seats/{userId} [delete]
func (h *Handler) DeleteSeat(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteSeat(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("userId")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
