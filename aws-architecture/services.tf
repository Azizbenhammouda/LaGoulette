locals {
  backend_environment = {
    "port-management" = [
      { name = "PORT", value = "9001" },
      { name = "REDIS_ADDR", value = "${aws_elasticache_replication_group.smartport.primary_endpoint_address}:6379" },
      { name = "REDIS_TLS_ENABLED", value = "true" },
      { name = "REDIS_CACHE_TTL", value = "60s" }
    ]
    "port-analytics" = [
      { name = "PORT", value = "9002" },
      { name = "PLAYGROUND_QUERY_ENDPOINT", value = "/graphql/query" },
      { name = "PORT_MANAGEMENT_URL", value = "http://port-management.${local.service_discovery_domain}:9001" },
      { name = "ORCHESTRATOR_URL", value = "http://orchestrator.${local.service_discovery_domain}:9005" },
      { name = "DOUANE_SOAP_URL", value = "http://douane.${local.service_discovery_domain}:9003/ws" },
      { name = "MONITORING_GRPC_ADDR", value = "port-monitoring.${local.service_discovery_domain}:9004" },
      { name = "ALERT_RETENTION", value = "30m" }
    ]
    "douane" = [
      { name = "PORT", value = "9003" },
      { name = "DOUANE_DB_URL", value = "jdbc:postgresql://${aws_db_instance.postgres.address}:5432/${var.db_name}?sslmode=require" },
      { name = "DOUANE_DDL_AUTO", value = "update" }
    ]
    "port-monitoring" = [
      { name = "GRPC_ADDR", value = ":9004" },
      { name = "KAFKA_BROKERS", value = aws_msk_cluster.smartport.bootstrap_brokers_tls },
      { name = "KAFKA_ALERTS_TOPIC", value = "monitoring.alerts" },
      { name = "KAFKA_TLS_ENABLED", value = "true" },
      { name = "PORT_LATITUDE", value = tostring(var.port_latitude) },
      { name = "PORT_LONGITUDE", value = tostring(var.port_longitude) },
      { name = "ARRIVAL_ZONE_RADIUS_KM", value = tostring(var.arrival_zone_radius_km) }
    ]
    "orchestrator" = [
      { name = "PORT", value = ":9005" },
      { name = "MONITORING_GRPC_ADDR", value = "port-monitoring.${local.service_discovery_domain}:9004" },
      { name = "KAFKA_BROKERS", value = aws_msk_cluster.smartport.bootstrap_brokers_tls },
      { name = "KAFKA_ALERTS_TOPIC", value = "monitoring.alerts" },
      { name = "KAFKA_WORKFLOW_EVENTS_TOPIC", value = "workflow.events" },
      { name = "KAFKA_CONSUMER_GROUP", value = "smartport-orchestrator" },
      { name = "KAFKA_TLS_ENABLED", value = "true" },
      { name = "REDIS_ADDR", value = "${aws_elasticache_replication_group.smartport.primary_endpoint_address}:6379" },
      { name = "REDIS_TLS_ENABLED", value = "true" },
      { name = "REDIS_CACHE_TTL", value = "60s" },
      { name = "ALERT_DEDUP_TTL", value = "24h" },
      { name = "REST_BASE_URL", value = "http://port-management.${local.service_discovery_domain}:9001" },
      { name = "SOAP_ENDPOINT", value = "http://douane.${local.service_discovery_domain}:9003/ws" },
      { name = "GRAPHQL_URL", value = "http://port-analytics.${local.service_discovery_domain}:9002/query" },
      { name = "PORT_LATITUDE", value = tostring(var.port_latitude) },
      { name = "PORT_LONGITUDE", value = tostring(var.port_longitude) },
      { name = "ARRIVAL_ZONE_RADIUS_KM", value = tostring(var.arrival_zone_radius_km) },
      { name = "DEMO_MODE", value = tostring(var.demo_mode) }
    ]
  }

  backend_secrets = {
    "port-management" = [
      {
        name      = "POSTGRES_CONFIG"
        valueFrom = "${aws_secretsmanager_secret.database.arn}:dsn::"
      },
      {
        name      = "REDIS_PASSWORD"
        valueFrom = "${aws_secretsmanager_secret.redis.arn}:password::"
      }
    ]
    "port-analytics" = []
    "douane" = [
      {
        name      = "DOUANE_DB_USER"
        valueFrom = "${aws_secretsmanager_secret.database.arn}:username::"
      },
      {
        name      = "DOUANE_DB_PASSWORD"
        valueFrom = "${aws_secretsmanager_secret.database.arn}:password::"
      }
    ]
    "port-monitoring" = []
    "orchestrator" = [
      {
        name      = "POSTGRES_CONFIG"
        valueFrom = "${aws_secretsmanager_secret.database.arn}:dsn::"
      },
      {
        name      = "REDIS_PASSWORD"
        valueFrom = "${aws_secretsmanager_secret.redis.arn}:password::"
      }
    ]
  }
}

resource "aws_ecr_repository" "gateway" {
  name                 = "${var.project_name}-api-gateway"
  image_tag_mutability = "MUTABLE"

  image_scanning_configuration {
    scan_on_push = true
  }
}

resource "aws_ecr_repository" "services" {
  for_each = local.backend_services

  name                 = "${var.project_name}-${each.key}"
  image_tag_mutability = "MUTABLE"

  image_scanning_configuration {
    scan_on_push = true
  }
}

resource "aws_ecr_lifecycle_policy" "gateway" {
  repository = aws_ecr_repository.gateway.name
  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Keep the most recent ten images"
      selection = {
        tagStatus   = "any"
        countType   = "imageCountMoreThan"
        countNumber = 10
      }
      action = { type = "expire" }
    }]
  })
}

resource "aws_ecr_lifecycle_policy" "services" {
  for_each = aws_ecr_repository.services

  repository = each.value.name
  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Keep the most recent ten images"
      selection = {
        tagStatus   = "any"
        countType   = "imageCountMoreThan"
        countNumber = 10
      }
      action = { type = "expire" }
    }]
  })
}

resource "aws_cloudwatch_log_group" "gateway" {
  name              = "/ecs/${var.project_name}/${var.environment}/api-gateway"
  retention_in_days = 7
}

resource "aws_cloudwatch_log_group" "backend" {
  for_each = local.backend_services

  name              = "/ecs/${var.project_name}/${var.environment}/${each.key}"
  retention_in_days = 7
}

resource "aws_cloudwatch_log_group" "simulator" {
  count = var.enable_simulator ? 1 : 0

  name              = "/ecs/${var.project_name}/${var.environment}/monitoring-simulator"
  retention_in_days = 7
}

data "aws_iam_policy_document" "ecs_task_assume_role" {
  statement {
    actions = ["sts:AssumeRole"]
    effect  = "Allow"

    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "task_execution" {
  name               = "${var.project_name}-${var.environment}-ecs-execution"
  assume_role_policy = data.aws_iam_policy_document.ecs_task_assume_role.json
}

resource "aws_iam_role_policy_attachment" "task_execution" {
  role       = aws_iam_role.task_execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

resource "aws_iam_role_policy" "read_database_secret" {
  name = "read-smartport-database-secret"
  role = aws_iam_role.task_execution.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["secretsmanager:GetSecretValue"]
      Resource = aws_secretsmanager_secret.database.arn
    }]
  })
}

resource "aws_iam_role_policy" "read_redis_secret" {
  name = "read-smartport-redis-secret"
  role = aws_iam_role.task_execution.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["secretsmanager:GetSecretValue"]
      Resource = aws_secretsmanager_secret.redis.arn
    }]
  })
}

resource "aws_iam_role" "task" {
  name               = "${var.project_name}-${var.environment}-ecs-task"
  assume_role_policy = data.aws_iam_policy_document.ecs_task_assume_role.json
}

resource "aws_service_discovery_private_dns_namespace" "backend" {
  name = local.service_discovery_domain
  vpc  = aws_vpc.smartport.id
}

resource "aws_service_discovery_service" "backend" {
  for_each = local.backend_services

  name = each.key
  dns_config {
    namespace_id   = aws_service_discovery_private_dns_namespace.backend.id
    routing_policy = "MULTIVALUE"

    dns_records {
      ttl  = 10
      type = "A"
    }
  }
}

resource "aws_ecs_task_definition" "backend" {
  for_each = local.backend_services

  family                   = "${var.project_name}-${var.environment}-${each.key}"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = tostring(each.value.cpu)
  memory                   = tostring(each.value.memory)
  execution_role_arn       = aws_iam_role.task_execution.arn
  task_role_arn            = aws_iam_role.task.arn

  container_definitions = jsonencode([{
    name      = each.key
    image     = "${aws_ecr_repository.services[each.key].repository_url}:${var.image_tag}"
    essential = true
    portMappings = [{
      containerPort = each.value.port
      hostPort      = each.value.port
      protocol      = "tcp"
    }]
    environment = local.backend_environment[each.key]
    secrets     = local.backend_secrets[each.key]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        awslogs-group         = aws_cloudwatch_log_group.backend[each.key].name
        awslogs-region        = var.aws_region
        awslogs-stream-prefix = "ecs"
      }
    }
  }])
}

resource "aws_ecs_service" "backend" {
  for_each = local.backend_services

  name                               = "${var.project_name}-${each.key}"
  cluster                            = aws_ecs_cluster.smartport.id
  task_definition                    = aws_ecs_task_definition.backend[each.key].arn
  desired_count                      = var.desired_count
  launch_type                        = "FARGATE"
  deployment_minimum_healthy_percent = 100
  deployment_maximum_percent         = 200

  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  network_configuration {
    subnets          = [for subnet in aws_subnet.private : subnet.id]
    security_groups  = [aws_security_group.backend[each.key].id]
    assign_public_ip = false
  }

  service_registries {
    registry_arn = aws_service_discovery_service.backend[each.key].arn
  }

  depends_on = [
    aws_route_table_association.private,
    aws_iam_role_policy_attachment.task_execution,
    aws_iam_role_policy.read_database_secret,
    aws_iam_role_policy.read_redis_secret,
    aws_secretsmanager_secret_version.database,
    aws_secretsmanager_secret_version.redis
  ]
}

resource "aws_ecs_task_definition" "gateway" {
  family                   = "${var.project_name}-${var.environment}-api-gateway"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.task_execution.arn
  task_role_arn            = aws_iam_role.task.arn

  container_definitions = jsonencode([{
    name      = "api-gateway"
    image     = "${aws_ecr_repository.gateway.repository_url}:${var.image_tag}"
    essential = true
    portMappings = [{
      containerPort = 8080
      hostPort      = 8080
      protocol      = "tcp"
    }]
    environment = [
      { name = "GATEWAY_LISTEN_ADDR", value = ":8080" },
      { name = "REST_UPSTREAM", value = "http://port-management.${local.service_discovery_domain}:9001" },
      { name = "GRAPHQL_UPSTREAM", value = "http://port-analytics.${local.service_discovery_domain}:9002" },
      { name = "SOAP_UPSTREAM", value = "http://douane.${local.service_discovery_domain}:9003" },
      { name = "GRPC_UPSTREAM", value = "port-monitoring.${local.service_discovery_domain}:9004" },
      { name = "WORKFLOW_UPSTREAM", value = "http://orchestrator.${local.service_discovery_domain}:9005" }
    ]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        awslogs-group         = aws_cloudwatch_log_group.gateway.name
        awslogs-region        = var.aws_region
        awslogs-stream-prefix = "ecs"
      }
    }
  }])
}

resource "aws_ecs_service" "gateway" {
  name                               = "${var.project_name}-api-gateway"
  cluster                            = aws_ecs_cluster.smartport.id
  task_definition                    = aws_ecs_task_definition.gateway.arn
  desired_count                      = var.desired_count
  launch_type                        = "FARGATE"
  deployment_minimum_healthy_percent = 100
  deployment_maximum_percent         = 200
  health_check_grace_period_seconds  = 90

  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  network_configuration {
    subnets          = [for subnet in aws_subnet.private : subnet.id]
    security_groups  = [aws_security_group.gateway.id]
    assign_public_ip = false
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.gateway.arn
    container_name   = "api-gateway"
    container_port   = 8080
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.grpc.arn
    container_name   = "api-gateway"
    container_port   = 8080
  }

  depends_on = [
    aws_lb_listener.http,
    aws_lb_listener.grpc,
    aws_route_table_association.private,
    aws_iam_role_policy_attachment.task_execution,
    aws_ecs_service.backend
  ]
}

resource "aws_security_group" "simulator" {
  count = var.enable_simulator ? 1 : 0

  name        = "${var.project_name}-${var.environment}-simulator"
  description = "Egress-only telemetry simulator."
  vpc_id      = aws_vpc.smartport.id

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_vpc_security_group_ingress_rule" "monitoring_from_simulator" {
  count = var.enable_simulator ? 1 : 0

  security_group_id            = aws_security_group.backend["port-monitoring"].id
  referenced_security_group_id = aws_security_group.simulator[0].id
  description                  = "Telemetry simulator gRPC connection"
  from_port                    = 9004
  to_port                      = 9004
  ip_protocol                  = "tcp"
}

resource "aws_ecs_task_definition" "simulator" {
  count = var.enable_simulator ? 1 : 0

  family                   = "${var.project_name}-${var.environment}-monitoring-simulator"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.task_execution.arn
  task_role_arn            = aws_iam_role.task.arn

  container_definitions = jsonencode([{
    name      = "monitoring-simulator"
    image     = "${aws_ecr_repository.services["port-monitoring"].repository_url}:simulator"
    essential = true
    environment = [{
      name  = "GRPC_ADDR"
      value = "port-monitoring.${local.service_discovery_domain}:9004"
      }, {
      name  = "PORT_LATITUDE"
      value = tostring(var.port_latitude)
      }, {
      name  = "PORT_LONGITUDE"
      value = tostring(var.port_longitude)
      }, {
      name  = "ARRIVAL_ZONE_RADIUS_KM"
      value = tostring(var.arrival_zone_radius_km)
    }]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        awslogs-group         = aws_cloudwatch_log_group.simulator[0].name
        awslogs-region        = var.aws_region
        awslogs-stream-prefix = "ecs"
      }
    }
  }])
}

resource "aws_ecs_service" "simulator" {
  count = var.enable_simulator ? 1 : 0

  name            = "${var.project_name}-monitoring-simulator"
  cluster         = aws_ecs_cluster.smartport.id
  task_definition = aws_ecs_task_definition.simulator[0].arn
  desired_count   = 1
  launch_type     = "FARGATE"

  network_configuration {
    subnets          = [for subnet in aws_subnet.private : subnet.id]
    security_groups  = [aws_security_group.simulator[0].id]
    assign_public_ip = false
  }

  depends_on = [
    aws_ecs_service.backend["port-monitoring"],
    aws_ecs_service.backend["orchestrator"],
    aws_vpc_security_group_ingress_rule.monitoring_from_simulator,
    aws_iam_role_policy_attachment.task_execution
  ]
}
