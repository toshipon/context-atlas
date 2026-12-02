resource "aws_sqs_queue" "dead_letter" {
  name = "kumo-${var.environment}-order-exports-dlq"
}

# 注文の写しが届くキュー。
resource "aws_sqs_queue" "order_exports" {
  name                       = "kumo-${var.environment}-order-exports"
  visibility_timeout_seconds = 120
  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.dead_letter.arn
    maxReceiveCount     = 5
  })
}

resource "aws_iam_role" "aggregate" {
  name               = "kumo-${var.environment}-aggregate-orders"
  assume_role_policy = var.assume_role_policy
}

resource "aws_iam_policy" "aggregate" {
  name   = "kumo-${var.environment}-aggregate-orders"
  policy = var.access_policy
}

resource "aws_iam_role_policy_attachment" "aggregate" {
  role       = aws_iam_role.aggregate.name
  policy_arn = aws_iam_policy.aggregate.arn
}

# 注文を集計してテーブルとバケットに保存する関数。
resource "aws_lambda_function" "aggregate" {
  function_name = "kumo-${var.environment}-aggregate-orders"
  role          = aws_iam_role.aggregate.arn
  runtime       = "python3.12"
  handler       = "app.handler"
  memory_size   = var.memory_size
  timeout       = 60

  vpc_config {
    subnet_ids         = var.subnet_ids
    security_group_ids = [var.security_group_id]
  }

  environment {
    variables = {
      TABLE_NAME  = var.table_name
      BUCKET_NAME = var.bucket_name
    }
  }
}

resource "aws_lambda_event_source_mapping" "orders" {
  event_source_arn = aws_sqs_queue.order_exports.arn
  function_name    = aws_lambda_function.aggregate.arn
  batch_size       = 10
}
