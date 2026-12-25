package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/route/entities"
	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/route/service"
)

const weightDelta = 1e-6

// graphRepo отдаёт граф из памяти. Остальные методы RouteRepository в BuildRoute не нужны:
// их вызов приведёт к панике на nil-интерфейсе и провалит тест.
type graphRepo struct {
	service.RouteRepository

	nodes []entities.Node
	conns []entities.Connection

	intersectionsErr, doorsErr, connsErr error
}

func (g *graphRepo) byType(t entities.NodeType) []entities.Node {
	var result []entities.Node
	for _, n := range g.nodes {
		if n.Type == t {
			result = append(result, n)
		}
	}
	return result
}

func (g *graphRepo) GetIntersections(context.Context, uuid.UUID) ([]entities.Node, error) {
	return g.byType(entities.NodeTypeIntersection), g.intersectionsErr
}

func (g *graphRepo) GetDoors(context.Context, uuid.UUID) ([]entities.Node, error) {
	return g.byType(entities.NodeTypeDoor), g.doorsErr
}

func (g *graphRepo) GetConnections(context.Context, uuid.UUID) ([]entities.Connection, error) {
	return g.conns, g.connsErr
}

func node(n byte) uuid.UUID { return uuid.UUID{15: n} }

func edge(from, to byte, weight float64) entities.Connection {
	return entities.Connection{FromID: node(from), ToID: node(to), Weight: weight}
}

func newGraph(size byte, conns ...entities.Connection) *graphRepo {
	repo := &graphRepo{conns: conns}
	for i := byte(1); i <= size; i++ {
		kind := entities.NodeTypeIntersection
		if i%2 == 1 {
			kind = entities.NodeTypeDoor
		}
		repo.nodes = append(repo.nodes, entities.Node{ID: node(i), Type: kind})
	}
	return repo
}

func build(repo *graphRepo, start, end uuid.UUID, waypoints ...uuid.UUID) ([]entities.Connection, error) {
	return service.NewRoute(repo).BuildRoute(context.Background(), uuid.New(), entities.BuildRouteRequest{
		StartNodeID: start, EndNodeID: end, Waypoints: waypoints,
	})
}

func total(route []entities.Connection) float64 {
	sum := 0.0
	for _, c := range route {
		sum += c.Weight
	}
	return sum
}

func TestBuildRoute(t *testing.T) {
	// Прямое ребро 1-4 дороже обхода 1-2-3-4, узел 5 отрезан от остальных.
	detour := []entities.Connection{edge(1, 4, 10), edge(1, 2, 2), edge(2, 3, 3), edge(3, 4, 4)}

	tests := []struct {
		name      string
		conns     []entities.Connection
		start     byte
		end       byte
		waypoints []uuid.UUID
		want      []entities.Connection
	}{
		{
			name: "короткий обход лучше длинного прямого ребра", conns: detour, start: 1, end: 4,
			want: []entities.Connection{edge(1, 2, 2), edge(2, 3, 3), edge(3, 4, 4)},
		},
		{
			name: "рёбра двунаправленные, в ответе ориентированы по ходу движения", conns: detour, start: 4, end: 1,
			want: []entities.Connection{edge(4, 3, 4), edge(3, 2, 3), edge(2, 1, 2)},
		},
		{
			name: "прямое ребро, если оно короче", conns: append([]entities.Connection{edge(2, 4, 1)}, detour...),
			start: 2, end: 4, want: []entities.Connection{edge(2, 4, 1)},
		},
		{
			name:  "маршрут проходит через промежуточную точку, даже если это дольше",
			conns: []entities.Connection{edge(1, 2, 1), edge(1, 3, 5), edge(3, 2, 5)},
			start: 1, end: 2, waypoints: []uuid.UUID{node(3)},
			want: []entities.Connection{edge(1, 3, 5), edge(3, 2, 5)},
		},
		{
			name: "начало совпадает с концом", conns: detour, start: 1, end: 1,
			want: []entities.Connection{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := build(newGraph(5, tt.conns...), node(tt.start), node(tt.end), tt.waypoints...)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestBuildRoute_Errors(t *testing.T) {
	conns := []entities.Connection{edge(1, 2, 1), edge(3, 4, 1)}
	dbErr := errors.New("db is down")

	tests := []struct {
		name      string
		repo      *graphRepo
		start     uuid.UUID
		end       uuid.UUID
		waypoints []uuid.UUID
		want      error
	}{
		{"неизвестное начало", newGraph(5, conns...), node(99), node(2), nil, entities.ErrNodeNotFound},
		{"неизвестный конец", newGraph(5, conns...), node(1), node(99), nil, entities.ErrNodeNotFound},
		{
			"неизвестная промежуточная точка", newGraph(5, conns...),
			node(1), node(2),
			[]uuid.UUID{node(99)},
			entities.ErrNodeNotFound,
		},
		{"начало без связей", newGraph(5, conns...), node(5), node(1), nil, entities.ErrRouteNotFound},
		{"конец без связей", newGraph(5, conns...), node(1), node(5), nil, entities.ErrRouteNotFound},
		{"части графа не соединены", newGraph(5, conns...), node(1), node(4), nil, entities.ErrRouteNotFound},
		{"ошибка чтения пересечений", &graphRepo{intersectionsErr: dbErr}, node(1), node(2), nil, dbErr},
		{"ошибка чтения дверей", &graphRepo{doorsErr: dbErr}, node(1), node(2), nil, dbErr},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route, err := build(tt.repo, tt.start, tt.end, tt.waypoints...)
			require.ErrorIs(t, err, tt.want)
			require.Nil(t, route)
		})
	}

	repo := newGraph(5, conns...)
	repo.connsErr = dbErr
	_, err := build(repo, node(1), node(2))
	require.ErrorIs(t, err, dbErr)
}

type pair struct{ a, b uuid.UUID }

func loadCampus(t *testing.T) *graphRepo {
	t.Helper()
	raw, err := os.ReadFile("testdata/ulk05_graph.json")
	require.NoError(t, err)
	var graph struct {
		Nodes       []entities.Node       `json:"nodes"`
		Connections []entities.Connection `json:"connections"`
	}
	require.NoError(t, json.Unmarshal(raw, &graph))
	require.NotEmpty(t, graph.Connections)
	return &graphRepo{nodes: graph.Nodes, conns: graph.Connections}
}

// shortestDistances считает эталон алгоритмом Флойда — Уоршелла. Он не похож на Дейкстру
// из сервиса, поэтому не повторит её ошибку.
func shortestDistances(repo *graphRepo) func(a, b uuid.UUID) float64 {
	index := make(map[uuid.UUID]int, len(repo.nodes))
	for i, n := range repo.nodes {
		index[n.ID] = i
	}
	dist := make([][]float64, len(repo.nodes))
	for i := range dist {
		dist[i] = make([]float64, len(repo.nodes))
		for j := range dist[i] {
			if i != j {
				dist[i][j] = math.Inf(1)
			}
		}
	}
	for _, c := range repo.conns {
		i, j := index[c.FromID], index[c.ToID]
		dist[i][j] = math.Min(dist[i][j], c.Weight)
		dist[j][i] = dist[i][j]
	}
	for k := range dist {
		for i := range dist {
			for j := range dist {
				dist[i][j] = math.Min(dist[i][j], dist[i][k]+dist[k][j])
			}
		}
	}
	return func(a, b uuid.UUID) float64 { return dist[index[a]][index[b]] }
}

// TestBuildRoute_Campus проверяет маршруты на снимке настоящего графа УЛК-05.
func TestBuildRoute_Campus(t *testing.T) {
	repo := loadCampus(t)
	distance := shortestDistances(repo)

	edges := make(map[pair]float64, len(repo.conns)*2)
	for _, c := range repo.conns {
		edges[pair{c.FromID, c.ToID}] = c.Weight
		edges[pair{c.ToID, c.FromID}] = c.Weight
	}
	floors := make(map[uuid.UUID]uuid.UUID, len(repo.nodes))
	for _, n := range repo.nodes {
		floors[n.ID] = n.FloorID
	}
	var doors []uuid.UUID
	for _, n := range repo.byType(entities.NodeTypeDoor) {
		for _, c := range repo.conns {
			if c.FromID == n.ID || c.ToID == n.ID {
				doors = append(doors, n.ID)
				break
			}
		}
	}

	// Все 33 тысячи пар считаются слишком долго. Шаг 13 взаимно прост с числом дверей,
	// так что каждая дверь побывает и началом, и концом.
	const step = 13
	checked, crossFloor := 0, 0
	for i, start := range doors {
		for j := (i*7 + 1) % step; j < len(doors); j += step {
			end := doors[j]
			if start == end {
				continue
			}
			route, err := build(repo, start, end)
			require.NoError(t, err, "%s -> %s", start, end)
			require.NotEmpty(t, route)
			require.Equal(t, start, route[0].FromID)
			require.Equal(t, end, route[len(route)-1].ToID)

			visited := map[uuid.UUID]bool{start: true}
			for k, c := range route {
				if k > 0 {
					require.Equal(t, route[k-1].ToID, c.FromID, "маршрут прерывается")
				}
				weight, exists := edges[pair{c.FromID, c.ToID}]
				require.True(t, exists, "в графе нет ребра %s -> %s", c.FromID, c.ToID)
				require.InDelta(t, weight, c.Weight, weightDelta)
				require.False(t, visited[c.ToID], "маршрут дважды проходит через %s", c.ToID)
				visited[c.ToID] = true
			}
			require.InDelta(t, distance(start, end), total(route), weightDelta, "маршрут не кратчайший")

			checked++
			if floors[start] != floors[end] {
				crossFloor++
			}
		}
	}
	require.Greater(t, checked, 2000)
	require.Greater(t, crossFloor, 500)
}

// TestCampusGraph_FloorsAreJoinedOnlyByStairs: этаж меняется только через ребро между дверями
// двух лестниц, иначе маршрут «проваливался» бы сквозь перекрытие посреди коридора.
func TestCampusGraph_FloorsAreJoinedOnlyByStairs(t *testing.T) {
	repo := loadCampus(t)
	nodes := make(map[uuid.UUID]entities.Node, len(repo.nodes))
	for _, n := range repo.nodes {
		nodes[n.ID] = n
	}
	transitions := 0
	for _, c := range repo.conns {
		from, to := nodes[c.FromID], nodes[c.ToID]
		require.Positive(t, c.Weight)
		if from.FloorID == to.FloorID {
			continue
		}
		transitions++
		require.Equal(t, entities.NodeTypeDoor, from.Type)
		require.Equal(t, entities.NodeTypeDoor, to.Type)
	}
	require.Positive(t, transitions)
}
