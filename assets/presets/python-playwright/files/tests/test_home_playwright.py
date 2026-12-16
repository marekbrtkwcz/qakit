"""Deterministic Playwright E2E: stub page served in-process, headless Chromium."""

from __future__ import annotations

from playwright.sync_api import Page, expect


def test_home_page_shows_welcome_heading(page: Page, stub_server: str) -> None:
    page.goto(stub_server)
    expect(page.get_by_role("heading", name="Welcome")).to_be_visible()
    expect(page).to_have_title("QA Home")
