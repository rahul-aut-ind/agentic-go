package httpserver

import (
	_ "embed"
	"net/http"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/logger"
)

//go:embed monitor_page.html
var monitorPage []byte

func MonitorRoutes(status func() domain.MonitorStatus, log *logger.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", servePage(monitorPage))
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, log, http.StatusOK, status())
	})
	return mux
}
