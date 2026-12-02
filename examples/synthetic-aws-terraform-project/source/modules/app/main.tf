# Synthetic fixture. Not a deployable configuration.

resource "aws_ecs_cluster" "main" {
  name = "${var.prefix}-cluster"
}

resource "aws_ecs_task_definition" "api" {
  family                   = "${var.prefix}-api"
  cpu                      = 512
  memory                   = 1024
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
}

resource "aws_lb_target_group" "api" {
  name        = "${var.prefix}-api"
  port        = 8080
  protocol    = "HTTP"
  target_type = "ip"
  vpc_id      = var.vpc_id

  health_check {
    path = "/healthz"
  }
}

resource "aws_ecs_service" "api" {
  name            = "${var.prefix}-api"
  cluster         = aws_ecs_cluster.main.id
  task_definition = aws_ecs_task_definition.api.arn
  desired_count   = var.desired_count
  launch_type     = "FARGATE"

  network_configuration {
    subnets         = var.private_subnet_ids
    security_groups = [var.app_security_group_id]
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.api.arn
    container_name   = "api"
    container_port   = 8080
  }
}

resource "aws_instance" "admin" {
  ami           = var.admin_ami
  instance_type = "t3.micro"
  subnet_id     = var.private_subnet_ids[0]
}

resource "aws_lb_target_group" "admin" {
  name     = "${var.prefix}-admin"
  port     = 80
  protocol = "HTTP"
  vpc_id   = var.vpc_id
}

# The admin console stays on one instance (KUMO-219).
resource "aws_lb_target_group_attachment" "admin" {
  target_group_arn = aws_lb_target_group.admin.arn
  target_id        = aws_instance.admin.id
  port             = 80
}

data "aws_iam_policy_document" "assume_lambda" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "receipt_writer" {
  name               = "${var.prefix}-receipt-writer"
  assume_role_policy = data.aws_iam_policy_document.assume_lambda.json
}

data "aws_iam_policy_document" "receipt_writer" {
  statement {
    actions   = ["s3:PutObject"]
    resources = ["${var.receipts_bucket_arn}/*"]
  }
}

resource "aws_iam_policy" "receipt_writer" {
  name   = "${var.prefix}-receipt-writer"
  policy = data.aws_iam_policy_document.receipt_writer.json
}

resource "aws_iam_role_policy_attachment" "receipt_writer" {
  role       = aws_iam_role.receipt_writer.name
  policy_arn = aws_iam_policy.receipt_writer.arn
}

resource "aws_iam_role_policy_attachment" "receipt_writer_vpc" {
  role       = aws_iam_role.receipt_writer.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaVPCAccessExecutionRole"
}

# 領収書は注文ごとに 1 回だけ書く (KUMO-233)。
resource "aws_lambda_function" "receipt_writer" {
  function_name = "${var.prefix}-receipt-writer"
  role          = aws_iam_role.receipt_writer.arn
  runtime       = "python3.12"
  handler       = "app.handler"
  filename      = "build/receipt-writer.zip"
  timeout       = 30

  vpc_config {
    subnet_ids         = var.private_subnet_ids
    security_group_ids = [var.worker_security_group_id]
  }

  environment {
    variables = {
      BUCKET = var.receipts_bucket_name
    }
  }

  depends_on = [aws_iam_role_policy_attachment.receipt_writer_vpc]
}

resource "aws_lambda_permission" "from_receipts_bucket" {
  statement_id  = "AllowFromReceiptsBucket"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.receipt_writer.function_name
  principal     = "s3.amazonaws.com"
  source_arn    = var.receipts_bucket_arn
}

resource "aws_cloudwatch_metric_alarm" "receipt_errors" {
  alarm_name          = "${var.prefix}-receipt-errors"
  namespace           = "AWS/Lambda"
  metric_name         = "Errors"
  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 1
  threshold           = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"

  dimensions = {
    FunctionName = aws_lambda_function.receipt_writer.function_name
  }

  alarm_actions = [var.alarm_topic_arn]
}
