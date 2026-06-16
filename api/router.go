package api

import (
	"context"
	"log"
	"net/http"

	"url-shortener/db"
)

func SetupRouter(ctx context.Context, hCtx *HandlerContext) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/shorten", EnableCORS(hCtx.HandleShorten))
	mux.HandleFunc("/api/health", EnableCORS(hCtx.HandleHealth))
	mux.HandleFunc("/api/urls", EnableCORS(hCtx.HandleGetRecentURLs))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" || r.URL.Path == "/robots.txt" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		hCtx.HandleRedirect(w, r)
	})

	// Launch async workers to commit buffered redirection metrics to DB
	for i := 0; i < 5; i++ {
		go startAnalyticsWorker(ctx, hCtx.DB)
	}

	return mux
}

func startAnalyticsWorker(ctx context.Context, database *db.DB) {
	log.Println("Analytics worker listener initialized")
	for {
		select {
		case event := <-AnalyticsChannel:
			if err := database.LogClick(event.ShortID, event.Browser); err != nil {
				log.Printf("Failed to record click for '%s': %v", event.ShortID, err)
			}
		case <-ctx.Done():
			log.Println("Shutting down analytics worker...")
			return
		}
	}
}

