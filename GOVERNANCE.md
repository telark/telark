# Governance

Roles and decisions, modeled on the [CNCF contributor ladder](https://github.com/cncf/project-template/blob/main/CONTRIBUTOR_LADDER.md). Everyone follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## Roles

| Role | Entry | Rights and duties |
|---|---|---|
| **Contributor** | Anyone who opens issues or PRs, comments or reviews, following [CONTRIBUTING.md](CONTRIBUTING.md) and [CONVENTIONS.md](CONVENTIONS.md) | Non-binding review. Keep PRs surgical and CI green |
| **Reviewer** of a `CODEOWNERS` area (e.g. `/services/auth`, `/charts`) | ≥ 8 merged non-trivial PRs to the area over ≥ 2 months, shown understanding, a Maintainer's nomination PR to `CODEOWNERS` with no Maintainer objection within 5 business days | Review counts toward approval; cannot merge. Kept by reviewing every few weeks |
| **Maintainer** | Reviewer for ≥ 3 months with sustained quality reviews and one substantial feature or subsystem shipped; nominated by a Maintainer, approved by a majority of Maintainers (nominee abstains) | Merge, release, approve promotions, vote on governance. Uphold conventions and CI gates, triage, mentor, handle security reports ([SECURITY.md](SECURITY.md)) |
| **Emeritus** | Maintainer stepping back, or 6 months without reviews or merges | Write access removed, still listed. May return via the Maintainer criteria, possibly fast-tracked |

## Decision making

- **Default:** lazy consensus: a change proceeds unless a Maintainer objects.
- **Code:** a PR merges with ≥ 1 Maintainer approval, green CI and no open objection.
- **Contested changes, amendments to this file, the license, release policy:** Maintainer majority vote; a tie keeps the status quo.
- **Security issues:** privately per [SECURITY.md](SECURITY.md), never in a public issue.
- **Maintainers** join by a PR to this file and `CODEOWNERS`; they leave on request, or by majority vote for Code of Conduct violations or inactivity, becoming Emeritus.

## Maintainers

| Name | GitHub | Areas |
|---|---|---|
| telark | [@hourki](https://github.com/hourki) | all (`CODEOWNERS`), founding maintainer |

*Emeritus:* none.
