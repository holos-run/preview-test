# preview-test

A small app to test previews of pull requests. It has one page, which says
which commit runs.

To see a preview, change `message` in `main.go` in a branch of this repository
and open a pull request to `main`. `.holos/preview.yaml` says what the preview
runs, and a comment on the pull request says where it is.

## Its data

The previews share a database for each version of the schema (`shared` in
`.holos/preview.yaml`). `migrations/` has the schema, and the workflow puts its version
in the image's label. The page shows which database a preview has, as whom it is
signed in there, and what the database answers when the preview tries to change the
schema.

The check of production looks at pull requests here too.
