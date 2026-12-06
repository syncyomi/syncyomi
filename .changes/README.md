# Change files

Every pull request that changes what someone running SyncYomi sees adds one small file here. The files become the release history shown in the web UI (`go run ./tools/changes notes --version X.Y.Z` prints the same history as Markdown, for a GitHub release), so write them for the person running the server, not for reviewers.

## When you need one

Add a change file when the PR changes behaviour, fixes a bug someone could hit, or adds or corrects documentation people read.

You do not need one for PRs titled `chore`, `ci`, `build`, `style`, `test`, `deps`, `refactor` or `revert`, for dependabot PRs, or when a maintainer adds the `no-changelog` label to the PR. The `change-file` check passes in those cases. On a release PR the check waits, without failing, until the change files have been compiled, which takes about a minute after each update. It fails only if they are still not compiled after ten minutes.

## Format

Create `.changes/<short-kebab-name>.md`:

```markdown
---
type: feature
---
Sign in with a passkey: your fingerprint, face or a security key.
```

- `type` is one of `feature`, `fix`, `docs` or `internal`. It is required. The only other front matter key is the optional `author` (see below).
- The text is one paragraph of plain text, 1 to 300 characters: no headings, lists, quotes, tables or blank lines, and no links, addresses, mentions or HTML (`<`, `@`, `://`, `[text](url)`), also not inside backticks. Other inline code in single backticks is fine. Emoji made of several joined symbols are rejected; plain ones work.
- Say what the person running the server gets or no longer suffers from. Leave out class names, internal endpoints and PR numbers.

Check your file with `go run ./tools/changes check`.

## Types

| Type | Use it for | Example |
|---|---|---|
| `feature` | something new or visibly better | `Sign in with a passkey: your fingerprint, face or a security key.` |
| `fix` | a bug someone could hit | `A passkey address that cannot work no longer stops the server at start-up.` |
| `docs` | documentation people read | `A new guide explains how to run SyncYomi behind an SSO proxy.` |
| `internal` | protocol or test plumbing nobody running the server notices | `Deltas now carry deletions explicitly, so clients can learn about them without a full sync.` |

Entries of type `internal` stay in the history but are left out of the Markdown the `notes` command prints.

## Author and PR number

Leave them out. When the release PR is prepared, the `change-notes` workflow looks up the commit that added each file, takes the PR number from the squash commit title, and credits the GitHub account of the commit that added it, normally whoever opened the PR. Co-author lines and accounts GitHub marks as bots are never credited. Then it moves the entries into `internal/changelog/releases.json` and deletes the files. Do not edit `releases.json` by hand, and do not rename a change file after it is merged: the credit follows the commit that added it.

When a bot or agent account opened the PR, or it was opened on someone's behalf, name the person responsible with an `author` line (a leading `@` is fine):

```markdown
---
type: feature
author: your-github-username
---
```

It must be a plain GitHub username of a person, not a bot, and it wins over the account of the commit. `go run ./tools/changes check` lists every file that carries an author line, and `release` refuses a line that names a bot.

## Releases from before change files

Releases older than 1.8.0 were never written as change files. `go run ./tools/changes backfill` rebuilds them and adds them to `internal/changelog/releases.json` below the compiled ones. It needs `git` with the release tags and a signed-in `gh`.

For each release it uses the first source that has it: the section in `CHANGELOG.md`, the GitHub release notes of the tag, or the commit subjects since the previous tag. The commit type becomes the entry type (`feat` is a feature, `fix` and `perf` are fixes, `docs` is docs, everything else is internal), the subject becomes the text, and the PR author is credited unless GitHub marks the account as a bot.

It is safe to re-run: a release that is already in the file is never changed, so a second run adds nothing. To rebuild an old release, delete it from the file first.
