# Ruleset for main

[English](./main-ruleset.md) | [日本語](./main-ruleset.ja.md)

Back to the [documentation index](../README.md).

Some workflows run on pushes to `main` (such as `cd-notifier`), and the repository is public, so every change to `main` goes through a pull request.
A GitHub ruleset blocks direct pushes, force pushes and deletion of `main`. Nobody can bypass it, including admins.

## Settings

The definition lives in [`.github/rulesets/main.json`](../../.github/rulesets/main.json) and is the source of truth. If you change the ruleset in the web UI, update the JSON too.

| Item        | Value                                                               |
| ----------- | ------------------------------------------------------------------- |
| Name        | `main`                                                              |
| Target      | Branches (`target: branch`), the default branch (`~DEFAULT_BRANCH`) |
| Rules       | `pull_request` / `non_fast_forward` / `deletion`                    |
| Approvals   | `0` (`required_approving_review_count`)                             |
| Enforcement | `active`                                                            |
| Bypass      | None (`bypass_actors: []`)                                          |

- `pull_request`: changes reach `main` only by merging a pull request. The repository has a single owner who cannot approve their own pull requests, so the approval count is `0`
- `non_fast_forward`: blocks force pushes
- `deletion`: blocks deleting the branch
- Required status checks (`required_status_checks`) are not set. CI workflows only run when their paths change, so a required check would not run on some pull requests and they could never be merged

API reference: [Rules for a repository (GitHub official)](https://docs.github.com/en/rest/repos/rules)

## Creating and updating

A repository admin runs these locally.

```sh
# Create
gh api -X POST repos/tamaco489/amber/rulesets --input .github/rulesets/main.json

# Update (after changing the JSON)
id=$(gh api repos/tamaco489/amber/rulesets --jq '.[] | select(.name == "main") | .id')
gh api -X PUT "repos/tamaco489/amber/rulesets/${id}" --input .github/rulesets/main.json
```

## Checking

### 1. The ruleset is active

```sh
id=$(gh api repos/tamaco489/amber/rulesets --jq '.[] | select(.name == "main") | .id')
gh api "repos/tamaco489/amber/rulesets/${id}" \
  --jq '{name, target, enforcement, conditions, rules, bypass_actors, current_user_can_bypass}'
```

It is as expected if `enforcement` is `active`, `bypass_actors` is `[]`, and `current_user_can_bypass` is `never` when run as an admin.

### 2. Direct pushes to main are blocked

```sh
gh api repos/tamaco489/amber/rules/branches/main --jq '.[].type'
```

If `pull_request`, `non_fast_forward` and `deletion` are listed, the rules apply to `main`.
A direct push to `main` is rejected with `GH013: Repository rule violations found`.

### 3. Pull requests can still be merged

Merge the next pull request as usual, in the web UI or with `gh pr merge`. It is as expected if it merges without an approval.
