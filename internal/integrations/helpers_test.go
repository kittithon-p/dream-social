package integrations_test

import (
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/store"
)

func storeArticleParams(ws, id uuid.UUID) store.IntgGetArticleParams {
	return store.IntgGetArticleParams{WorkspaceID: ws, ID: id}
}
