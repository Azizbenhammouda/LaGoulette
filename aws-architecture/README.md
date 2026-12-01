# Smart Port AWS architecture

This Terraform configuration describes a Smart Port deployment using private ECS Fargate tasks. The Go gateway is the only public application entry point. This is infrastructure-as-code only: no AWS resources have been deployed.

## Architecture

```text
Clients --HTTP :80--> Public ALB -------------------------> API Gateway :8080
Clients --TCP :9004--> Public NLB ------------------------> API Gateway :8080
                                                              |
                         +------------------------------------+-------------------+
                         |                  |                 |                   |
                      REST               GraphQL           SOAP             /workflow
                         v                  v                 v                   v
                 Port Management     Port Analytics       Douane         Orchestrator :9005
                    :9001               :9002             :9003            (private ECS)
                         \                  |                 /                   |
                          +-----------------+----------------+                    |
                                            v                                     |
                                      Private RDS                                 |
                                                                                  |
Optional simulator --gRPC--> Port Monitoring :9004 --TLS alerts--> Amazon MSK ----+
                                      ^                         workflow events <--+
                                      |
                            gRPC telemetry reads                          ElastiCache Redis
                                                                  (state cache and dedupe)
Orchestrator --REST / SOAP / GraphQL calls--> Port Management / Douane / Port Analytics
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

## Containerize and run locally

Dockerfiles are in each service folder. From the repository root:

```powershell
docker compose up --build
```

The gateway is available at `http://localhost:8080`. To include the telemetry simulator and vessel-arrival workflow:

```powershell
docker compose --profile demo up --build
```

Compose uses a local-only PostgreSQL password. Do not reuse it outside local development.

## Optional future deployment

The following is only a deployment guide for later use; it has not been run as part of this task.

Prerequisites: AWS credentials for the selected account/region, Terraform 1.6+, Docker, and AWS CLI.

Terraform uses local state by default; `.tfstate` files are ignored by Git. Protect the local state because it contains generated database and Redis credentials. For shared or production deployments, configure an encrypted remote state backend with locking before applying.

Create the ECR repositories first:

```powershell
Set-Location aws-architecture
terraform init
terraform apply -target=aws_ecr_repository.gateway -target=aws_ecr_repository.services
Set-Location ..
```

Build and push the images from the repository root. Replace the account ID and region with your AWS account and configured region; use the repository URLs from `terraform output -json ecr_repositories`.

```powershell
$region = "us-east-1"
$repositories = terraform -chdir=aws-architecture output -json ecr_repositories | ConvertFrom-Json
$accountId = aws sts get-caller-identity --query Account --output text
aws ecr get-login-password --region $region | docker login --username AWS --password-stdin "$accountId.dkr.ecr.$region.amazonaws.com"

docker build -t "$($repositories.'port-management'):latest" ./Port-Management
docker build -t "$($repositories.'port-analytics'):latest" ./Port-Analytics
docker build -t "$($repositories.douane):latest" ./Douane
docker build --target server -t "$($repositories.'port-monitoring'):latest" ./Port-Monitoring
docker build --target simulator -t "$($repositories.'port-monitoring'):simulator" ./Port-Monitoring
docker build -f api-gateway/Dockerfile -t "$($repositories.gateway):latest" .
docker build -t "$($repositories.orchestrator):latest" ./Orchestrator

docker push "$($repositories.'port-management'):latest"
docker push "$($repositories.'port-analytics'):latest"
docker push "$($repositories.douane):latest"
docker push "$($repositories.'port-monitoring'):latest"
docker push "$($repositories.'port-monitoring'):simulator"
docker push "$($repositories.gateway):latest"
docker push "$($repositories.orchestrator):latest"
```

Then apply the full stack:

```powershell
terraform apply -var="enable_simulator=true" -var="demo_mode=true"
terraform output gateway_url
```

The gateway is exposed over HTTP for this demo architecture. For a real internet-facing deployment, add an ACM certificate and an HTTPS ALB listener, and restrict or redirect the HTTP listener.

## Costs and teardown

An ALB, NLB, NAT Gateway, RDS instance, MSK brokers, ElastiCache, Fargate tasks, ECR, and CloudWatch Logs incur AWS charges. The NAT Gateway, RDS instance, MSK, and ElastiCache are always-on costs; review AWS pricing for your region before applying.

```powershell
terraform destroy
```

The default RDS configuration skips a final snapshot and is intended for a disposable development environment. Back up or change that setting before using it for important data. ECR repositories cannot be deleted while they contain images; empty them before destroying a deployed stack.
