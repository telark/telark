package images

import (
	"context"
	"fmt"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

// listHealth adds each repository's score: the lowest of its versions, as the usage sampler wrote it last.
func (c *Collector) listHealth(ctx context.Context, rows []imagedata.RepositorySummary) error {
	names := make([]string, len(rows))
	for i := range rows {
		names[i] = rows[i].Repository
	}
	scores, err := c.health(ctx, names)
	for i := range scores {
		rows[i].Health = scores[i]
	}
	return err
}

// versionHealth adds each version's score and, after them, the repository's.
func (c *Collector) versionHealth(ctx context.Context, data *RepositoryData) error {
	fields := make([]string, len(data.Versions), len(data.Versions)+constants.DefaultAddValue)
	for i := range data.Versions {
		fields[i] = imagedata.RegistryField(data.Repository, data.Versions[i].Digest)
	}
	scores, err := c.health(ctx, append(fields, data.Repository))
	if err != nil {
		return err
	}
	for i := range data.Versions {
		data.Versions[i].Health = scores[i]
	}
	data.Health = scores[len(data.Versions)]
	return nil
}

func (c *Collector) health(ctx context.Context, fields []string) ([]*imagedata.Health, error) {
	if len(fields) == constants.DefaultInitValue {
		return nil, nil
	}
	values, err := c.settings.Redis.HMGet(ctx, imagedata.UsageHealthKey, fields...).Result()
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	out := make([]*imagedata.Health, len(values))
	for i, value := range values {
		out[i] = imagedata.DecodeHealth(value)
	}
	return out, nil
}
