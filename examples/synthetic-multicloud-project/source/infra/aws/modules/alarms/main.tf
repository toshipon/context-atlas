resource "aws_sns_topic" "ops_alerts" {
  name = "kumo-${var.environment}-ops-alerts"
}

# 最古メッセージが 15 分を超えたら通知する。
resource "aws_cloudwatch_metric_alarm" "queue_age" {
  alarm_name          = "kumo-${var.environment}-order-exports-age"
  namespace           = "AWS/SQS"
  metric_name         = "ApproximateAgeOfOldestMessage"
  statistic           = "Maximum"
  period              = 300
  evaluation_periods  = 1
  threshold           = var.age_threshold_seconds
  comparison_operator = "GreaterThanThreshold"
  alarm_actions       = [aws_sns_topic.ops_alerts.arn]

  dimensions = {
    QueueName = var.queue_name
  }
}
