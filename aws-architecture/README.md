# Smart Port AWS architecture

This Terraform configuration describes a Smart Port deployment using private ECS Fargate tasks. The Go gateway is the only public application entry point. This is infrastructure-as-code only: no AWS resources have been deployed.

## Architecture
![AWS Architecture](./smartport_architecture.png)

```

- A VPC spans two availability zones. The ALB is in public subnets; ECS tasks, RDS, Amazon MSK, and ElastiCache are in private subnets.
- One NAT Gateway provides private tasks outbound access for ECR image pulls and package/service egress. It is a cost-saving choice, but also a single-AZ egress dependency.
- Cloud Map private DNS lets the gateway and orchestrator discover backend tasks without hard-coded task IP addresses.
- The ALB health-checks the gateway at `/healthz`. Security groups allow client HTTP to the ALB, ALB traffic to the gateway, gateway traffic to backend services, orchestrator traffic to its dependencies, and PostgreSQL, Kafka, and Redis access only from the required application tasks.
- A separate TCP Network Load Balancer carries plaintext gRPC to the gateway. This is necessary because the public HTTP listener is not an HTTP/2 gRPC endpoint.
- RDS PostgreSQL is private and encrypted. Terraform generates a database password, stores it in Secrets Manager, and grants ECS tasks access to only the secret they need. The orchestrator persists workflow state, vessel profiles, and a transactional Kafka outbox in PostgreSQL.
- Amazon MSK runs two private Kafka brokers with TLS client connections. Port Monitoring publishes alerts and the orchestrator consumes them; the orchestrator publishes lifecycle events from its PostgreSQL outbox.
- ElastiCache Redis is private, encrypted in transit and at rest, and password-protected through Secrets Manager. Port Management uses it to cache vessel/container/berth reads; the orchestrator uses it for workflow/profile cache entries and expiring alert deduplication. PostgreSQL remains the source of truth.
- ECR stores six application images. CloudWatch Logs retains seven days by default.
- The optional simulator is disabled by default; enable it with `-var="enable_simulator=true"` and push the `port-monitoring:simulator` image. Set `demo_mode=true` to let the orchestrator create a demo berth if none is available.

The database is shared by the REST, SOAP, and orchestration services, which own separate tables. GraphQL analytics and monitoring readings are currently in-memory in the application, so those parts are sample/demo functionality and do not survive task restarts.

