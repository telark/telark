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
- Names, placeholders, generated files, security docs: `AGENTS.md` "Docs".

The website mirrors `docs/CLI.md` and follows `docs/UPGRADE.md` each release: write both copyable as-is, no repo-only links where a plain name would do.

## 4. Agent instructions

A new rule goes in the narrowest place that still loads when needed:

1. A procedure step, or detail for one kind of change: that skill.
2. UI work only: `ui/AGENTS.md`.
3. Every change, or authentication, security, CLI and upgrade work: root `AGENTS.md`.
4. A coding standard people follow too: `CONVENTIONS.md`.

Search all four first and sharpen the existing line rather than adding one. Rule and reason in one or two sentences, no dates, no incident history, and no "(user decision)" marker, in docs and code comments alike: state the reason instead. A new skill gets a row in `AGENTS.md` "Skills index".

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
