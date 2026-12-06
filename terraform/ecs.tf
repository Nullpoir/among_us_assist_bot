# bot を動かす ECS (Fargate) のクラスター、タスク定義、サービス。サービスの desiredCount は Terraform の外 (起動と自動停止) で変える。

resource "aws_cloudwatch_log_group" "ecs" {
  name              = local.ecs_log_group_name
  retention_in_days = local.log_retention_days
}

resource "aws_ecs_cluster" "main" {
  name = local.cluster_name

  setting {
    name  = "containerInsights"
    value = "disabled"
  }
}

resource "aws_ecs_task_definition" "bot" {
  family                   = local.name
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.task_execution.arn
  task_role_arn            = aws_iam_role.task.arn

  runtime_platform {
    operating_system_family = "LINUX"
    cpu_architecture        = "X86_64"
  }

  # environment は name の昇順で並べる。順番が変わると plan に差分が出続けるため。
  container_definitions = jsonencode([
    {
      name      = "bot"
      image     = var.image
      essential = true
      environment = [
        { name = "AWS_REGION", value = var.region },
        { name = "CONTROL_TEXT_CH", value = var.control_text_ch },
        { name = "ECS_CLUSTER", value = local.cluster_name },
        { name = "ECS_SERVICE", value = local.service_name },
        { name = "LOBBY_VC", value = var.lobby_vc },
        { name = "MEETING_VC", value = var.meeting_vc },
        { name = "MUTE_ROLE", value = var.mute_role },
      ]
      secrets = [
        { name = "ACCESS_TOKEN", valueFrom = local.access_token_parameter_arn },
      ]
      logConfiguration = {
        logDriver = "awslogs"
        options = {
          "awslogs-group"         = local.ecs_log_group_name
          "awslogs-region"        = var.region
          "awslogs-stream-prefix" = "bot"
        }
      }
    },
  ])
}

resource "aws_ecs_service" "bot" {
  name            = local.service_name
  cluster         = aws_ecs_cluster.main.id
  task_definition = aws_ecs_task_definition.bot.arn
  launch_type     = "FARGATE"

  # 既定は 0 で作る。起動は /boot-hiyori、停止は自動停止と毎日 5:00 の停止が行う。
  desired_count                      = 0
  deployment_minimum_healthy_percent = 0
  deployment_maximum_percent         = 100

  network_configuration {
    subnets          = aws_subnet.public[*].id
    security_groups  = [aws_security_group.bot.id]
    assign_public_ip = true
  }

  lifecycle {
    ignore_changes = [desired_count]
  }
}
