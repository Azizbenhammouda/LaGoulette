resource "aws_msk_configuration" "smartport" {
  name              = "${var.project_name}-${var.environment}"
  kafka_versions    = ["3.8.0"]
  server_properties = <<-PROPERTIES
    auto.create.topics.enable=true
    default.replication.factor=2
    min.insync.replicas=1
    num.partitions=3
  PROPERTIES
}

resource "aws_msk_cluster" "smartport" {
  cluster_name           = "${var.project_name}-${var.environment}"
  kafka_version          = "3.8.0"
  number_of_broker_nodes = length(local.availability_zones)

  broker_node_group_info {
    instance_type   = "kafka.t3.small"
    client_subnets  = [for subnet in aws_subnet.private : subnet.id]
    security_groups = [aws_security_group.kafka.id]

    storage_info {
      ebs_storage_info {
        volume_size = 20
      }
    }
  }

  encryption_info {
    encryption_in_transit {
      client_broker = "TLS"
      in_cluster    = true
    }
  }

  client_authentication {
    unauthenticated = true
  }

  configuration_info {
    arn      = aws_msk_configuration.smartport.arn
    revision = aws_msk_configuration.smartport.latest_revision
  }

  depends_on = [
    aws_vpc_security_group_ingress_rule.kafka_from_services,
    aws_vpc_security_group_ingress_rule.kafka_broker_traffic
  ]
}
