"""LangGraph checkpointer. The spec calls for Postgres schema `agents`; this double uses SQLite (a file, or memory for
tests) behind the same interface so the graph does not change when Postgres replaces it."""
import sqlite3

from langgraph.checkpoint.sqlite import SqliteSaver


def make_checkpointer(path: str = ":memory:") -> SqliteSaver:
    return SqliteSaver(sqlite3.connect(path, check_same_thread=False))
