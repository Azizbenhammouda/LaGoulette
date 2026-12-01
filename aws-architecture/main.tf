terraform {
  required_version = ">= 1.6.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.6"
    }
  }
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      Project     = var.project_name
      Environment = var.environment
      ManagedBy   = "Terraform"
    }
  }
}

data "aws_availability_zones" "available" {
  state = "available"
}

locals {
  availability_zones = slice(data.aws_availability_zones.available.names, 0, 2)

  public_subnets = {
    for index, zone in local.availability_zones :
    zone => cidrsubnet(var.vpc_cidr, 8, index + 1)
  }

  private_subnets = {
    for index, zone in local.availability_zones :
    zone => cidrsubnet(var.vpc_cidr, 8, index + 11)
  }

  backend_services = {
    "port-management" = { port = 9001, cpu = 256, memory = 512 }
    "port-analytics"  = { port = 9002, cpu = 256, memory = 512 }
    "douane"          = { port = 9003, cpu = 512, memory = 1024 }
    "port-monitoring" = { port = 9004, cpu = 256, memory = 512 }
    "orchestrator"    = { port = 9005, cpu = 256, memory = 512 }
  }

  ecr_repositories = merge(
    { gateway = aws_ecr_repository.gateway.repository_url },
    { for name, repository in aws_ecr_repository.services : name => repository.repository_url }
  )

  service_discovery_domain = "${var.project_name}.internal"
}

resource "aws_ecs_cluster" "smartport" {
  name = "${var.project_name}-${var.environment}"
}
