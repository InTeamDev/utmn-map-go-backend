package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/search/entities"
	"github.com/InTeamDev/utmn-map-go-backend/internal/domain/search/repository"
)

func TestSearchObjectsWithDoors(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	building, object, door := uuid.New(), uuid.New(), uuid.New()

	mock.ExpectQuery(`FROM\s+objects o`).WithArgs(building, "101").WillReturnRows(
		sqlmock.NewRows([]string{"object_id", "object_type_id", "door_id", "preview"}).
			AddRow(object, 1, door, "101 (1 этаж)"),
	)
	got, err := repository.NewSearchRepository(db).SearchObjectsWithDoors(context.Background(), building, "101")
	require.NoError(t, err)
	require.Equal(t, []entities.SearchResult{
		{ObjectID: object, ObjectTypeID: 1, DoorID: door, Preview: "101 (1 этаж)"},
	}, got)

	dbErr := errors.New("db is down")
	mock.ExpectQuery(`FROM\s+objects o`).WillReturnError(dbErr)
	_, err = repository.NewSearchRepository(db).SearchObjectsWithDoors(context.Background(), building, "101")
	require.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}
