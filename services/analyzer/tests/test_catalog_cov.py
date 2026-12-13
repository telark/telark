"""Checks for the model catalog: the file's rules, the license and pull decisions and the generated docs.

Run: python -m pytest tests/test_catalog_cov.py
"""

import json
import os
import sys
from pathlib import Path

import pytest
from pydantic import ValidationError

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from core import catalog as C  # noqa: E402
from core.config import mib  # noqa: E402

ROOT = Path(__file__).resolve().parents[3]
DIGEST = "sha256:" + "a" * 64
DEFAULT = C.DEFAULT_ANALYZER_MODEL
PROFILES = [{"name": "small", "memoryMiB": 2048, "set": ["a=1"]}, {"name": "gpu", "memoryMiB": 1024, "gpu": True, "set": []}]


def _entry(tag, category, status="available", digest=DIGEST, **extra):
    sized = {"sizeBytes": 1, "needs": {"memoryMiB": 1}} if digest else {}
    return {"tag": tag, "license": {"name": "L", "category": category}, "status": status, "digest": digest,
            **sized, **extra}


def _catalog(*entries):
    return C.Catalog.model_validate({"profiles": PROFILES, "models": [_entry(DEFAULT, 2), *entries]})


@pytest.mark.parametrize("category,status,digest,pullable,warning", [
    (1, "available", DIGEST, True, ""),
    (2, "available", DIGEST, True, ""),
    (2, "deprecated", DIGEST, True, ""),
    (2, "deprecated", "", False, ""),
    (2, "blocked", DIGEST, False, ""),
    (3, "available", DIGEST, False, "This model's license has custom terms. Review them before use."),
    (4, "blocked", "", False, "This model's license does not allow commercial use."),
])
def test_each_status_and_category(category, status, digest, pullable, warning):
    entry = _catalog(_entry("m:1", category, status, digest)).get("m:1")
    assert (entry.pullable, entry.warning) == (pullable, warning)


@pytest.mark.parametrize("models,error", [
    ([_entry(DEFAULT, 2, digest="")], "the default model must be a pullable catalog entry"),
    ([_entry("other:1", 2)], "the default model must be a pullable catalog entry"),
    ([_entry(DEFAULT, 2), {"tag": "m:1", "license": {"category": 2}, "status": "available", "digest": DIGEST}],
     "an entry with a digest needs sizeBytes and needs"),
    ([_entry(DEFAULT, 2), _entry("m:1", 2, status="retired")], "status"),
    ([_entry(DEFAULT, 2), _entry("m:1", 5)], "category"),
    ([_entry(DEFAULT, 2), _entry("M 1", 2)], "tag"),
    ([_entry(DEFAULT, 2), _entry("m:1", 2, digest="sha256:short")], "digest"),
])
def test_a_broken_catalog_fails_to_load(tmp_path, models, error):
    path = tmp_path / "catalog.json"
    path.write_text(json.dumps({"profiles": PROFILES, "models": models}))
    with pytest.raises(ValidationError, match=error):
        C.load(path)


def test_find_covers_every_tag_of_a_model_listed_without_one():
    catalog = _catalog(_entry("exaone3.5", 4, "blocked", ""), _entry("m:1", 2))
    assert catalog.find("m:1").tag == "m:1"
    assert catalog.find("exaone3.5:7.8b").tag == catalog.find("exaone3.5").tag == "exaone3.5"
    assert catalog.find("m:2") is None
    assert catalog.get("exaone3.5:7.8b") is None


@pytest.mark.parametrize("memory,gpu,want", [
    (2048, False, "small"), (2049, False, "gpu"), (1, True, "gpu"), (None, False, "gpu"),
])
def test_profile_for_is_the_first_that_holds_the_need(memory, gpu, want):
    assert _catalog().profile_for(memory, gpu) == want
    assert C.Catalog.model_validate({"profiles": PROFILES[:1], "models": [_entry(DEFAULT, 2)]}).profile_for(
        4096, True) == ""


def test_shipped_catalog():
    assert [p.name for p in C.CATALOG.profiles] == ["tiny", "cpu4", "cpu8", "gpu"]
    # No pullable tag is a moving alias, and nothing with a category 3 or 4 license has a digest to pull.
    for entry in C.CATALOG.models:
        assert entry.pullable == bool(entry.digest), entry.tag
        assert (entry.status == "blocked") == (entry.license.category == 4), entry.tag


@pytest.mark.parametrize("size,want", [(708_000_000, "708 MB"), (1_400_000_000, "1.4 GB"), (999_999_999, "1000 MB")])
def test_human_size(size, want):
    assert C.human_size(size) == want


def test_docs_render_from_the_catalog(tmp_path):
    catalog = _catalog(_entry("m:1", 1, note="Note"), _entry("old:1", 2, "deprecated", ""),
                       _entry("exaone3.5", 4, "blocked", ""), _entry("codestral", 4, "blocked", ""))
    readme, notices = tmp_path / "README.md", tmp_path / "NOTICES.md"
    readme.write_text("before\n<!-- models:start -->\nstale\n<!-- models:end -->\nafter\n")
    notices.write_text("| a | b | c |\n| Analyzer models | stale |\n| z | y | x |\n")
    C.write_docs(readme, notices, catalog)
    assert readme.read_text() == (
        "before\n<!-- models:start -->\n"
        "| Model | License | Download | Memory | ID | Note |\n|---|---|---|---|---|---|\n"
        f"| `{DEFAULT}` | L | 0 MB | 0.0 GiB | `aaaaaaaaaaaa` |  |\n"
        "| `m:1` | L | 0 MB | 0.0 GiB | `aaaaaaaaaaaa` | Note |\n\n"
        "Never pulled, and checking one in Settings shows a license warning: `exaone3.5` (L), `codestral` (L).\n"
        "<!-- models:end -->\nafter\n")
    assert notices.read_text() == (
        f"| a | b | c |\n| Analyzer models | the Ollama registry, at runtime | The catalog models (`{DEFAULT}`, "
        "`m:1`) are L. A tag you type can carry other terms, and the analyzer warns about the non-commercial ones "
        "(`exaone3.5`, `codestral`). |\n| z | y | x |\n")


def test_shipped_docs_match_the_catalog(tmp_path):
    """A catalog change without `make models-docs` fails here."""
    sources = (ROOT / "charts/telark/README.md", ROOT / "THIRD-PARTY-NOTICES.md")
    copies = [tmp_path / source.name for source in sources]
    for source, copy in zip(sources, copies):
        copy.write_text(source.read_text())
    C.write_docs(*copies)
    assert [copy.read_text() for copy in copies] == [source.read_text() for source in sources]


@pytest.mark.parametrize("quantity,want", [
    ("", None), ("  ", None), ("1536Mi", 1536), ("6Gi", 6144), ("1.5Gi", 1536), ("1Ti", 1048576),
    ("2097152Ki", 2048), ("2G", 1907), ("500M", 476), ("1048576k", 1000), ("1T", 953674), ("2097152", 2),
])
def test_runtime_quantities_in_mib(quantity, want):
    assert mib(quantity) == want


def test_a_quantity_that_is_no_number_fails_the_start():
    with pytest.raises(ValueError):
        mib("lots")
