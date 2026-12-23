# Fonts of the design editor

Each folder has the files of one font family with the letters of Vietnamese and other Latin
languages, and its license. All licenses (SIL Open Font License 1.1, Apache 2.0 for Roboto Slab)
allow commercial prints. The files come unchanged from the npm packages `@fontsource/<folder>`.

The list is in `src/app/features/backoffice/design/editor/core/fonts.json`. The Design service has
the same one in `internal/design/domain/art.go`, and a test compares them. A font that designs use
must stay: without it they could not be printed again.
