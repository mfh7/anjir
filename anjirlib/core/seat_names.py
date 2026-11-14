"""ROSTER R2 — the one shared canonical seat resolver.

Two different jobs share one table and are kept apart on purpose:

* ``canonical(token)`` is the **permanent stored-name resolution**. Stored data (project selections,
  configuration seat keys, occupancy addresses, history) may carry an old spelling forever; every read maps
  it to the canonical seat id and never rewrites the stored spelling. It is silent and never raises.
* ``resolve_operand(token)`` is **explicit input** (a CLI/API operand a person typed). While the PI-N1
  compatibility window is open an old spelling succeeds with a stderr notice naming the replacement; after
  the source/release switch (``ALIAS_WINDOW_OPEN = False``) it exits 2 with the replacement and no model
  call. The switch is a source/release constant, never a wall-clock or network check.

`reviewer` has no unambiguous alias: it stays readable as history, is never mapped to a review job, and a
new use is refused naming the three review seats.
"""
import sys

from anjirlib.core.errors import AnjirError

# PI-N1 has no closing record: ship the window open. The closure event owns flipping this switch.
ALIAS_WINDOW_OPEN = True

CANONICAL_SEATS = (
    "project-manager", "senior-advisor", "process-auditor",
    "external-researcher", "spike-investigator", "design-writer", "ui-designer", "spec-writer",
    "spec-reviewer", "plan-writer", "plan-reviewer", "plan-dry-runner",
    "code-writer", "code-reviewer",
    "behavior-verifier", "test-suite-runner", "test-quality-auditor", "security-reviewer",
    "system-operator",
    "document-writer", "mechanical-worker",
)

ALIASES = {
    "pm": "project-manager",
    "co-pm": "senior-advisor",
    "spec-author": "spec-writer",
    "ba": "spec-reviewer",
    "fabian": "spec-reviewer",
    "plan-author": "plan-writer",
    "plan-review": "plan-reviewer",
    "dry-run": "plan-dry-runner",
    "dev": "code-writer",
    "arya": "code-writer",
    "developer-routine": "code-writer",
    "developer-standard": "code-writer",
    "code-review": "code-reviewer",
    "qa": "behavior-verifier",
    "luna-maya": "behavior-verifier",
    "helper": "mechanical-worker",
}

# Retained as history/inspection only; never mapped to a review job.
RETIRED = "reviewer"
REVIEW_CHOICES = ("spec-reviewer", "plan-reviewer", "code-reviewer")


def canonical(token):
    """The canonical seat id for a stored or typed token; any other token (custom seat, canonical id,
    `reviewer`, a non-string) is returned unchanged."""
    if isinstance(token, str):
        return ALIASES.get(token, token)
    return token


def spellings(token):
    """Every stored spelling of one seat: the canonical id first, then its old spellings in table order.
    Used by read seams that look a seat's occupancy up by address."""
    canon = canonical(token)
    return [canon] + [old for old, new in ALIASES.items() if new == canon]


def in_clause(column, token):
    """`(sql, params)` matching COLUMN against every stored spelling of the seat TOKEN: an address lookup
    that cannot miss a row stored under an old spelling (stored rows are never rewritten)."""
    names = spellings(token)
    return f"{column} IN ({','.join('?' * len(names))})", tuple(names)


def split_address(address):
    """`(seat, project)` of a party address `seat@project`, else `(None, None)` for a handle or bare token."""
    if isinstance(address, str) and "@" in address:
        seat, project = address.rsplit("@", 1)
        return seat, project
    return None, None


def canonical_address(address):
    """The canonical spelling of a party address (a handle or non-address is returned unchanged)."""
    seat, project = split_address(address)
    return address if seat is None else f"{canonical(seat)}@{project}"


def address_spellings(address):
    """Every stored spelling of one party address (a handle or non-address: just itself)."""
    seat, project = split_address(address)
    return [address] if seat is None else [f"{name}@{project}" for name in spellings(seat)]


def same_address(left, right):
    """True when two party addresses name one project-scoped seat address, whatever their spelling."""
    return left == right or (left is not None and right is not None
                             and canonical_address(left) == canonical_address(right))


def is_alias(token):
    return isinstance(token, str) and token in ALIASES


def is_retired(token):
    return token == RETIRED


def notice(token):
    """The stderr notice for one old-name explicit operand."""
    return f"anjir: seat {token} is renamed {ALIASES[token]}; use {ALIASES[token]}"


def resolve_operand(token, *, stream=None):
    """Explicit input: the canonical seat id, a stderr notice while the window is open, or exit 2."""
    if token == RETIRED:
        raise AnjirError(f"seat {RETIRED} is retired and has no single replacement; choose "
                         + ", ".join(REVIEW_CHOICES), 2)
    if is_alias(token):
        if not ALIAS_WINDOW_OPEN:
            raise AnjirError(f"seat {token} was renamed {ALIASES[token]}; use {ALIASES[token]}", 2)
        print(notice(token), file=stream if stream is not None else sys.stderr)
        return ALIASES[token]
    return token


def group(tokens):
    """`{canonical: [tokens in input order]}` for a sequence of stored tokens (duplicates collapse)."""
    out = {}
    for token in tokens:
        members = out.setdefault(canonical(token), [])
        if token not in members:
            members.append(token)
    return out
