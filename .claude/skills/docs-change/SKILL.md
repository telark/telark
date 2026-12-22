---
name: docs-change
description: Use when writing, changing, moving or reviewing any hand-written documentation or agent instructions in this repository (README files, docs/, chart and service READMEs, AGENTS.md, CONVENTIONS.md, SKILL.md files), and when a code or chart change makes a doc stale. Gives the single home of each concept, the rule for counts and defaults, where a new agent rule goes, and the link, anchor and stale-value checks to run before reporting done.
---

# Docs change

Each fact written once, in its home, matching the code, every link to it resolving.

## 1. Find the home

Elsewhere: one sentence and a link, never a second explanation.

| Concept | Home |
|---|---|
| What Telark is, benefits, quick start, compatibility | `README.md` |
| First run (GitHub readers) | `docs/getting-started.md` |
| Product concepts, one screen | `docs/concepts.md` |
| CLI and Helm install, first admin, exposing the dashboard, uninstall | `docs/INSTALL.md` |
| Configuration by topic: bootstrap account, storage, analyzer, webhooks, network, security | `docs/CONFIGURATION.md` |
| Image inventory, registry metadata, vulnerability scanning, version comparison | `docs/IMAGES.md` |
| Upgrade procedure, backups, per-version notes | `docs/UPGRADE.md` |
| Chart values, key by key | `charts/telark/README.md` (`VALUES.md` = generated index) |
| CLI commands, flags, exit codes | `docs/CLI.md` |
| CRD schemas, change rules, migrations | `docs/CRDS.md` |
| Security guarantees, protocols, RBAC, bootstrap | `docs/security/README.md` (`SECURITY.md` = summary and reporting channel) |
| Architecture and flows | `docs/architecture.md`, `docs/architecture/` |
| Service internals, routes, env vars | `services/<svc>/README.md` |
| Build, test, make targets, coverage floors | `docs/testing/README.md` |
| Release process | `docs/PUBLISHING.md` |
| Coding standards | `CONVENTIONS.md` |
| Insight rule catalog and count, troubleshooting, backups, policy template catalog, task guides | The website, docs.telark.io |

No row fits: extend the closest file. A new doc file needs the user's agreement.

## 2. Check the claim against the code

- Open the code, template or `values.yaml` key behind every claim you write or reword; another doc is not evidence. Flag: its definition in `cmd/telark`. Default: `values.yaml`. Route or limit: the handler.
- Code and doc disagree: fix the doc. Code looks wrong: report it, leave it.

## 3. Write it

- A count or default lives only in its home; elsewhere no number ("the setup rules", "off by default" with a link), so a change is one edit.
- Install, upgrade or remove commands: Helm first, `telark` CLI second, separate blocks (non-CLI users start from a known command). A setting shows once, as `values.yaml` YAML (both tools take it), not as another full command.
- Every version's notes in `docs/UPGRADE.md` use the same headings in the same order; a long by-hand procedure goes at the end of its version, so operators find what applies.
- Paragraphs of about three sentences; numbered steps for procedures, tables for flags and keys, one fact per bullet.
- Say what is true now. History goes in upgrade notes; incident stories nowhere.
- Before cutting text, check its home holds every command, value, limit and caveat.
- Renaming or removing a heading breaks inbound anchors (the website links here too): grep `#<old-anchor>` first; name each changed heading in your report.
- For a new or changed chart value or flag, the `helm-chart-change` skill lists the docs that change with it.
- User docs use the literal `telark` names and labels, with no "if you changed app.name, replace…" caveats. Operational procedures (uninstall teardown, for example) are copy-paste command blocks in the docs, not scripts.
- Shipped files (docs, code comments, docstrings, test fixtures) never contain a personal email address or a real person's name. Contact, maintainer, disclosure and bootstrap-admin fields use `contact@telark.io`; examples and tests use `test@example.com`, never a person-like placeholder. The repositories and charts are public; a comment ships as publicly as a README.
- Reusable guideline and checklist docs stay feature-agnostic: the general mechanism, not one feature's keys, names or scenarios.
- Generated files are regenerated, never edited: `VALUES.md` (`make values-docs`) and `CHANGELOG.md` (the release workflow prepends each version's section with git-cliff; `make changelog` previews it).
- `docs/security/` changes in the same diff as any change to authentication, authorization, RBAC, service identities or admission policies.
- A new admission policy or RBAC limit refuses commands the docs may still give: grep `docs/`, the chart and service READMEs, the website and `.claude/skills/` for the `kubectl` writes it now blocks (`patch`, `exec`, `create token`…) and replace each in the same change.

The website mirrors `docs/CLI.md` and follows `docs/UPGRADE.md` each release: write both copyable as-is, no repo-only links where a plain name would do.

## 4. Agent instructions

A new rule goes in the narrowest place that still loads when needed:

1. A rule or procedure step for one kind of change (authentication, security, CLI and upgrade work included): that area's skill. Past about 12 KB, move a part into a file under its `references/` and link it.
2. Every UI change, whatever it touches: `ui/AGENTS.md` (at most 6 KB).
3. Every change in the repository: root `AGENTS.md` (at most 9 KB, since every session loads it).
4. A coding standard people follow too: `CONVENTIONS.md`.

Search all four first and sharpen the existing line rather than adding one. Rule and reason in one or two sentences, no dates, no incident history, and no "(user decision)" marker, in docs and code comments alike: state the reason instead. A new skill's `description` starts with "Use when" and names its paths and tasks, and it gets a row in the "Read before you edit" table of root `AGENTS.md`, or of `ui/AGENTS.md` for UI work.

**Learn from every finding.** When a review, a QA tool (SonarCloud, Codecov, CI) or the user flags a defect, fix it and, in the same change, add the rule that prevents it in the narrowest home that loads for that work (a skill, `ui/AGENTS.md`, `docs/testing/README.md`; root `AGENTS.md` only when it applies to every change). State the rule and its why, not the incident. A rule overlapping an existing one replaces it or points to it; a change that retires a pattern a rule or skill names updates those mentions in the same diff. Sweep the repo for every form a new rule names, and fix each breach in the same change or list it in your report.

## 5. Before reporting done

From the repository root:

```sh
# relative links and anchors in every tracked or new Markdown file
python3 - <<'PY'
import re, subprocess
from pathlib import Path
files = sorted(set(subprocess.run(["git", "ls-files", "-co", "--exclude-standard", "*.md"], capture_output=True, text=True, check=True).stdout.splitlines()))
def prose(p): return re.sub(r"^ *(```|~~~).*?^ *\1", "", p.read_text(), flags=re.S | re.M)
def anchors(p):
    seen, out = {}, set(re.findall(r'(?:id|name)="([^"]+)"', p.read_text()))
    for h in re.findall(r"^#{1,6} +(.+?) *#*$", prose(p), re.M):
        h = re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", h).lower()
        s = re.sub(r"[^\w\- ]", "", h).replace(" ", "-")
        n = seen.get(s, 0); seen[s] = n + 1
        out.add(f"{s}-{n}" if n else s)
    return out
for f in map(Path, files):
    if not f.exists(): continue
    for link in re.findall(r"\]\(([^)\s]+)\)", re.sub(r"`[^`\n]*`", "", prose(f))):
        if re.match(r"[a-z]+:", link): continue
        path, _, frag = link.partition("#")
        t = f.parent / path if path else f
        if not t.exists() or (frag and t.suffix == ".md" and frag not in anchors(t)): print(f"{f}: {link}")
PY

# every remaining copy of a count, default or name you changed, for example:
git grep -nE '[0-9]+ ([a-z-]+ )?rules' -- '*.md'
git grep -n '<old value, flag or heading>'
```

The link check prints nothing when all resolve. Then:

- Chart README or `values.yaml` comment changed: `make helm-lint` passes, `make values-docs` leaves no diff.
- Analyzer model catalog changed: `make models-docs` leaves no diff.
- Read your diff once for a lost fact. Report what moved where, changed headings, any claim you couldn't verify.
