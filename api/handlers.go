package api

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strings"

	"url-shortener/core"
	"url-shortener/db"
	"url-shortener/grpc"
)

type ClickEvent struct {
	ShortID string
	Browser string
}

var AnalyticsChannel = make(chan ClickEvent, 1000)

type HandlerContext struct {
	DB *db.DB
	CM *core.ClusterManager
}

type ShortenRequest struct {
	URL string `json:"url"`
}

type ShortenResponse struct {
	ShortID  string `json:"short_id"`
	ShortURL string `json:"short_url"`
}

func EnableCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next(w, r)
	}
}

func (h *HandlerContext) HandleShorten(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ShortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.URL == "" {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if _, err := url.ParseRequestURI(req.URL); err != nil {
		http.Error(w, "Invalid URL format", http.StatusBadRequest)
		return
	}

	shortID, err := core.GenerateShortID()
	if err != nil {
		http.Error(w, "Failed to generate ID", http.StatusInternalServerError)
		return
	}

	if err = h.DB.SaveURL(shortID, req.URL); err != nil {
		http.Error(w, "Failed to save URL mapping", http.StatusInternalServerError)
		return
	}

	log.Printf("[HTTP] Shortened %s -> %s", req.URL, shortID)

	grpc.ReplicateURLToPeers(h.CM, shortID, req.URL)

	resp := ShortenResponse{
		ShortID:  shortID,
		ShortURL: "/" + shortID,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (h *HandlerContext) HandleRedirect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	shortID := strings.TrimPrefix(r.URL.Path, "/")
	if shortID == "" || strings.Contains(shortID, "/") {
		http.Error(w, "Invalid ID format", http.StatusBadRequest)
		return
	}

	originalURL, err := h.DB.GetOriginalURL(shortID)
	if err != nil {
		http.Error(w, "URL not found", http.StatusNotFound)
		return
	}

	userAgent := r.Header.Get("User-Agent")
	browser := parseBrowser(userAgent)

	select {
	case AnalyticsChannel <- ClickEvent{ShortID: shortID, Browser: browser}:
	default:
		log.Printf("[Analytics] Buffer full, dropped click record for %s", shortID)
	}

	http.Redirect(w, r, originalURL, http.StatusFound)
}

func (h *HandlerContext) HandleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	clusterStatus := h.CM.GetClusterStatus()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(clusterStatus)
}

func (h *HandlerContext) HandleGetRecentURLs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	urls, err := h.DB.GetRecentURLs(10)
	if err != nil {
		http.Error(w, "Failed to retrieve URLs", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(urls)
}

func parseBrowser(ua string) string {
	if ua == "" {
		return "Unknown"
	}
	if strings.Contains(ua, "Firefox") {
		return "Firefox"
	} else if strings.Contains(ua, "Edge") || strings.Contains(ua, "Edg/") {
		return "Edge"
	} else if strings.Contains(ua, "Chrome") {
		return "Chrome"
	} else if strings.Contains(ua, "Safari") && !strings.Contains(ua, "Chrome") {
		return "Safari"
	} else if strings.Contains(ua, "MSIE") || strings.Contains(ua, "Trident") {
		return "IE"
	}
	return "Other"
}

