---
name: docs-change
description: Use when writing, changing, moving or reviewing any hand-written documentation or agent instructions in this repository (README files, docs/, chart and service READMEs, AGENTS.md, CONVENTIONS.md, SKILL.md files), and when a code or chart change makes a doc stale. Gives the single home of each concept, the rule for counts and defaults, where a new agent rule goes, and the link, anchor and stale-value checks to run before reporting done.
---

# Docs change

Goal: each fact is written once, in its home, matches the code, and every link to it resolves.

## 1. Find the home

Write the fact in its home. Everywhere else gets one sentence and a link, never a second explanation.

| Concept | Home |
|---|---|
| What Telark is, benefits, quick start, compatibility | `README.md` |
| First run, for GitHub readers | `docs/getting-started.md` |
| Product concepts, one screen | `docs/concepts.md` |
| Installing with the CLI and Helm, first admin, exposing the dashboard, uninstall | `docs/INSTALL.md` |
| Configuration by topic: bootstrap account, storage, analyzer, webhooks, network and security | `docs/CONFIGURATION.md` |
| Image inventory, registry metadata, vulnerability scanning and version comparison | `docs/IMAGES.md` |
| Upgrade procedure, backups, notes per version | `docs/UPGRADE.md` |
| Chart values, key by key | `charts/telark/README.md` (`VALUES.md` is the generated index) |
| CLI commands, flags, exit codes | `docs/CLI.md` |
| CRD schemas, change rules, migrations | `docs/CRDS.md` |
| Security guarantees, protocols, RBAC, bootstrap | `docs/security/README.md` (`SECURITY.md` is the summary and the reporting channel) |
| Architecture and flows | `docs/architecture.md`, `docs/architecture/` |
| Service internals, routes, env vars | `services/<svc>/README.md` |
| Build, test, make targets, coverage floors | `docs/testing/README.md` |
| Release process | `docs/PUBLISHING.md` |
| Coding standards | `CONVENTIONS.md` |
| Insight rule catalog and count, troubleshooting, backups, policy template catalog, task guides | The website, docs.telark.io |

If no row fits, extend the closest existing file. A new doc file needs the user's agreement.

## 2. Check the claim against the code

- Open the code, template or `values.yaml` key behind every claim you write or reword. Another doc is not evidence.
- For a flag, read the command's definition in `cmd/telark`. For a default, read `values.yaml` and any override in `modes/`. For a route or limit, read the handler.
- If the code and the doc disagree, fix the doc. If the code looks wrong, report it and leave it alone.

## 3. Write it

- State a count or a default in one place, its home. Elsewhere write it without the number ("the setup rules", "off by default" with a link), so a change needs one edit.
- A command that installs, upgrades or removes Telark shows the `telark` CLI first and Helm second. A setting is shown once, as YAML for `values.yaml`, not as a full command again, since both tools take it.
- The notes of every version in `docs/UPGRADE.md` use the same headings in the same order, and a long by-hand procedure sits at the end of its version, so an operator finds the steps that apply.
- Keep paragraphs to about three sentences. Use numbered steps for a procedure, a table for flags and keys, and one fact per bullet.
- Say what is true now. History belongs in the upgrade notes, and incident stories belong nowhere.
- When you cut text, check that its home holds every command, value, limit and caveat before you remove it.
- Renaming or removing a heading breaks inbound anchors. Grep for `#<old-anchor>` first. The website links to anchors here too, so name each changed heading in your report.
- The "Docs" section of `AGENTS.md` has the rules on names, placeholders, generated files and security docs.

The website mirrors `docs/CLI.md` and follows the upgrade notes in `docs/UPGRADE.md` at each release. Write both so they can be copied as they are: no links that only make sense inside the repository where a plain name would do.

## 4. Agent instructions

Put a new rule in the narrowest place that still loads when it is needed:

1. A step in a procedure, or detail for one kind of change: that skill.
2. UI work only: `ui/AGENTS.md`.
3. Every change, or authentication, security, CLI and upgrade work: root `AGENTS.md`.
4. A coding standard that people follow too: `CONVENTIONS.md`.

Search all four for the rule first and sharpen the existing line rather than adding another. Write the rule and the reason in one or two sentences, with no dates and no incident history. A new skill gets its row in the "Skills index" of `AGENTS.md`.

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

The link check prints nothing when all links resolve. Then:

- A chart README or `values.yaml` comment changed: `make helm-lint` passes, and `make values-docs` leaves no diff.
- The analyzer's model catalog changed: `make models-docs` leaves no diff.
- Read your own diff once for a lost fact. In the report, list what moved and where, the changed headings, and any claim you could not verify.
