"""Stateless, parallel-safe test data factories (zero shared mutable state)."""

from __future__ import annotations

from dataclasses import dataclass, replace
from datetime import datetime, timezone
from itertools import count

_SEQ = count(1)


def next_id(prefix: str) -> str:
    """Return a unique identifier safe across parallel pytest workers."""
    return f"{prefix}-{next(_SEQ)}"


@dataclass(frozen=True)
class UserFixture:
    id: str
    email: str
    role: str
    created_at: datetime


def build_user(
    *,
    user_id: str | None = None,
    email: str | None = None,
    role: str = "member",
    created_at: datetime | None = None,
) -> UserFixture:
    """Build a fresh UserFixture; override only the fields relevant to the test."""
    uid = user_id or next_id("user")
    return UserFixture(
        id=uid,
        email=email or f"{uid}@example.test",
        role=role,
        created_at=created_at or datetime(2026, 1, 1, 12, 0, 0, tzinfo=timezone.utc),
    )


def with_role(user: UserFixture, role: str) -> UserFixture:
    """Return a modified copy without mutating the original fixture."""
    return replace(user, role=role)
