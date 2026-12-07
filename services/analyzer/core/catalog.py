"""The model catalog (catalog.json): every tag Telark knows, with its license, digest, size and needs.

The pull allowlist, validate(), GET runtime/models and the docs' model table all read this one file,
and write_docs() renders the table and the notices row from it.
"""

from __future__ import annotations

from pathlib import Path
from typing import Literal

from pydantic import BaseModel, Field, model_validator

from core.constants import (
    BYTES_PER_GB,
    BYTES_PER_MB,
    CATALOG_ERROR_DEFAULT,
    CATALOG_ERROR_PULLABLE,
    CATALOG_FILE,
    DEFAULT_ANALYZER_MODEL,
    DIGEST_ID_LENGTH,
    DIGEST_PATTERN,
    DIGEST_PREFIX,
    DOC_LIST_SEPARATOR,
    DOC_TAG,
    LICENSE_CATEGORY_OPEN_SOURCE,
    LICENSE_CATEGORY_PERMISSIVE,
    LICENSE_CATEGORY_UNSUITABLE,
    LICENSE_WARNINGS,
    MIB_PER_GIB,
    MODEL_NAME_PATTERN,
    MODEL_STATUS_AVAILABLE,
    MODEL_STATUS_BLOCKED,
    MODEL_STATUS_DEPRECATED,
    MODELS_DOC_BLOCKED,
    MODELS_DOC_BLOCKED_ITEM,
    MODELS_DOC_END,
    MODELS_DOC_HEADER,
    MODELS_DOC_ROW,
    MODELS_DOC_START,
    NOTICES_ROW,
    NOTICES_ROW_PREFIX,
    SIZE_GB,
    SIZE_GIB,
    SIZE_MB,
)

class License(BaseModel):
    name: str = ""
    url: str = ""
    category: int = Field(default=0, ge=0, le=LICENSE_CATEGORY_UNSUITABLE)


class Needs(BaseModel):
    memoryMiB: int = Field(gt=0)
    gpu: bool = False


class Profile(BaseModel):
    name: str
    memoryMiB: int = Field(gt=0)
    gpu: bool = False
    set: list[str]


class Entry(BaseModel):
    """A tag without ':' covers every tag of that model, for the license lookup only."""

    tag: str = Field(pattern=MODEL_NAME_PATTERN)
    publisher: str = ""
    license: License
    aup: str = ""
    digest: str = Field(default="", pattern=DIGEST_PATTERN)
    sizeBytes: int = 0
    tier: str = ""
    needs: Needs | None = None
    capabilities: list[str] = Field(default_factory=list)
    status: Literal[MODEL_STATUS_AVAILABLE, MODEL_STATUS_DEPRECATED, MODEL_STATUS_BLOCKED]
    note: str = ""

    @model_validator(mode="after")
    def _pullable_is_sized(self) -> Entry:
        if self.digest and not (self.sizeBytes and self.needs):
            raise ValueError(CATALOG_ERROR_PULLABLE)
        return self

    @property
    def pullable(self) -> bool:
        """Only a tag whose digest was recorded with a category 1 or 2 license is ever pulled."""
        return (bool(self.digest) and self.status != MODEL_STATUS_BLOCKED
                and LICENSE_CATEGORY_OPEN_SOURCE <= self.license.category <= LICENSE_CATEGORY_PERMISSIVE)

    @property
    def warning(self) -> str:
        return LICENSE_WARNINGS.get(self.license.category, "")


class Catalog(BaseModel):
    profiles: list[Profile]
    models: list[Entry]

    @model_validator(mode="after")
    def _default_is_pullable(self) -> Catalog:
        default = self.get(DEFAULT_ANALYZER_MODEL)
        if default is None or not default.pullable:
            raise ValueError(CATALOG_ERROR_DEFAULT)
        return self

    def get(self, tag: str) -> Entry | None:
        return next((m for m in self.models if m.tag == tag), None)

    def find(self, model: str) -> Entry | None:
        """The tag's own entry, else the one that covers every tag of its model."""
        return self.get(model) or self.get(model.partition(":")[0])

    def profile_for(self, memory_mib: int | None, gpu: bool) -> str:
        """The smallest runtime profile that holds the need, '' when none does."""
        for p in self.profiles:
            if p.gpu or (not gpu and memory_mib is not None and memory_mib <= p.memoryMiB):
                return p.name
        return ""


class ModelInfo(BaseModel):
    """One row of GET runtime/models: a catalog entry or an installed model, as this runtime sees it."""

    tag: str
    publisher: str = ""
    tier: str = ""
    status: str
    license: License = Field(default_factory=License)
    aup: str = ""
    warning: str = ""
    digest: str = ""
    sizeBytes: int = 0
    memoryMiB: int = 0
    gpu: bool = False
    capabilities: list[str] = Field(default_factory=list)
    note: str = ""
    installed: bool = False
    digestMatches: bool | None = None
    fit: str = ""
    profile: str = ""
    recommended: bool = False


class ModelsResponse(BaseModel):
    managed: bool = False
    models: list[ModelInfo] = Field(default_factory=list)
    profiles: list[Profile] = Field(default_factory=list)


def load(path: Path = Path(__file__).with_name(CATALOG_FILE)) -> Catalog:
    return Catalog.model_validate_json(path.read_text())


CATALOG = load()


def human_size(size_bytes: int) -> str:
    """Ollama's own download sizes are decimal."""
    if size_bytes >= BYTES_PER_GB:
        return SIZE_GB.format(size_bytes / BYTES_PER_GB)
    return SIZE_MB.format(size_bytes / BYTES_PER_MB)


def models_table(catalog: Catalog) -> str:
    pullable = [m for m in catalog.models if m.pullable]
    rows = [MODELS_DOC_ROW.format(m.tag, m.license.name, human_size(m.sizeBytes),
                                  SIZE_GIB.format(m.needs.memoryMiB / MIB_PER_GIB),
                                  m.digest.removeprefix(DIGEST_PREFIX)[:DIGEST_ID_LENGTH], m.note)
            for m in pullable]
    blocked = DOC_LIST_SEPARATOR.join(MODELS_DOC_BLOCKED_ITEM.format(m.tag, m.license.name)
                                      for m in catalog.models if m.status == MODEL_STATUS_BLOCKED)
    return "\n".join([MODELS_DOC_HEADER, *rows, "", MODELS_DOC_BLOCKED.format(blocked)])


def notices_row(catalog: Catalog) -> str:
    pullable = [m for m in catalog.models if m.pullable]
    tags = DOC_LIST_SEPARATOR.join(DOC_TAG.format(m.tag) for m in pullable)
    licenses = DOC_LIST_SEPARATOR.join(sorted({m.license.name for m in pullable}))
    blocked = DOC_LIST_SEPARATOR.join(DOC_TAG.format(m.tag) for m in catalog.models
                                      if m.status == MODEL_STATUS_BLOCKED)
    return NOTICES_ROW.format(tags, licenses, blocked)


def write_docs(readme: Path, notices: Path, catalog: Catalog = CATALOG) -> None:
    """Rewrites the chart README's model table and the notices' "Analyzer models" row (make models-docs)."""
    text = readme.read_text()
    start = text.index(MODELS_DOC_START) + len(MODELS_DOC_START)
    end = text.index(MODELS_DOC_END)
    readme.write_text(text[:start] + "\n" + models_table(catalog) + "\n" + text[end:])
    lines = notices.read_text().split("\n")
    lines[next(i for i, line in enumerate(lines) if line.startswith(NOTICES_ROW_PREFIX))] = notices_row(catalog)
    notices.write_text("\n".join(lines))
