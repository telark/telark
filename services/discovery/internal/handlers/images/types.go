package images

import (
	"github.com/telark/telark/services/discovery/internal/core/images"
	"github.com/telark/telark/services/discovery/internal/core/imageusage"
)

type compared struct {
	*imageusage.CompareData
	*images.CompareScans
}
