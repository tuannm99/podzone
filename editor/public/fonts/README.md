# Fonts of the design editor

Each folder has the files of one font family with the letters of Vietnamese and other Latin
languages, and its license. All licenses (SIL Open Font License 1.1, Apache 2.0 for Roboto Slab)
allow commercial prints. The files come unchanged from the npm packages `@fontsource/<folder>`.

The list is in `src/core/fonts.json`. The server has the same one in
`internal/podzone/domain/design/art.go`, and a test there compares them. A font that designs use
must stay: without it they could not be printed again.
