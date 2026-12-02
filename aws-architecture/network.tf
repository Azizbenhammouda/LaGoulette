resource "aws_vpc" "smartport" {
  cidr_block           = var.vpc_cidr
  enable_dns_support   = true
  enable_dns_hostnames = true
}

resource "aws_internet_gateway" "smartport" {
  vpc_id = aws_vpc.smartport.id
}

resource "aws_subnet" "public" {
  for_each = local.public_subnets

  vpc_id                  = aws_vpc.smartport.id
  availability_zone       = each.key
  cidr_block              = each.value
  map_public_ip_on_launch = true
}

resource "aws_subnet" "private" {
  for_each = local.private_subnets

  vpc_id            = aws_vpc.smartport.id
  availability_zone = each.key
  cidr_block        = each.value
}

resource "aws_route_table" "public" {
  vpc_id = aws_vpc.smartport.id

  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.smartport.id
  }
}

resource "aws_route_table_association" "public" {
  for_each = aws_subnet.public

  subnet_id      = each.value.id
  route_table_id = aws_route_table.public.id
}

resource "aws_eip" "nat" {
  domain = "vpc"
}

resource "aws_nat_gateway" "smartport" {
  allocation_id = aws_eip.nat.id
  subnet_id     = values(aws_subnet.public)[0].id

  depends_on = [aws_internet_gateway.smartport]
}

resource "aws_route_table" "private" {
  vpc_id = aws_vpc.smartport.id

  route {
    cidr_block     = "0.0.0.0/0"
    nat_gateway_id = aws_nat_gateway.smartport.id
  }
}

resource "aws_route_table_association" "private" {
  for_each = aws_subnet.private

  subnet_id      = each.value.id
  route_table_id = aws_route_table.private.id
}

resource "aws_security_group" "load_balancer" {
  name        = "${var.project_name}-${var.environment}-alb"
  description = "Public HTTP access to the application load balancer."
  vpc_id      = aws_vpc.smartport.id

  ingress {
    description = "HTTP from clients"
    from_port   = 80
    to_port     = 80
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_security_group" "gateway" {
  name        = "${var.project_name}-${var.environment}-gateway"
  description = "Only the public load balancer can reach the gateway."
  vpc_id      = aws_vpc.smartport.id

  ingress {
    description     = "Gateway traffic from the load balancer"
    from_port       = 8080
    to_port         = 8080
    protocol        = "tcp"
    security_groups = [aws_security_group.load_balancer.id]
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_security_group" "grpc_load_balancer" {
  name        = "${var.project_name}-${var.environment}-grpc-nlb"
  description = "Public plaintext gRPC access to the network load balancer."
  vpc_id      = aws_vpc.smartport.id

  ingress {
    description = "gRPC from clients"
    from_port   = 9004
    to_port     = 9004
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_vpc_security_group_ingress_rule" "gateway_from_grpc_load_balancer" {
  security_group_id            = aws_security_group.gateway.id
  referenced_security_group_id = aws_security_group.grpc_load_balancer.id
  description                  = "Gateway traffic from the public gRPC network load balancer"
  from_port                    = 8080
  to_port                      = 8080
  ip_protocol                  = "tcp"
}

resource "aws_security_group" "backend" {
  for_each = local.backend_services

  name        = "${var.project_name}-${var.environment}-${each.key}"
  description = each.key == "orchestrator" ? "Gateway can reach the orchestrator." : "Gateway and orchestrator can reach ${each.key}."
  vpc_id      = aws_vpc.smartport.id

  ingress {
    description     = "Requests from the API gateway"
    from_port       = each.value.port
    to_port         = each.value.port
    protocol        = "tcp"
    security_groups = [aws_security_group.gateway.id]
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_vpc_security_group_ingress_rule" "orchestrator_to_backends" {
  for_each = {
    for name, service in local.backend_services : name => service
    if name != "orchestrator"
  }

  security_group_id            = aws_security_group.backend[each.key].id
  referenced_security_group_id = aws_security_group.backend["orchestrator"].id
  description                  = "Orchestrator access to ${each.key}"
  from_port                    = each.value.port
  to_port                      = each.value.port
  ip_protocol                  = "tcp"
}

# Port-Analytics (GraphQL) aggregates the other services on demand.
resource "aws_vpc_security_group_ingress_rule" "analytics_to_backends" {
  for_each = {
    for name, service in local.backend_services : name => service
    if name != "port-analytics"
  }

  security_group_id            = aws_security_group.backend[each.key].id
  referenced_security_group_id = aws_security_group.backend["port-analytics"].id
  description                  = "Port-Analytics access to ${each.key}"
  from_port                    = each.value.port
  to_port                      = each.value.port
  ip_protocol                  = "tcp"
}

resource "aws_security_group" "database" {
  name        = "${var.project_name}-${var.environment}-postgres"
  description = "PostgreSQL access from the REST, customs, and orchestration services."
  vpc_id      = aws_vpc.smartport.id

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_vpc_security_group_ingress_rule" "database_from_services" {
  for_each = toset(["port-management", "douane", "orchestrator"])

  security_group_id            = aws_security_group.database.id
  referenced_security_group_id = aws_security_group.backend[each.key].id
  description                  = "PostgreSQL from ${each.key} tasks"
  from_port                    = 5432
  to_port                      = 5432
  ip_protocol                  = "tcp"
}

resource "aws_security_group" "kafka" {
  name        = "${var.project_name}-${var.environment}-kafka"
  description = "Private Kafka broker access for monitoring and orchestration."
  vpc_id      = aws_vpc.smartport.id

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_vpc_security_group_ingress_rule" "kafka_from_services" {
  for_each = toset(["port-monitoring", "orchestrator"])

  security_group_id            = aws_security_group.kafka.id
  referenced_security_group_id = aws_security_group.backend[each.key].id
  description                  = "Kafka TLS access from ${each.key}"
  from_port                    = 9094
  to_port                      = 9094
  ip_protocol                  = "tcp"
}

resource "aws_vpc_security_group_ingress_rule" "kafka_broker_traffic" {
  security_group_id            = aws_security_group.kafka.id
  referenced_security_group_id = aws_security_group.kafka.id
  description                  = "Kafka broker-to-broker traffic"
  from_port                    = 9092
  to_port                      = 9098
  ip_protocol                  = "tcp"
}

resource "aws_security_group" "cache" {
  name        = "${var.project_name}-${var.environment}-redis"
  description = "Private Redis cache access for REST and orchestration services."
  vpc_id      = aws_vpc.smartport.id

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_vpc_security_group_ingress_rule" "cache_from_services" {
  for_each = toset(["port-management", "orchestrator"])

  security_group_id            = aws_security_group.cache.id
  referenced_security_group_id = aws_security_group.backend[each.key].id
  description                  = "Redis TLS access from ${each.key}"
  from_port                    = 6379
  to_port                      = 6379
  ip_protocol                  = "tcp"
}

resource "aws_lb" "gateway" {
  name               = "${var.project_name}-${var.environment}"
  internal           = false
  load_balancer_type = "application"
  subnets            = [for subnet in aws_subnet.public : subnet.id]
  security_groups    = [aws_security_group.load_balancer.id]
}

resource "aws_lb_target_group" "gateway" {
  name        = "${var.project_name}-${var.environment}"
  port        = 8080
  protocol    = "HTTP"
  target_type = "ip"
  vpc_id      = aws_vpc.smartport.id

  health_check {
    enabled             = true
    path                = "/healthz"
    protocol            = "HTTP"
    matcher             = "200"
    interval            = 30
    timeout             = 5
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }
}

resource "aws_lb_listener" "http" {
  load_balancer_arn = aws_lb.gateway.arn
  port              = 80
  protocol          = "HTTP"

  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.gateway.arn
  }
}

resource "aws_lb" "grpc" {
  name                             = "${var.project_name}-${var.environment}-grpc"
  internal                         = false
  load_balancer_type               = "network"
  enable_cross_zone_load_balancing = true
  subnets                          = [for subnet in aws_subnet.public : subnet.id]
  security_groups                  = [aws_security_group.grpc_load_balancer.id]
}

resource "aws_lb_target_group" "grpc" {
  name        = "${var.project_name}-${var.environment}-grpc"
  port        = 8080
  protocol    = "TCP"
  target_type = "ip"
  vpc_id      = aws_vpc.smartport.id

  health_check {
    enabled  = true
    protocol = "TCP"
    port     = "traffic-port"
  }
}

resource "aws_lb_listener" "grpc" {
  load_balancer_arn = aws_lb.grpc.arn
  port              = 9004
  protocol          = "TCP"

  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.grpc.arn
  }
}
