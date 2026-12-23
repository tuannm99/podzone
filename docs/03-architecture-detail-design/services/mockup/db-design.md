# Mockup DB Design

Parent: [Mockup Service](./README.md). Source: `internal/mockup/migrations/sql`.

One Postgres database `mockup` for all workspaces. Every table except the template ones
has `tenant_id`, and `store_id` where a store owns the row.

```mermaid
erDiagram
    mockup_templates ||--|{ mockup_template_sides : template_id
    mockup_templates ||--|{ mockup_template_views : template_id
    mockup_template_views ||--|{ mockup_view_surfaces : view
    mockup_template_sides ||--|{ mockup_view_surfaces : side
    mockup_templates ||--|{ mockup_template_colors : template_id
    mockup_templates ||--o{ design_revisions : template_id
    design_revisions ||--|{ design_placements : revision_id
    design_revisions ||--o{ revision_renders : revision_id
    render_jobs ||--o{ revision_renders : job_id
```

| Table | Content |
|---|---|
| `mockup_templates` | one version of a product: key, version, content hash, source, license. Unique `(key, version)` |
| `mockup_template_sides` | a place for a print: size in millimeters, `main_view`, `overlapping_sides` |
| `mockup_template_views` | a photo: kind, size, storage keys of its layers and of photos in a color of their own |
| `mockup_view_surfaces` | where a view shows a side: corners, keys of mask and displacement. Unique `(template_id, view, side)` |
| `mockup_template_colors` | name, tint |
| `design_revisions` | product, template version. `kept_at` is set when it passed the check for approval; its images then stay |
| `design_placements` | one row for each side, in millimeters, with name, storage keys, SHA-256 and size of the art. Unique `(revision_id, side)` |
| `render_jobs` | kind (`mockup` with a `view`, `print` with a `side`), status, attempts, lease, result. Unique `(tenant_id, input_hash)` |
| `revision_renders` | the jobs of a revision. Equal placements share their images |
| `render_turns` | when a job of each workspace was last taken, so that they take turns |

`design_revisions.product_id` is a logical reference to `products` in Backoffice.
Backoffice keeps revision ids in `products.approved_design_revision_id` and
`customer_order_lines.design_revision_id`.

`design_placements.design_id` is a logical reference to `designs` in the Design service. It is
never looked up, but it is a part of `render_jobs.input_hash`, so images from before that
service are found again.

A database from before ADR-0010 still has the table `designs`. Nothing reads it but
`design-admin move-designs`; a later migration drops it.

Migration 0004 turned sides and scenes of older templates into views: the photo of a side has the
name of the side, and a scene that name, `-` and its own, such as `front-worn`.
