package vertexai

import (
	"errors"
	"log"
	"strings"

	"google.golang.org/api/googleapi"
)

func transformVertexAIDatasetVersionReadError(err error) error {
	var gErr *googleapi.Error
	if errors.As(err, &gErr) {
		if gErr.Code == 400 && strings.Contains(gErr.Message, "DatasetVersion (") && strings.Contains(gErr.Message, " is missing.") {
			// Reading a missing or deleted DatasetVersion under an existing Dataset returns
			// HTTP 400 FAILED_PRECONDITION instead of 404. Remap the code so
			// HandleNotFoundError clears state on out-of-band deletion.
			log.Printf("[DEBUG] Transformed VertexAIDatasetVersion read error from 400 to 404")
			gErr.Code = 404
		}
		return gErr
	}

	return err
}
