---
name: graph-explore-codebase
description: Use to map how the codebase is structured (modules, where a symbol lives, what calls what, execution flows), when the code-review-graph MCP server has this repository indexed.
---

# Explore the codebase with the graph

Goal: an accurate map of the part of the codebase your task touches (modules, entry points, call relationships, flows) before you read files in detail.

Check `list_graph_stats` first: it shows whether this repository is indexed and how current it is. If not indexed, or older than the code you're looking at, use ordinary search. The graph covers the shared Go packages under `internal/` (`api`, `kcore`, `x-ware`) too.

`get_minimal_context(task="…")` is a cheap start: stats, top communities and flows, suggested next tools. Where a tool accepts `detail_level`, start with `"minimal"`, then `"standard"`. Some server versions add a `_tool` suffix to these names (`query_graph_tool`).

| Question | Tools |
|---|---|
| Size, languages, freshness | `list_graph_stats` |
| High-level structure | `get_architecture_overview`, `list_communities`, `get_community` |
| Where a function or type lives | `semantic_search_nodes` |
| What a file contains | `query_graph` with `children_of` or `file_summary` |
| Callers, callees, imports | `query_graph` with `callers_of`, `callees_of`, `imports_of`, `importers_of` |
| Execution paths | `list_flows`, `get_flow` |
| Complexity hot spots | `find_large_functions` |

Work from broad (architecture) to narrow (one symbol's callers). The graph is a map, not the source: open the files before drawing conclusions or editing.
