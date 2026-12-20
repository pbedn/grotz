# Repository instructions

- After every code change, run the relevant automated tests before reporting completion. For this Go project, run `go test ./...` unless the change is limited to documentation or another narrower test command is clearly more appropriate.
- Report test failures and any environment limitation that prevents tests from running.
- For each app update, bump the app version in `internal/appinfo/version.go`, add the matching AppStream release entry in `packaging/flatpak/org.grotz.Grotz.metainfo.xml`, and add a corresponding entry to `CHANGELOG.md`. For minor updates, increment only the final numeric component (for example, `0.2.0` to `0.2.1`).
