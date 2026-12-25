package handler_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	routeentities "github.com/InTeamDev/utmn-map-go-backend/internal/domain/route/entities"
	searchentities "github.com/InTeamDev/utmn-map-go-backend/internal/domain/search/entities"
	"github.com/InTeamDev/utmn-map-go-backend/internal/entrypoints/publicapi/http/handler"
)

// Неиспользуемые методы сервисов остаются nil: их вызов провалит тест.
type routeStub struct {
	handler.RouteService
	edges []routeentities.Connection
	err   error
}

func (r routeStub) BuildRoute(
	context.Context, uuid.UUID, routeentities.BuildRouteRequest,
) ([]routeentities.Connection, error) {
	return r.edges, r.err
}

type searchStub struct {
	got     searchentities.SearchRequest
	results []searchentities.SearchResult
	err     error
}

func (s *searchStub) Search(
	_ context.Context, req searchentities.SearchRequest,
) ([]searchentities.SearchResult, error) {
	s.got = req
	return s.results, s.err
}

func serve(api *handler.PublicAPI, method, path, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	api.RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestBuildRouteHandler(t *testing.T) {
	from, to := uuid.New(), uuid.New()
	valid := fmt.Sprintf(`{"start_node_id":%q,"end_node_id":%q}`, from, to)
	path := "/api/buildings/" + uuid.NewString() + "/route"

	tests := []struct {
		name string
		path string
		body string
		err  error
		want int
	}{
		{"маршрут найден", path, valid, nil, http.StatusOK},
		{"неверный building_id", "/api/buildings/1/route", valid, nil, http.StatusBadRequest},
		{"не JSON", path, "{", nil, http.StatusBadRequest},
		{"нет конечной точки", path, fmt.Sprintf(`{"start_node_id":%q}`, from), nil, http.StatusBadRequest},
		{
			"неизвестный узел", path, valid,
			fmt.Errorf("start: %w", routeentities.ErrNodeNotFound), http.StatusNotFound,
		},
		{
			"узлы не соединены", path, valid,
			fmt.Errorf("from a to b: %w", routeentities.ErrRouteNotFound), http.StatusUnprocessableEntity,
		},
		{"сбой базы", path, valid, errors.New("db is down"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := routeStub{err: tt.err}
			if tt.err == nil {
				stub.edges = []routeentities.Connection{{FromID: from, ToID: to, Weight: 2.5}}
			}
			rec := serve(handler.NewPublicAPI(nil, nil, stub), http.MethodPost, tt.path, tt.body)
			require.Equal(t, tt.want, rec.Code)
			if tt.want == http.StatusOK {
				require.JSONEq(t,
					fmt.Sprintf(`{"edges":[{"from_id":%q,"to_id":%q,"weight":2.5}]}`, from, to), rec.Body.String())
				return
			}
			require.Contains(t, rec.Body.String(), `"error"`)
		})
	}
}

func TestSearchHandler(t *testing.T) {
	building := uuid.New()
	path := "/api/buildings/" + building.String() + "/search?query=101"

	stub := &searchStub{results: []searchentities.SearchResult{{ObjectTypeID: 1, Preview: "101 (1 этаж)"}}}
	rec := serve(handler.NewPublicAPI(nil, stub, nil), http.MethodGet, path, "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, fmt.Sprintf(
		`{"results":[{"object_id":%[1]q,"object_type_id":1,"preview":"101 (1 этаж)","door_id":%[1]q}]}`, uuid.Nil,
	), rec.Body.String())
	require.Equal(t, building, stub.got.BuildingID)
	require.Equal(t, "101", stub.got.Query)

	stub = &searchStub{err: errors.New("db is down")}
	rec = serve(handler.NewPublicAPI(nil, stub, nil), http.MethodGet, path, "")
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	rec = serve(handler.NewPublicAPI(nil, stub, nil), http.MethodGet, "/api/buildings/1/search", "")
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
