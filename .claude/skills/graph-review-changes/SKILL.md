---
name: graph-review-changes
description: Use for a risk-ranked review of a diff or branch (what changed, what it affects, whether it is tested), when the code-review-graph MCP server has this repository indexed.
---

# Review changes with the graph

Goal: a review that ranks the changes by risk, shows what each one affects, says whether it is tested, and ends with a merge recommendation.

Confirm with `list_graph_stats` that the graph covers this repository and is current, else review from `git diff` and ordinary search. `detail_level="minimal"` keeps answers compact.

| Need | Tools |
|---|---|
| Risk-scored summary of the diff | `detect_changes` (for a branch, set `base` to `git merge-base main HEAD`) |
| Source snippets to review | `get_review_context` |
| Impacted execution paths | `get_affected_flows` |
| Tests covering a changed function | `query_graph` with `tests_for` |
| Blast radius | `get_impact_radius` |

Tests in this repository live apart from the code (`services/<svc>/internal/tests/<area>/`, `services/analyzer/tests/`); when `tests_for` finds nothing, look there before calling a change untested. For untested changes, suggest specific test cases.

Also check the diff against `AGENTS.md` and the skills it names for the changed paths: version fields untouched, docs updated in the same change, tests in the right place, constants instead of literals.

## Output

Findings grouped by risk (high, medium, low), each with what changed and why it matters, its test coverage status and suggested improvements. End with an overall merge recommendation.
