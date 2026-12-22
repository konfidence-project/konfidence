# tools/lint

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Add a row to the check table of section 4 before you add a check.
- Prefer a built-in linter setting. Write an analyzer only for what no setting reaches.
- Start every finding with its spec section, such as `commands §10: a noun sets no RunE`.
- Edit `.golangci.yml` by hand. Every entry names its row of section 4.
- Name each analyzer `kden<subject>`, in a package of its own. Import nothing from the repository.
- Test each finding with one failing and one passing testdata package, through Ginkgo and `analysistest`.
