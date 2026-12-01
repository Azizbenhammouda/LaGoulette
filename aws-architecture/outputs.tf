output "gateway_url" {
  description = "Public HTTP entry point for REST, GraphQL, SOAP, and plaintext gRPC traffic."
  value       = "http://${aws_lb.gateway.dns_name}"
}

output "gateway_grpc_target" {
  description = "Public TCP endpoint for plaintext PortMonitoring gRPC clients."
  value       = "${aws_lb.grpc.dns_name}:9004"
}

output "ecr_repositories" {
  description = "ECR repositories to push the gateway and service images to."
  value       = local.ecr_repositories
}

output "service_discovery_domain" {
  description = "Private DNS namespace used by the gateway to reach backend ECS services."
  value       = local.service_discovery_domain
}

output "database_endpoint" {
  description = "Private RDS endpoint; it is reachable only from the REST and customs ECS services."
  value       = aws_db_instance.postgres.address
}
