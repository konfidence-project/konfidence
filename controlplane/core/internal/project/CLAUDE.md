# controlplane/core/internal/project

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `project` owns `project.project`, `project.last_project`, and `ProjectService`. It exports `id`, `organisation_id`, `name`, and `images`.
- `images` is `COPY` by default, or `SOURCE`. A switch counts from the next build, and the Registries page changes it.
- Names are not unique (D-638). A rename keeps the ID, and only the ID finds a project.
- A project of another organisation, or one the caller cannot read, answers `not_found` (D-639).
- `ListProjects` holds only projects with `project.read`, ordered by name, then ID. Its filter field is `text :`.
- `CreateProject` runs its insert inside `request.Do`. `UpdateProject` takes the etag and the mask `name`, `description`, or `images`.
- `GetLandingProject` returns the last project while the caller reads it, else the first readable one, else nothing.
- Use reasons of `ApiErrorReason` only. Log IDs only. Never log a name or a description.
- P4b deletes no project (D-777).
- Test outcomes through the public API, as section 10 lists.
