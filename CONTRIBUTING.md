# Contributing to vouch

Thanks for taking the time to contribute. vouch is small on purpose: one binary, no network calls, explicit evidence only.

## Ways to help

- **Report a bug** with the bug template. Include the `vouch version`, your OS, the command you ran, and whether the repository uses a shallow clone.
- **Improve detection** by adding agent identities or trailers. This is the most useful code contribution.
- **Add adapters**: review platforms (GitLab, Gitea, Forgejo) and mutation-test runners (Stryker, mutmut, PIT) are the next milestones.
- **Argue about the metric** in [#1](https://github.com/yuan-of-code/vouch/issues/1). A better definition of "verified" is worth more than a feature.

## Development

Requires Go 1.24+ and Git.

```bash
git clone https://github.com/yuan-of-code/vouch
cd vouch
go build -o vouch .
go test ./...
go vet ./...
```

Try it against a real repository:

```bash
./vouch scan /path/to/repo
./vouch report /path/to/repo -o report.html
```

## Rules that keep the metric defensible

1. **Explicit signals only.** Never add "this looks AI-generated" heuristics. Provenance comes from identity, trailers, or markers.
2. **Automation bots are not agents.** Renovate, dependabot, github-actions and release bots must stay out of agent attribution.
3. **No network calls, no telemetry.** The tool must work offline.
4. **Every new signal needs a test.** Add a case to `internal/scan/detect_test.go`.
5. **Be honest in output.** If a metric has a limit, say it in the report and the README.

## Adding an agent identity

1. Add the key and display name to `agentKeys` in `internal/scan/scan.go`.
2. Add the matching identity and email to `knownAgents` in `main.go` (used by `vouch mark`).
3. Add test cases for both a positive and a negative match.
4. Update the list in `README.md`.

## Pull requests

- Keep changes focused; one concern per PR.
- Describe what changed, why, and how you tested it.
- If you change a flag, a metric, or the report, update `README.md` in the same PR.

By participating, you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).
