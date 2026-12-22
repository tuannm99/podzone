-- The approved design of a product and the one an order line was sold with. The ids
-- belong to the Mockup service. See docs/09-pzep/PZEP-0026-mockup-platform.md.

ALTER TABLE products ADD COLUMN approved_design_revision_id TEXT NULL;
ALTER TABLE customer_order_lines ADD COLUMN design_revision_id TEXT NULL;
