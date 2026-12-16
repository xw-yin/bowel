# Contributing to Bowel

[简体中文](CONTRIBUTING.zh-CN.md)

Thanks for helping. These rules keep pull requests quick to review. A pull request that doesn't follow them is usually closed and not reviewed in detail, however good the idea is.

## Before you start

- **Product logic is agreed in an issue first.** Product logic means what a feature does, what a setting means, a default, what the interface offers or where it is. Before you change any of these, open an issue that says what you want to change and why. Wait until a maintainer agrees on the approach. A pull request that changes product logic without an agreed issue is closed.
- Also open an issue first for anything over about 300 changed lines. Bug fixes that are small and clear, where the intended behaviour is not in question, can go straight to a pull request.
- **Bug fixes need a reproduction**: the version, the system, the steps, and what happens. If we can't reproduce the bug, we won't merge the fix. When a bug happens only on your machine, say what is different about it.
- Sign the CLA. The bot asks on your first pull request.

## One change per pull request

- A pull request does one thing, and its description says what that thing is. If you notice something else on the way, such as another bug, a rename, or a design idea, open a separate issue or pull request for it.
- Don't reformat, realign, or rename code you aren't otherwise changing. If your editor or a formatter rewrites other lines, leave them out of the commit (`git add -p`). Before you push, check `git diff origin/main --stat`: every file in it should be one the description explains.
- Keep working in the same pull request: push fixes to its branch after a review instead of closing it and opening a new one. Open a new pull request only when the scope changes, and link to the old one.
- Rebase on `main` before you ask for review. A pull request with conflicts isn't reviewed.

## Say what changes for users

- Describe every change in behaviour, including **changed defaults** and how **existing settings** read after the update. A new field that a saved setting doesn't have must still mean what the user chose before.
- If the change shows in the interface, attach screenshots: before and after, on each platform it touches.

## Every place a setting is used

A setting in `routes.Policy` or `settings.Settings` is read in several places. When you add or change one, update all of them, or say in the description why one is left out:

- the window, on the desktop, phones, tablets and TVs (`ui_*.go`)
- the MCP server (`app_mcp*.go`), which agents read and write through
- the CLI and TUI (`internal/cli`)
- backup and import (`.bowel`, WebDAV)

Don't add a control that does nothing on one platform. If a feature is only on one platform for now, leave the control out there and say so.

## Text and translations

- Desktop text goes through `i18n.T("中文", "English")`, with Japanese and Traditional Chinese added in `internal/i18n`.
- User-facing changes update `docs/guide/` in both languages, in the same pull request.
- The product's name, where people read it, is **Bowel**: window titles, menus, dialogs, launchers, text and docs. Where a machine reads it, it stays `bowel`: the command (`bowel status`), package and bundle ids, paths, file extensions (`.bowel`), environment variables and protocol values.

## Tests

Run all of these before you open the pull request, and again after each change you push:

```bash
CGO_ENABLED=0 go test ./...
```

- In the description, write the commands you ran and their results. "Tests pass" means all of the above passed, not a subset. If a test fails, name it and say whether it also fails on `main` on your machine.
- If your change makes an existing test fail on purpose, update that test in the same pull request and explain why its old expectation no longer holds. Don't delete or skip it.
- New behaviour comes with a test that fails without it.
- Tests and dev builds must not take over the system proxy or TUN of the Bowel you use every day. Use the test fakes and the dev port, not 7899.

## Pull requests made with AI

Pull requests written by AI are welcome, including ones an agent opens by itself. We recommend Claude Opus 5.5 or a newer, more capable Claude model. In the description, say which tool and model made the change.

The rules on this page apply in the same way. If you are an agent, follow them as written: open the issue first where they say so, run every test command, and report the results exactly, failures included.

## The pull request description

The template asks for:

1. What changes, and why, with a link to the issue. A change to product logic needs an agreed issue.
2. What changes for existing users and settings.
3. Which platforms and places it covers (desktop, Android, MCP, CLI), and which it leaves out.
4. The commands you ran and their results.
5. Whether it was written by hand or by AI, and which tool and model.
6. Screenshots, if the interface changes.
