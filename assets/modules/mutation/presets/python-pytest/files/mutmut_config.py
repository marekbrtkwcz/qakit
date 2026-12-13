"""Starter mutmut hook configuration (repository-owned, managed: false).

Run with:
    mutmut run --paths-to-mutate=src/ --tests-dir=tests/
    mutmut results
"""


def pre_mutation(context) -> None:
    """Skip generated/migration files while keeping all domain logic mutated."""
    filename = getattr(context, "filename", "")
    if filename.endswith("_pb2.py") or "/migrations/" in filename.replace("\\", "/"):
        context.skip = True
