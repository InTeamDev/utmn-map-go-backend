package handler_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	mapentities "github.com/InTeamDev/utmn-map-go-backend/internal/domain/map/entities"
	"github.com/InTeamDev/utmn-map-go-backend/internal/entrypoints/adminapi/http/handler"
)

// mapStub отвечает на запись, остальные методы MapService остаются nil: их вызов провалит тест.
type mapStub struct {
	handler.MapService
	err     error
	deleted *mapentities.DeletePolygonPointsRequest
}

func (m *mapStub) CreateBuilding(
	_ context.Context, in mapentities.CreateBuildingInput,
) (mapentities.Building, error) {
	return mapentities.Building{Name: in.Name, Address: in.Address}, m.err
}

func (m *mapStub) DeleteBuilding(context.Context, uuid.UUID) error { return m.err }

func (m *mapStub) CreateObject(
	_ context.Context, _ uuid.UUID, in mapentities.CreateObjectInput,
) (mapentities.Object, error) {
	return mapentities.Object{Name: in.Name}, m.err
}

func (m *mapStub) CreatePolygon(_ context.Context, p mapentities.Polygon) (mapentities.Polygon, error) {
	return p, m.err
}

func (m *mapStub) CreatePolygonPoint(
	_ context.Context, id uuid.UUID, order int32, x, y float64,
) (mapentities.PolygonPoint, error) {
	return mapentities.PolygonPoint{PolygonID: id, Order: order, X: x, Y: y}, m.err
}

func (m *mapStub) DeletePolygonPoints(_ context.Context, req mapentities.DeletePolygonPointsRequest) error {
	m.deleted = &req
	return m.err
}

func serve(stub *mapStub, method, path, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler.NewAdminAPI(stub, nil).RegisterRoutes(router)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func floorPath(suffix string) string {
	return "/api/buildings/" + uuid.NewString() + "/floors/" + uuid.NewString() + suffix
}

// TestResponseEnvelopes: фронтенд читает результат из поля с именем сущности.
func TestResponseEnvelopes(t *testing.T) {
	tests := []struct {
		field, path, body string
		want              int
	}{
		{"building", "/api/buildings", `{"name":"УЛК"}`, http.StatusOK},
		{
			"object", floorPath("/objects"),
			`{"name":"101","alias":"a","x":1,"y":1,"width":1,"height":1,"object_type_id":1}`, http.StatusCreated,
		},
		{"polygon", floorPath("/poligons"), `{"label":"стена"}`, http.StatusOK},
		{
			"points", floorPath("/poligons/" + uuid.NewString() + "/points"),
			`[{"point_order":1,"x":2,"y":3}]`, http.StatusCreated,
		},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			rec := serve(&mapStub{}, http.MethodPost, tt.path, tt.body)
			require.Equal(t, tt.want, rec.Code, rec.Body.String())
			var got map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
			require.Len(t, got, 1)
			require.Contains(t, got, tt.field)
		})
	}
}

func TestDeletePolygonPointsHandler(t *testing.T) {
	polygon := uuid.New()
	path := floorPath("/poligons/" + polygon.String() + "/points")

	tests := []struct {
		name string
		path string
		body string
		err  error
		want int
	}{
		{"полигон из адреса", path, `{"point_orders":[1,2]}`, nil, http.StatusNoContent},
		{
			"тот же полигон в теле", path, fmt.Sprintf(`{"polygon_id":%q,"point_orders":[1,2]}`, polygon),
			nil, http.StatusNoContent,
		},
		{
			"другой полигон в теле", path, fmt.Sprintf(`{"polygon_id":%q,"point_orders":[1,2]}`, uuid.New()),
			nil, http.StatusBadRequest,
		},
		{"неверный poligon_id", floorPath("/poligons/1/points"), `{"point_orders":[1]}`, nil, http.StatusBadRequest},
		{"не JSON", path, "{", nil, http.StatusBadRequest},
		{"сбой базы", path, `{"point_orders":[1,2]}`, errors.New("db is down"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &mapStub{err: tt.err}
			rec := serve(stub, http.MethodDelete, tt.path, tt.body)
			require.Equal(t, tt.want, rec.Code, rec.Body.String())
			if tt.want == http.StatusBadRequest {
				require.Nil(t, stub.deleted, "при ошибке запроса ничего не удаляется")
				return
			}
			require.Equal(t, &mapentities.DeletePolygonPointsRequest{
				PolygonID: polygon, PointOrders: []int32{1, 2},
			}, stub.deleted)
		})
	}
}

func TestDeleteBuildingHandler(t *testing.T) {
	path := "/api/buildings/" + uuid.NewString()
	tests := []struct {
		name string
		path string
		err  error
		want int
	}{
		{"удалено", path, nil, http.StatusNoContent},
		{"неверный building_id", "/api/buildings/1", nil, http.StatusBadRequest},
		{"не найдено", path, sql.ErrNoRows, http.StatusNotFound},
		{"сбой базы", path, errors.New("db is down"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, serve(&mapStub{err: tt.err}, http.MethodDelete, tt.path, "").Code)
		})
	}
}
