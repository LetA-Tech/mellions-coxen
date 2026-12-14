---
name: mellions-release-center
description: Keep the shared release overview true after a release event: a tag, promotion, deployment or rollback landed, a service became ready for production, or who acts next changed. Triggers — "refresh the release center", "update the card", "hand this over for production".
---
<!-- Mellions Engineer | LetA Tech Ltd. | leta@letatech.ca -->

# The release center is true only while somebody tells it

An estate may keep one shared overview: what runs where, what is ready for
production, who acts next. People decide from it. A release event nobody
recorded leaves it wrong, and it looks exactly as it did while it was right.

**The work is not finished until the overview shows it.** That holds for a tag,
a promotion, a verified deployment, a rollback and a changed next step.

## Find the procedure

It belongs to the estate, never to this Skill. `mellions config show` names the
owner and the repositories. Ask the remote, because a checkout can be far behind:

```bash
for r in <repositories>; do for b in dev main; do
  gh api "repos/<owner>/$r/git/trees/$b?recursive=1" \
    --jq '.tree[].path | select(endswith("release-center.md"))' | sed "s|^|$r $b |"
done; done
gh api "repos/<owner>/<repository>/contents/<path>?ref=<branch>" -H "Accept: application/vnd.github.raw"
```

- **Printed twice:** read it on the working branch, `dev` where there is one.
- **Printed nothing:** only a search in which every repository answered on one
  branch means that this estate keeps no release center. After an error, say
  that you did not find the procedure, and ask.
- **Found:** it decides the steps: the cards, the command, the limits and who
  does what. The rules below still hold.

## What holds in every estate

- **Act on your own event.** Change the card of the work you lead. Another
  lead's card is asked for, not written.
- **One session refreshes.** The procedure says where it is named. Unless that
  is you, ask it for a refresh; two runs at once can overwrite each other. If
  nobody is named, or no refresh follows, tell the owner instead of quietly
  taking its place.
- **Read, never recall.** A version comes from the host or the tag, with the
  time it was read. When a read fails, the last value stays with its date, and
  you say what was not read.
- **A status is not a permission.** "Ready for production" authorizes no
  deployment. Who may deploy is the owner's decision.
- **No credential, host address, account name or customer data** goes on a card.
- **Read it back.** A change can be refused, and the reason then stands only in a
  reply. Open the overview, check its time and the row you changed.
