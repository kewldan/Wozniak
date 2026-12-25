---
title: Development
description: Environment, daily commands, releases and work on this documentation.
---

The environment runs in a Dev Container.
[CONTRIBUTING.md](https://github.com/kewldan/Wozniak/blob/main/CONTRIBUTING.md)
walks through the setup on macOS, Windows and Linux and describes branches,
commits and pull requests.

| Task | Command |
|------|---------|
| Go tests | `make test` |
| End-to-end scenario | `make e2e` |
| Regenerate all code | `make generate` |
| Panel with demo data | `make web-dev` |
| Panel tests and lint | `cd web && bun run test && bun run lint` |
| Whole stack | `make up`, `make down` |
| This site | `make docs-dev` |

## Release

There are no versioned releases. `main` is protected and always deployable: a
change lands through a pull request with green CI, and a server is updated with
`git pull` and `docker compose up -d --build`, see the
[test stand](/Wozniak/dev/stand/#update). `jobrun` reports `git describe` as its
version.

## Documentation

The site is in `site/`, built with Astro Starlight. Pages for users are in
Russian under `src/content/docs/guide`, pages for developers are in English
under `src/content/docs/dev`.

```sh
cd site
bun install
bun run dev
```

- **Links** between pages start with `/Wozniak/`, the path on GitHub Pages. The
  build fails on a broken one.
- **Diagrams** are Mermaid code blocks.
- **Screenshots** come from the panel with demo data, in both themes. After a
  visible change of the panel run `make docs-screenshots` (needs Google Chrome)
  and commit the pictures. The numbered marks are set on the page, in
  `<Shot marks>`: check that they still point at the right place.

CI builds the site for every pull request. A push to `main` publishes it once
GitHub Pages is enabled in the repository settings with **GitHub Actions** as
the source.
