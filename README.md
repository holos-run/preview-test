# preview-test

A small app to test previews of pull requests. It has one page, which says
which commit runs.

To see a preview, change `message` in `main.go` in a branch of this repository
and open a pull request to `main`. `.holos/preview.yaml` says what the preview
runs, and a comment on the pull request says where it is.
