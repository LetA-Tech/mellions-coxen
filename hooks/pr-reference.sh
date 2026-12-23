#!/usr/bin/env bash
# Mellions Engineer | LetA Tech Ltd. | leta@letatech.ca
# Warns when a command closes an issue by keyword. On the default branch a
# keyword in a pull request's body or title closes the issue at the merge, before
# any deploy and before the proof comment mellions-issue-closure requires: a
# promotion listing what each merged pull request fixed does it. One in a
# `gh pr merge`, `git commit` or `git merge` message closes it when that commit
# reaches the default branch, at a push or at the next promotion.
#
# It is a warning, not a denial: a close is sometimes meant, and a body, a title
# or an unpushed commit can still be edited after the call. A pull request into
# any other branch is silent, and so is one whose body declares that the diff is
# the whole proof. Only a call the hook could not read is refused, as by every
# guard that goes through lib.sh's guard.
#
# The decision is a parse and not a search (which commands open a pull request,
# what each hands GitHub as the body, which of that is prose rather than
# quotation), so it lives in the binary, where it is a program with a table of
# cases behind it. Without the binary this hook is silent, which every
# session-start hook says out loud at the top of the session.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
[[ -x "$mellions" ]] || exit 0
guard pr-body-check
exit 0
