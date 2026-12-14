package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/Felipalds/gemini-stocks/internal/services"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

type BackupHandler struct {
	Logger  *zap.SugaredLogger
	Service *services.BackupService
}

func NewBackupHandler(logger *zap.SugaredLogger, svc *services.BackupService) *BackupHandler {
	return &BackupHandler{Logger: logger, Service: svc}
}

// List handles GET /backups — the existing snapshots, newest first.
func (h *BackupHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.Service.List()
	if err != nil {
		h.Logger.Errorw("backup: list failed", "err", err)
		http.Error(w, "Failed to list backups", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"dir":     h.Service.Dir(),
		"backups": items,
	})
}

// Create handles POST /backups — take a snapshot immediately.
func (h *BackupHandler) Create(w http.ResponseWriter, r *http.Request) {
	info, err := h.Service.RunBackup()
	if err != nil {
		h.Logger.Errorw("backup: manual snapshot failed", "err", err)
		http.Error(w, "Failed to create backup", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(info)
}

// Download handles GET /backups/download/{name} — stream a backup file.
func (h *BackupHandler) Download(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	path, err := h.Service.Path(name)
	if err != nil {
		http.Error(w, "Invalid backup name", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename=\""+name+"\"")
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, path)
}
