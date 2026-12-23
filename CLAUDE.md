# Working in this repository

**Who Noticed?** breaks a small Kubernetes cluster on purpose and measures what the default alerts say about it.
Read [docs/PRD.md](docs/PRD.md) first.

## How we work

All code here is written by Claude. The owner decides what gets built, reviews every change, and must be able to
explain every part. That makes two things matter more than speed: code that is easy to read, and checks that
can be trusted.

1. **The PRD decides.** [docs/PRD.md](docs/PRD.md) says what to build and what not to. If the code and the PRD disagree, stop and ask. Do not start a milestone the owner has not said yes to.
2. **Do not touch the judge.** These change only when the owner asks: the fixed definitions and milestones in the PRD, everything in `specs/`, the owner's predictions, and any check that decides pass or fail. Never weaken a check to make it pass. If a check looks wrong, say so and stop.
3. **A check counts only after it has failed.** For every new check, show it catching a mistake planted on purpose, in the same change.
4. **`docs/NOTEBOOK.md` belongs to the owner.** Claude may add an empty entry to fill in. It never writes the predictions or the explanations.

## Code

- Plain Go, standard library first. Each new dependency needs its reason in the commit message.
- One job per package. A function fits on a screen. A file over about 300 lines needs splitting.
- No reflection, no code generation, no generics or interfaces with one user. The boring way wins.
- Every package opens with a comment that says what it does, why it exists, and what would go wrong if it were wrong.
- Comments explain why. Names explain what.
- Errors say what was being done and with which input. No silent fallbacks.
- `make check` runs everything a change needs, and CI runs the same command.

## Changes

- Small: aim for under 300 changed lines, not counting generated files or test data.
- Each description has three short parts: **how it works**, **how I know it works** (command and result), **what to look at closely**.
- Say plainly what was not tested.

## Words

- Short sentences, everyday words, no em dashes.
- Every number comes from a file in this repository or a linked source. Never from memory.
- No secrets, tokens, addresses, personal details or home paths in files or logs. A recording may hold the private addresses of its own throwaway cluster, and nothing else of this kind.
- Credit earlier work by name and link. Never write "first" or "only".

## Only in this project

- One fault per fresh cluster. Never reuse a cluster between runs.
- Never edit a rule that is being measured, its threshold or its waiting time. Changes to the chart live in `bed/`, each with its reason.
- Rule sets are downloaded at a pinned version and checksum. Never copy them into this repository.
- A run without both proofs that the fault took effect is not scored. It is kept and listed, with the reason.
- The words in "Words with a fixed meaning" in the PRD are used exactly. A verdict comes from code, never from a person or a model.
- This machine has 16 GB of memory and one 6 GiB container VM. One cluster at a time. Delete it afterwards, also when a run fails.
