// Package designfiles copies files from the storage of the Design service.
package designfiles

import (
	"context"

	"github.com/tuannm99/podzone/internal/mockup/config"
	"github.com/tuannm99/podzone/pkg/pds3"
)

type Copier struct {
	own     *pds3.Store
	designs *pds3.Store
}

func New(cfg config.Config, own *pds3.Store) *Copier {
	return &Copier{own: own, designs: own.In(cfg.DesignBucket)}
}

func (c *Copier) CopyDesign(ctx context.Context, designKey string, key string) error {
	return c.own.Copy(ctx, c.designs, designKey, key)
}
