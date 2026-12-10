# ================================================================================
# Plan Role
# ================================================================================

# PR の ci-infra で terraform plan を実行するロール
#   - 信頼条件: このリポジトリの pull_request イベントで動く ci-infra から発行されたトークンだけ。次の 2 つの形を許す
#     - 承認なしの plan (infra-plan ジョブ): sub が <prefix>:pull_request で、実行を起こした人 (actor_id) がリポジトリの持ち主
#     - 承認ありの plan (infra-plan-approval ジョブ): sub が <prefix>:environment:<承認者の要る environment>
#       ジョブが environment を参照すると、sub は pull_request の形ではなく environment の形になる
#       トークンは承認されてから発行されるため、この形の sub は、人が承認した実行にしか出ない
#   - actor_id で、Claude (claude[bot]) などが起こした実行は、ワークフローを書き換えても承認なしの形では引き受けられない
#     actor_id は名前と違い、アカウントの名前を変えても変わらない
#   - sub はリポジトリとアカウントの ID を含む形式 (immutable subject) で照合する
#   - ID は名前を変えても変わらないため、同じ名前で作り直された別のリポジトリからは引き受けられない
#   - フォークからの PR には OIDC のトークンが発行されないため、外部の PR からは引き受けられない
#   - job_workflow_ref で、ci-infra のワークフローに限る (pull_request で動くほかのワークフローからは引き受けられない)
#     ref は PR のマージ用の ref (refs/pull/<番号>/merge) になるため、番号の部分をワイルドカードにする
#     environment を付けても ref は変わらないため、2 つの形の両方に同じ条件を付ける
#   - 権限: 読み取り専用 (plan は AWS の現状を読むだけで、変更しない)。ただし秘密の値の読み取りは拒否する (下の deny_secret_reads)
# DOC: https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_policies_iam-condition-keys.html
# DOC: https://docs.github.com/en/actions/reference/security/oidc
# DOC: https://docs.github.com/en/rest/actions/oidc#get-the-customization-template-for-an-oidc-subject-claim-for-a-repository
resource "aws_iam_role" "plan" {
  name               = "${local.name_prefix}-github-actions-plan"
  assume_role_policy = data.aws_iam_policy_document.plan_trust.json
}

data "aws_iam_policy_document" "plan_trust" {
  # 承認なしの plan (リポジトリの持ち主が起こした実行だけ)
  statement {
    sid     = "PlanWithoutApproval"
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [data.aws_iam_openid_connect_provider.github.arn]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["${var.github_oidc_sub_prefix}:pull_request"]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:actor_id"
      values   = [var.github_plan_actor_id]
    }

    condition {
      test     = "StringLike"
      variable = "token.actions.githubusercontent.com:job_workflow_ref"
      values   = ["${local.workflow_ref_prefix}/ci-infra.yaml@refs/pull/*"]
    }
  }

  # 承認ありの plan (承認者の要る environment で、人が承認した実行だけ)
  statement {
    sid     = "PlanWithApproval"
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [data.aws_iam_openid_connect_provider.github.arn]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["${var.github_oidc_sub_prefix}:environment:${local.plan_approval_environment}"]
    }

    condition {
      test     = "StringLike"
      variable = "token.actions.githubusercontent.com:job_workflow_ref"
      values   = ["${local.workflow_ref_prefix}/ci-infra.yaml@refs/pull/*"]
    }
  }
}

# AWS の現状を読むための権限
#   - plan は、管理しているすべてのリソースの設定を読むため、サービスを限定しない AWS 管理ポリシーを使う
resource "aws_iam_role_policy_attachment" "plan_read_only" {
  role       = aws_iam_role.plan.name
  policy_arn = "arn:aws:iam::aws:policy/ReadOnlyAccess"
}

# state を読み、ロックを取るための権限
#   - ロックは S3 のネイティブロック (use_lockfile) で、state と同じ場所に .tflock を作って消す
#   - 書き込みを許すのは .tflock だけで、state 自体は書き換えられない
resource "aws_iam_role_policy" "plan_tfstate" {
  name   = "tfstate"
  role   = aws_iam_role.plan.id
  policy = data.aws_iam_policy_document.plan_tfstate.json
}

data "aws_iam_policy_document" "plan_tfstate" {
  statement {
    sid       = "ListStateBucket"
    actions   = ["s3:ListBucket"]
    resources = ["arn:aws:s3:::${var.tfstate_bucket}"]
  }

  statement {
    sid       = "ReadState"
    actions   = ["s3:GetObject"]
    resources = ["arn:aws:s3:::${var.tfstate_bucket}/${var.tfstate_key}"]
  }

  statement {
    sid       = "ManageLock"
    actions   = ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"]
    resources = ["arn:aws:s3:::${var.tfstate_bucket}/${var.tfstate_key}.tflock"]
  }
}

# 秘密の値の読み取りを拒否する
#   - ReadOnlyAccess は、S3 のオブジェクト、SSM のパラメーター、Secrets Manager の値、KMS の復号まで許す
#   - plan のロールは PR のコードで動くため、plan に要らない秘密の値は、明示的な Deny で読めないようにする
#   - 明示的な Deny は、ReadOnlyAccess の Allow より優先される
# DOC: https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_policies_evaluation-logic.html
resource "aws_iam_role_policy" "plan_deny_secret_reads" {
  name   = "deny-secret-reads"
  role   = aws_iam_role.plan.id
  policy = data.aws_iam_policy_document.plan_deny_secret_reads.json
}

data "aws_iam_policy_document" "plan_deny_secret_reads" {
  # tfstate のバケットのほかの、S3 のオブジェクトの中身
  statement {
    sid           = "DenyObjectReadOutsideState"
    effect        = "Deny"
    actions       = ["s3:GetObject", "s3:GetObjectVersion"]
    not_resources = ["arn:aws:s3:::${var.tfstate_bucket}/*"]
  }

  # amber のほかの、SSM のパラメーターの値 (GetParameter、GetParameters、GetParametersByPath、GetParameterHistory)
  #   - amber のパラメーター (/<env>-amber/...、modules/notification) は、plan が refresh で読むため除く
  statement {
    sid           = "DenyParameterReadOutsideAmber"
    effect        = "Deny"
    actions       = ["ssm:GetParameter*"]
    not_resources = ["arn:aws:ssm:${local.region}:${local.account_id}:parameter/${local.name_prefix}/*"]
  }

  # Secrets Manager の値 (amber は Secrets Manager を使っていない)
  statement {
    sid       = "DenySecretValue"
    effect    = "Deny"
    actions   = ["secretsmanager:GetSecretValue"]
    resources = ["*"]
  }

  # KMS での復号
  #   - 次の 2 つの復号だけは除く。どちらかに当たらない復号は拒否する (同じ statement の条件は AND のため)
  #   - amber のパラメーター (SecureString): aws_ssm_parameter の refresh が値を復号するため、塞ぐと plan が失敗する
  #     Parameter Store は、暗号化のコンテキストの PARAMETER_ARN にパラメーターの ARN を入れて KMS を呼ぶ
  #   - 通知の Lambda の環境変数: 復号できないと、plan のロールからは環境変数が空に見え、どの PR の plan にも
  #     「環境変数を足す」という偽の差分が出て、本当の差分が埋もれる
  #     中身はチャンネルの ID とパラメーターの名前で、秘密の値ではない (トークンの値は SSM に置き、環境変数には名前だけを置く)
  #     Lambda は、暗号化のコンテキストの aws:lambda:FunctionArn に関数の ARN を入れて KMS を呼ぶ
  #   - キーが無いリクエスト (上の 2 つを通らない復号) では、否定の演算子は真になり、拒否される
  # DOC: https://docs.aws.amazon.com/systems-manager/latest/userguide/secure-string-parameter-kms-encryption.html
  # DOC: https://docs.aws.amazon.com/lambda/latest/dg/configuration-envvars-encryption.html
  # DOC: https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_policies_elements_condition_operators.html
  statement {
    sid       = "DenyDecryptOutsideAmber"
    effect    = "Deny"
    actions   = ["kms:Decrypt"]
    resources = ["*"]

    condition {
      test     = "StringNotLike"
      variable = "kms:EncryptionContext:PARAMETER_ARN"
      values   = ["arn:aws:ssm:${local.region}:${local.account_id}:parameter/${local.name_prefix}/*"]
    }

    condition {
      test     = "StringNotEquals"
      variable = "kms:EncryptionContext:aws:lambda:FunctionArn"
      values   = [var.notifier_function_arn]
    }
  }
}
