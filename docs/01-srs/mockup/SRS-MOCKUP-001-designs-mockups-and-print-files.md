# SRS-MOCKUP-001 Designs, Mockups And Print Files

Parent: [Podzone SRS](../podzone-srs.md) · [Traceability Matrix](../traceability-matrix.md)

The system shall let a store put its designs on a product, and make the mockup images
and print files itself.

- A design is a PNG with sRGB color, at most 50 MB and 100 million pixels. Any other
  file is refused with the reason.
- A design is placed in millimeters on a side of a product template. One side has at
  most one design. The print area cuts what extends past it.
- Saving a placement makes a revision, which never changes.
- The mockup and the print file come from the same placement. A print file has the
  exact size of the print area at 300 DPI and a transparent background.
- A side can have more photos, such as a shirt as it is worn. Each of them gives one more
  mockup in every color, from the same placement.
- A revision can be approved for a product only when the template shows the color of
  every active variant, all images are ready, and no side is below the minimum
  resolution.
- A revision has its own copy of the art. Nothing that happens to a design later changes
  its images.
- An order line keeps the revision that was approved when the order was placed.
- A product without an approved design can be ordered. Its lines have no print file.
- A template cannot be imported without the source and license of its photos.
- A workspace cannot reach designs, revisions or files of another one.

Linked docs:

- [PZEP-0026](../../09-pzep/PZEP-0026-mockup-platform.md)
- [PZEP-0028](../../09-pzep/PZEP-0028-mockup-views-and-design-editor.md)
- [Design service](../../03-architecture-detail-design/services/design/README.md)
- [Mockup service](../../03-architecture-detail-design/services/mockup/README.md)
