package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheHealthCheckResponds(t *testing.T) {
	tests.New(t).Get("/up").AssertOK()
}

func TestTheHomePageRenders(t *testing.T) {
	tests.New(t).Get("/").AssertOK().AssertInertia("Home")
}
