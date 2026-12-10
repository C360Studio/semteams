package trajectory

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/c360studio/semengine/pkg/errs"
	"github.com/c360studio/semteams/internal/agentic"
)

// Error classes written in the response body. They are the responder's
// pkg/errs vocabulary; a transport failure is transient (natsclient
// RequestClassified contract, semstreams natsclient/errors.go:241-256).
const (
	classInvalid   = "invalid"
	classTransient = "transient"
	classFatal     = "fatal"
)

// errorBody is the failure response: the responder's message (the UI matches
// the substring "trajectory not found") and its class.
type errorBody struct {
	Error string `json:"error"`
	Class string `json:"class"`
}

// RegisterHTTPHandlers mounts GET {prefix}/trajectories/{loopId}. The service
// manager calls it with prefix "/" + instance name
// (semstreams service/service_manager.go:1549-1556 at 8b99efe9). The subtree
// pattern lets an empty loopId reach the handler and answer 400 rather than
// the mux's 404.
func (c *Component) RegisterHTTPHandlers(prefix string, mux *http.ServeMux) {
	root := strings.TrimSuffix(prefix, "/") + "/trajectories/"
	mux.HandleFunc(root, func(w http.ResponseWriter, r *http.Request) {
		c.serveTrajectory(w, r, strings.TrimPrefix(r.URL.Path, root))
	})
	c.logger.Info("trajectory-gateway route registered", slog.String("route", root+"{loopId}"), slog.String("subject", c.subject))
}

func (c *Component) serveTrajectory(w http.ResponseWriter, r *http.Request, loopID string) {
	c.requests.Add(1)
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		c.writeFailure(w, http.StatusMethodNotAllowed, classInvalid, "method not allowed")
		return
	}
	request, err := parseRequest(loopID, r.URL.Query())
	if err != nil {
		c.writeFailure(w, http.StatusBadRequest, classInvalid, err.Error())
		return
	}
	payload, err := json.Marshal(request)
	if err != nil {
		c.writeFailure(w, http.StatusInternalServerError, classFatal, "encode trajectory request")
		return
	}
	page, err := c.client.RequestClassified(r.Context(), c.subject, payload, c.config.QueryTimeout)
	if err != nil {
		status, class := failureStatus(err)
		c.writeFailure(w, status, class, err.Error())
		return
	}
	if err := validatePage(page); err != nil {
		c.writeFailure(w, http.StatusBadGateway, classFatal, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(page); err != nil {
		c.logger.Debug("trajectory-gateway: write page", slog.String("error", err.Error()))
	}
}

// parseRequest validates the route inputs before any NATS request is made:
// loopId is one non-empty path segment; limit, when present, is a
// non-negative integer (0 asks the responder's default); cursor is opaque and
// forwarded verbatim.
func parseRequest(loopID string, query url.Values) (agentic.TrajectoryQueryRequest, error) {
	if loopID == "" || strings.Contains(loopID, "/") {
		return agentic.TrajectoryQueryRequest{}, errors.New("loopId must be one non-empty path segment")
	}
	request := agentic.TrajectoryQueryRequest{LoopID: loopID, Cursor: query.Get("cursor")}
	if query.Has("limit") {
		limit, err := strconv.Atoi(query.Get("limit"))
		if err != nil || limit < 0 {
			return agentic.TrajectoryQueryRequest{}, errors.New("limit must be a non-negative integer")
		}
		request.Limit = limit
	}
	return request, nil
}

// failureStatus maps a RequestClassified error to an HTTP status and class
// (design D2): the responder's invalid is 400, transient is 503 and fatal is
// 502; an unclassified error is a transport failure (timeout, no responders,
// disconnected) and is 503 transient.
func failureStatus(err error) (int, string) {
	var classified *errs.ClassifiedError
	if !errors.As(err, &classified) {
		return http.StatusServiceUnavailable, classTransient
	}
	switch classified.Class {
	case errs.ErrorInvalid:
		return http.StatusBadRequest, classInvalid
	case errs.ErrorTransient:
		return http.StatusServiceUnavailable, classTransient
	default:
		return http.StatusBadGateway, classFatal
	}
}

func (c *Component) writeFailure(w http.ResponseWriter, status int, class, message string) {
	c.recordFailure(message)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(errorBody{Error: message, Class: class}); err != nil {
		c.logger.Debug("trajectory-gateway: write failure", slog.String("error", err.Error()))
	}
}
