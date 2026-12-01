resource "aws_db_subnet_group" "smartport" {
  name       = "${var.project_name}-${var.environment}"
  subnet_ids = [for subnet in aws_subnet.private : subnet.id]
}

resource "random_password" "database" {
  length  = 32
  special = false
}

resource "aws_db_instance" "postgres" {
  identifier                 = "${var.project_name}-${var.environment}"
  engine                     = "postgres"
  instance_class             = var.db_instance_class
  allocated_storage          = 20
  max_allocated_storage      = 100
  storage_type               = "gp3"
  db_name                    = var.db_name
  username                   = var.db_username
  password                   = random_password.database.result
  db_subnet_group_name       = aws_db_subnet_group.smartport.name
  vpc_security_group_ids     = [aws_security_group.database.id]
  publicly_accessible        = false
  storage_encrypted          = true
  backup_retention_period    = 1
  auto_minor_version_upgrade = true
  skip_final_snapshot        = true
  deletion_protection        = false
  apply_immediately          = true
}

resource "aws_secretsmanager_secret" "database" {
  name                    = "${var.project_name}/${var.environment}/database"
  recovery_window_in_days = 7
}

resource "aws_secretsmanager_secret_version" "database" {
  secret_id = aws_secretsmanager_secret.database.id
  secret_string = jsonencode({
    username = var.db_username
    password = random_password.database.result
    dsn      = "host=${aws_db_instance.postgres.address} user=${var.db_username} password=${random_password.database.result} dbname=${var.db_name} port=5432 sslmode=require"
  })
}
