# Mockup DB Design

Parent: [Mockup Service](./README.md). Source: `internal/mockup/migrations/sql`.

One Postgres database `mockup` for all workspaces. Every table except the template ones
has `tenant_id`, and `store_id` where a store owns the row.

```mermaid
erDiagram
    mockup_templates ||--|{ mockup_template_sides : template_id
    mockup_templates ||--|{ mockup_template_colors : template_id
    mockup_templates ||--o{ design_revisions : template_id
    design_revisions ||--|{ design_placements : revision_id
    designs ||--o{ design_placements : design_id
    designs ||--o{ render_jobs : design_id
    design_revisions ||--o{ revision_renders : revision_id
    render_jobs ||--o{ revision_renders : job_id
```

| Table | Content |
|---|---|
| `mockup_templates` | one version of a product: key, version, content hash, source, license. Unique `(key, version)` |
| `mockup_template_sides` | size of the photo, print corners, print size, storage keys of the layers. `scenes` is a JSON list of more photos: name, corners, layers, photos of colors |
| `mockup_template_colors` | name, tint, own photos |
| `designs` | name, status (`uploading`, `checking`, `ready`, `rejected`), storage keys, SHA-256, size |
| `design_revisions` | product, template version. `kept_at` is set when it passed the check for approval; its images then stay |
| `design_placements` | one row for each side, in millimeters. Unique `(revision_id, side)` |
| `render_jobs` | kind (`check`, `mockup`, `print`), `scene` (empty for the main photo), status, attempts, lease, result. Unique `(tenant_id, input_hash)` |
| `revision_renders` | the jobs of a revision. Equal placements share their images |
| `render_turns` | when a job of each workspace was last taken, so that they take turns |

`design_revisions.product_id` is a logical reference to `products` in Backoffice.
Backoffice keeps revision ids in `products.approved_design_revision_id` and
`customer_order_lines.design_revision_id`.
