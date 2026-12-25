package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/search/entities"
	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/search/service"
)

type repoStub struct {
	calls   int
	results []entities.SearchResult
	err     error
}

func (r *repoStub) SearchObjectsWithDoors(context.Context, uuid.UUID, string) ([]entities.SearchResult, error) {
	r.calls++
	return append([]entities.SearchResult(nil), r.results...), r.err
}

func object(id byte, preview string) entities.SearchResult {
	return entities.SearchResult{ObjectID: uuid.UUID{15: id}, Preview: preview}
}

func TestSearch_SortedByPreviewThenID(t *testing.T) {
	repo := &repoStub{results: []entities.SearchResult{object(3, "102"), object(2, "101"), object(1, "101")}}
	want := []entities.SearchResult{object(1, "101"), object(2, "101"), object(3, "102")}
	search := service.NewSearchService(repo)
	req := entities.SearchRequest{BuildingID: uuid.New(), Query: "10"}

	for range 2 {
		got, err := search.Search(context.Background(), req)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
}

func TestSearch_Cache(t *testing.T) {
	repo := &repoStub{results: []entities.SearchResult{object(1, "101")}}
	search := service.NewSearchService(repo)
	building := uuid.New()

	tests := []struct {
		name  string
		req   entities.SearchRequest
		calls int
	}{
		{"первый запрос", entities.SearchRequest{BuildingID: building, Query: "101"}, 1},
		{"повтор из кэша", entities.SearchRequest{BuildingID: building, Query: "101"}, 1},
		{"другая строка", entities.SearchRequest{BuildingID: building, Query: "102"}, 2},
		{"другое здание", entities.SearchRequest{BuildingID: uuid.New(), Query: "101"}, 3},
	}
	for _, tt := range tests {
		_, err := search.Search(context.Background(), tt.req)
		require.NoError(t, err)
		require.Equal(t, tt.calls, repo.calls, tt.name)
	}
}

func TestSearch_ErrorIsNotCached(t *testing.T) {
	dbErr := errors.New("db is down")
	repo := &repoStub{err: dbErr}
	search := service.NewSearchService(repo)

	_, err := search.Search(context.Background(), entities.SearchRequest{Query: "101"})
	require.ErrorIs(t, err, dbErr)

	repo.err, repo.results = nil, []entities.SearchResult{object(1, "101")}
	got, err := search.Search(context.Background(), entities.SearchRequest{Query: "101"})
	require.NoError(t, err)
	require.Len(t, got, 1)
}
