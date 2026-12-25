package entities

import "errors"

var (
	// ErrNodeNotFound — узла маршрута нет среди дверей и пересечений здания.
	ErrNodeNotFound = errors.New("node not found")
	// ErrRouteNotFound — узлы есть, но связями они не соединены.
	ErrRouteNotFound = errors.New("route not found")
)
