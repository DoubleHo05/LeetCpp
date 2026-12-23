# Workspace API

Workspace routes use demo bearer accounts. `GET /workspace` returns the role, classes and visible labs. Admin sees all labs, each TA sees assigned classes and students see labs already open in their enrolled classes.

- `GET /labs/{labId}/my-submissions` lists the authenticated student's submissions.
- `GET /labs/{labId}/staff-submissions` lists submission metadata for a TA assigned to the class or an Admin.
- `GET /labs/{labId}/staff-submissions/{submissionId}` returns the submission metadata, source text and judge results under the same staff authorization. A submission outside the selected lab returns 404.

The workspace uses the [main PA05 publishing and appeal contract](pa5-appeals.md). Apply the current migrations with `go run ./cmd/migrate` before starting the API.
