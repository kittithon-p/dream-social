# Contributing

Issues and pull requests are welcome in English or Thai.

- **Bugs:** say what you did, what you expected and what happened, with the version (shown at `/readyz`). Remove tokens, passwords and private content from logs and screenshots.
- **Larger changes:** open an issue first, so we can agree on the approach.
- **Code:** read [AGENTS.md](AGENTS.md) for the rules every change follows. Run `make lint test web-check` before you open a pull request. Behaviour changes need a test.
- **Disk space:** tests with the race detector fill Go's build cache fast; after many runs across branches it can pass 100 GB (`du -sh "$(go env GOCACHE)"`). `make clean-cache` empties it; the next build is just slower. While working, test the packages you changed and keep the full run for the end.
- **Platforms:** describe only what a platform's official documentation says, with a link. Tests use simulated servers and must never post to a real account.
- **Examples and defaults:** keep them neutral. Dream Social is for everyone, so nothing may assume a particular brand, country or industry.

By contributing you agree that your contribution is released under the project's [licence](LICENSE.md).
