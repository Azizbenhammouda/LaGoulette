variable "aws_region" {
  description = "AWS region for the Smart Port deployment."
  type        = string
  default     = "us-east-1"
}

variable "project_name" {
  description = "Lowercase project prefix used in AWS resource names and service discovery."
  type        = string
  default     = "smartport"

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,14}$", var.project_name))
    error_message = "project_name must be 2-15 lowercase letters, digits, or hyphens and start with a letter."
  }
}

variable "environment" {
  description = "Deployment environment name."
  type        = string
  default     = "development"

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{0,10}$", var.environment))
    error_message = "environment must be 1-11 lowercase letters, digits, or hyphens and start with a letter."
  }
}

variable "vpc_cidr" {
  description = "IPv4 CIDR block for the project VPC. At least a /16 is recommended."
  type        = string
  default     = "10.0.0.0/16"

  validation {
    condition     = can(cidrnetmask(var.vpc_cidr))
    error_message = "vpc_cidr must be a valid IPv4 CIDR block."
  }
}

variable "image_tag" {
  description = "Tag used for the six application images in ECR."
  type        = string
  default     = "latest"
}

variable "desired_count" {
  description = "Number of Fargate tasks to run for each service."
  type        = number
  default     = 1

  validation {
    condition     = var.desired_count >= 1 && var.desired_count <= 10
    error_message = "desired_count must be between 1 and 10."
  }
}

variable "enable_simulator" {
  description = "Run a telemetry simulator task for demonstrations."
  type        = bool
  default     = false
}

variable "demo_mode" {
  description = "Allow the orchestrator to create a demo berth when no berth is available."
  type        = bool
  default     = false
}

variable "port_latitude" {
  description = "Latitude of the port arrival-zone center."
  type        = number
  default     = 51.95
}

variable "port_longitude" {
  description = "Longitude of the port arrival-zone center."
  type        = number
  default     = 3.2
}

variable "arrival_zone_radius_km" {
  description = "Radius of the vessel arrival geofence in kilometres."
  type        = number
  default     = 5

  validation {
    condition     = var.arrival_zone_radius_km > 0
    error_message = "arrival_zone_radius_km must be greater than zero."
  }
}

variable "db_instance_class" {
  description = "RDS PostgreSQL instance size."
  type        = string
  default     = "db.t4g.micro"
}

variable "db_name" {
  description = "PostgreSQL database shared by port management, customs, and orchestrator state."
  type        = string
  default     = "smartport"

  validation {
    condition     = can(regex("^[a-zA-Z][a-zA-Z0-9]*$", var.db_name))
    error_message = "db_name must start with a letter and contain only letters and digits."
  }
}

variable "db_username" {
  description = "Master username for the private PostgreSQL instance."
  type        = string
  default     = "smartport_admin"
}
