# Approving the infra plan

[English](./plan-approval.md) | [日本語](./plan-approval.ja.md)

Back to the [documentation index](../README.md).

The `ci-infra` plan runs the Terraform on the PR branch with read access to AWS (the plan role) and comments the result on the PR.
A plan of code written by anyone other than the repository owner, such as Claude (`claude[bot]`), stops at an environment that requires a reviewer (`infra-plan-claude`) and runs only after a person has read the code.
The plan of the repository owner's PRs runs without approval.

## Why it stops

- The plan runs the PR code (data sources, outputs, the `external` data source and so on) with read access to AWS
- If code steered by prompt injection runs, whatever it can read ends up in a comment on a public PR
- The plan role denies reading secret values (`deny_secret_reads` in `infra/modules/github_oidc/plan.tf`). Resource settings can still be read, so a person reads unknown code before it runs

## The decision

The `infra-plan-gate` job decides whether the plan runs without approval. The `infra-plan` job (no approval) runs only when **all** of the following are the repository owner. If any one differs, the `infra-plan-approval` job (approval) runs instead.

| What                                   | Value                                                      | Case it catches                                          |
| -------------------------------------- | ---------------------------------------------------------- | -------------------------------------------------------- |
| PR author                              | `github.event.pull_request.user.login`                     | Claude opened the PR                                     |
| Who started the run                    | `github.actor`                                             | Claude pushed to the PR branch (including a person's PR) |
| Who started this attempt               | `github.triggering_actor`                                  | Someone else re-ran it                                   |
| Everyone who pushed to the head branch | Repository activity (`GET /repos/{owner}/{repo}/activity`) | See below                                                |

- Cases caught by everyone who pushed to the head branch
  - A person opened a PR from a branch Claude pushed
  - A person pushed after Claude pushed

- A push is recorded under the owner of the token used for it. With the token of Claude's GitHub App, that is `claude[bot]`
- The commit author and committer are free text set by whoever pushes, so they are not used
- With no activity at all, there is no way to tell who pushed, so approval is required. If reading the activity fails, `infra-plan-gate` fails and neither plan runs
- The decision is made inside `ci-infra.yaml` without checking out the PR code. The claude-code-action FAQ says Claude's GitHub App cannot change `.github/workflows/`. Even if it could, a run started by Claude cannot assume the plan role in the no-approval form because of the role's `actor_id` condition

### References (The decision)

- DOC: <https://docs.github.com/en/actions/reference/workflows-and-actions/contexts#github-context>
- DOC: <https://docs.github.com/en/rest/repos/repos#list-repository-activities>
- DOC: <https://github.com/anthropics/claude-code-action/blob/main/docs/faq.md>

## Why two jobs

- `infra-plan` (no approval) and `infra-plan-approval` (approval) run the same steps. The steps are written once with a YAML anchor
- The docs do not say whether an environment name that evaluates to an empty string is treated as no environment. So instead of adding and removing the environment on one job, the jobs are split
- `infra-plan-approval` is not sent to a runner, and no OIDC token is issued, until it is approved. It fails if it is not approved within 30 days
- A new push to the same PR cancels the older run waiting for approval (`concurrency`)

### References (Why two jobs)

- DOC: <https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#jobsjob_idenvironment>
- DOC: <https://github.blog/changelog/2025-09-18-actions-yaml-anchors-and-non-public-workflow-templates/>
- DOC: <https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/control-deployments>

## Trust conditions of the plan role

When a job references an environment, the `sub` of its OIDC token takes the environment form instead of the `pull_request` form. The plan role (`prd-amber-github-actions-plan`) trusts both of these forms.

| Job                   | `sub`                                    | Other conditions                              |
| --------------------- | ---------------------------------------- | --------------------------------------------- |
| `infra-plan`          | `<prefix>:pull_request`                  | `actor_id` (the owner) and `job_workflow_ref` |
| `infra-plan-approval` | `<prefix>:environment:infra-plan-claude` | `job_workflow_ref`                            |

- `<prefix>` is the immutable subject form with IDs (`repo:<owner>@<owner_id>/<repo>@<repo_id>`), set as `github_oidc_sub_prefix` in `terraform.tfvars`
- `job_workflow_ref` is `<owner>/<repo>/.github/workflows/ci-infra.yaml@refs/pull/*` for both. An environment does not change the ref
- Because of the `actor_id` condition, a run started by Claude or anyone else cannot assume the role in the no-approval form, even with a rewritten workflow. The value is `github_plan_actor_id` in `terraform.tfvars` (`gh api users/<login> --jq .id`)
- Keep the environment name the same in `ci-infra.yaml` and `plan_approval_environment` in `infra/modules/github_oidc/locals.tf`

### References (Trust conditions of the plan role)

- DOC: <https://docs.github.com/en/actions/reference/security/oidc>
- DOC: <https://docs.github.com/en/rest/actions/oidc#get-the-customization-template-for-an-oidc-subject-claim-for-a-repository>
- DOC: <https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_policies_iam-condition-keys.html>

## Environment settings

Create `infra-plan-claude` under `Settings` → `Environments`.

| Item                                                       | Value                                                                      |
| ---------------------------------------------------------- | -------------------------------------------------------------------------- |
| Name                                                       | `infra-plan-claude`                                                        |
| Required reviewers                                         | The repository owner                                                       |
| Prevent self-review                                        | Off (so the owner can still approve a run the owner re-ran)                |
| Allow administrators to bypass configured protection rules | Off (so the approval cannot be skipped)                                    |
| Deployment branches and tags                               | `No restriction` (the ref of `pull_request` is `refs/pull/<number>/merge`) |
| Wait timer, secrets, variables                             | None                                                                       |

> [!IMPORTANT]
> **Create the environment before merging the change to `ci-infra.yaml`.** When a workflow references an environment that does not exist, an environment with that name is created without any protection rules, and the plan runs without approval.

### References (Environment settings)

- DOC: <https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments>
- DOC: <https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments>

## How to approve

1. Read the Terraform Claude wrote in the PR's `Files changed`. Look closely at added `data`, `output`, `external` and `provider` blocks, and at files read from outside the module
2. On the PR checks or the Actions run page, open `Review deployments`, select `infra-plan-claude` and click `Approve and deploy`
3. If anything looks wrong, click `Reject`. The plan does not run and no AWS credentials are issued

## Rollout order

1. Create the environment `infra-plan-claude` on GitHub (settings above)
2. Apply the trust conditions of the plan role (`just infra::apply prd`)
3. Merge the workflow change

- Whichever of 2 and 3 comes first, the plan of the owner's PRs keeps working. The owner's PRs keep using the `pull_request` form of `sub`, and their `actor_id` is the owner
- If 3 is merged before 2, a Claude PR plan in between fails at AWS authentication even when approved (the environment form of `sub` is not trusted yet)
