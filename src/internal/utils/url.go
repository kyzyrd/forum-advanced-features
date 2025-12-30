package utils

import (
	"errors"
	"strings"
)

//--------------------------------------------------------------------------------------|

func ExtractIDFromPath(path string, segmentIndex int) (int, error) {
	parts := strings.Split(path, "/")
	if len(parts) <= segmentIndex {
		return 0, errors.New("invalid URL structure")
	}

	id := ParseInt(parts[segmentIndex])
	if id == 0 {
		return 0, errors.New("invalid ID")
	}

	return id, nil
}
