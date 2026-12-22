package catalog

import (
	"context"
	"slices"
	"strings"

	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	routingctx "github.com/tuannm99/podzone/internal/backoffice/domain/routing"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

type Interactor struct {
	repo     catalogctx.ProductRepository
	partners routingctx.PartnerDirectory
	designs  catalogctx.DesignRevisions
	ids      ddd.IDGenerator
	clock    ddd.Clock
}

var _ catalogctx.ProductUsecase = (*Interactor)(nil)

func NewInteractor(
	repo catalogctx.ProductRepository,
	partners routingctx.PartnerDirectory,
	designs catalogctx.DesignRevisions,
	ids ddd.IDGenerator,
	clock ddd.Clock,
) catalogctx.ProductUsecase {
	return &Interactor{repo: repo, partners: partners, designs: designs, ids: ids, clock: clock}
}

func (i *Interactor) ListProducts(
	ctx context.Context,
	storeID string,
	query collection.Query,
) (collection.Page[catalogctx.Product], error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, storeID)
	if err != nil {
		return collection.Page[catalogctx.Product]{}, err
	}
	return i.repo.ListPage(ctx, storeID, query.Normalize())
}

func (i *Interactor) GetProduct(ctx context.Context, storeID string, id string) (*catalogctx.Product, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, storeID)
	if err != nil {
		return nil, err
	}
	return i.repo.Get(ctx, storeID, id)
}

func (i *Interactor) CreateProduct(
	ctx context.Context,
	storeID string,
	content catalogctx.ProductContent,
) (*catalogctx.Product, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, storeID)
	if err != nil {
		return nil, err
	}
	id, err := i.ids.NewID("product")
	if err != nil {
		return nil, err
	}
	product, err := catalogctx.NewProduct(id.String(), storeID, content, i.newVariantID, i.clock.Now())
	if err != nil {
		return nil, err
	}
	if err := i.checkPreferredPartner(ctx, product.PreferredPartnerID); err != nil {
		return nil, err
	}
	if err := i.repo.Create(ctx, *product); err != nil {
		return nil, err
	}
	return product, nil
}

func (i *Interactor) UpdateProduct(
	ctx context.Context,
	cmd catalogctx.UpdateProductCmd,
) (*catalogctx.Product, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, cmd.StoreID)
	if err != nil {
		return nil, err
	}
	product, err := i.repo.Get(ctx, storeID, cmd.ID)
	if err != nil {
		return nil, err
	}
	if product.Version != cmd.Version {
		return nil, catalogctx.ErrProductStale
	}
	previousPartnerID := product.PreferredPartnerID
	if err := product.Edit(cmd.Content, i.newVariantID, i.clock.Now()); err != nil {
		return nil, err
	}
	// A partner that was deactivated later must not block other edits.
	if product.PreferredPartnerID != previousPartnerID {
		if err := i.checkPreferredPartner(ctx, product.PreferredPartnerID); err != nil {
			return nil, err
		}
	}
	return i.save(ctx, product)
}

func (i *Interactor) SetProductStatus(
	ctx context.Context,
	storeID string,
	id string,
	status string,
) (*catalogctx.Product, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, storeID)
	if err != nil {
		return nil, err
	}
	product, err := i.repo.Get(ctx, storeID, id)
	if err != nil {
		return nil, err
	}
	if err := product.ChangeStatus(status, i.clock.Now()); err != nil {
		return nil, err
	}
	return i.save(ctx, product)
}

func (i *Interactor) ApproveDesign(
	ctx context.Context,
	storeID string,
	id string,
	revisionID string,
) (*catalogctx.Product, error) {
	storeID, err := routingctx.RequiredStoreScope(ctx, storeID)
	if err != nil {
		return nil, err
	}
	tenantID, err := toolkit.GetTenantID(ctx)
	if err != nil {
		return nil, err
	}
	product, err := i.repo.Get(ctx, storeID, id)
	if err != nil {
		return nil, err
	}
	colors, err := product.ActiveColors()
	if err != nil {
		return nil, err
	}
	problems, err := i.designs.CheckRevision(ctx, catalogctx.DesignRevisionCheck{
		TenantID: tenantID, StoreID: storeID, ProductID: product.ID, RevisionID: revisionID, Colors: colors,
	})
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return nil, &shared.PreconditionError{Message: strings.Join(problems, "; ")}
	}
	product.ApproveDesign(revisionID, i.clock.Now())
	// The version refuses this when the variants changed since they were checked.
	return i.save(ctx, product)
}

func (i *Interactor) save(ctx context.Context, product *catalogctx.Product) (*catalogctx.Product, error) {
	if err := i.repo.Update(ctx, *product); err != nil {
		return nil, err
	}
	product.Version++
	return product, nil
}

func (i *Interactor) checkPreferredPartner(ctx context.Context, partnerID string) error {
	if partnerID == "" {
		return nil
	}
	tenantID, err := toolkit.GetTenantID(ctx)
	if err != nil {
		return err
	}
	partners, err := i.partners.ListActivePartners(ctx, tenantID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(partners, func(partner routingctx.PartnerRoutingProfile) bool {
		return partner.ID == partnerID
	}) {
		return catalogctx.ErrPartnerNotFound
	}
	return nil
}

func (i *Interactor) newVariantID() (string, error) {
	id, err := i.ids.NewID("variant")
	return id.String(), err
}
